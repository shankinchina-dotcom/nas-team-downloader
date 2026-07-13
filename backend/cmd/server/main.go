package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nas-downloader/backend/internal/config"
	"nas-downloader/backend/internal/db"
	"nas-downloader/backend/internal/download"
	"nas-downloader/backend/internal/httpapi"
	"nas-downloader/backend/internal/parser"
	"nas-downloader/backend/internal/rules"
	"nas-downloader/backend/internal/storage"
)

func main() {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0750); err != nil {
		log.Fatalf("create data dir: %v", err)
	}
	if err := os.MkdirAll(cfg.DownloadDir, 0750); err != nil {
		log.Fatalf("create download dir: %v", err)
	}

	store, err := db.Open(cfg.DatabasePath())
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer store.Close()

	if err := store.Migrate(context.Background()); err != nil {
		log.Fatalf("migrate database: %v", err)
	}
	if err := store.EnsureAdmin(context.Background(), cfg.AdminPassword); err != nil {
		log.Fatalf("ensure admin: %v", err)
	}

	fileStore := storage.New(cfg.DownloadDir)
	ruleSvc := rules.NewService(store, cfg.RuleUpdateURL)
	parseSvc := parser.NewService(ruleSvc, cfg.DouyinResolverURL)
	wechatURL := cfg.WechatResolverURL
	if wechatURL == "" {
		wechatURL = cfg.DouyinResolverURL // fallback: same resolver container
	}
	if wechatURL != "" {
		parseSvc.SetWechatResolverURL(wechatURL)
	}
	if cfg.XhsResolverURL != "" {
		parseSvc.SetXhsResolverURL(cfg.XhsResolverURL)
	}
	xhsCookie, err := parser.LoadXhsCookie(cfg.XhsCookieFile, cfg.XhsCookie)
	if err != nil {
		log.Fatalf("load xhs cookie: %v", err)
	}
	if xhsCookie != "" {
		parseSvc.SetXhsCookie(xhsCookie)
	}
	worker := download.NewManager(store, fileStore, cfg.MaxConcurrentDownloads, cfg.FileRetentionDays)
	worker.Start(context.Background())

	api := httpapi.NewServer(cfg, store, parseSvc, worker, fileStore, ruleSvc)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	worker.Stop()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
