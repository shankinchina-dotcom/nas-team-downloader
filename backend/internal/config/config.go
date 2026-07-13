package config

import (
	"os"
	"path/filepath"
	"strconv"
)

type Config struct {
	ListenAddr             string
	DataDir                string
	DownloadDir            string
	AdminPassword          string
	SessionSecret          string
	RuleUpdateURL          string
	DouyinResolverURL      string
	WechatResolverURL      string
	XhsResolverURL         string
	XhsCookieFile          string
	XhsCookie              string
	MaxConcurrentDownloads int
	DefaultUserQuotaBytes  int64
	FileRetentionDays      int
}

func Load() Config {
	dataDir := env("DATA_DIR", "./data")
	return Config{
		ListenAddr:             env("LISTEN_ADDR", "127.0.0.1:8080"),
		DataDir:                dataDir,
		DownloadDir:            env("DOWNLOAD_DIR", filepath.Join(dataDir, "downloads")),
		AdminPassword:          env("ADMIN_PASSWORD", "admin123456"),
		SessionSecret:          env("SESSION_SECRET", "change-this-secret"),
		RuleUpdateURL:          env("RULE_UPDATE_URL", ""),
		DouyinResolverURL:      env("DOUYIN_RESOLVER_URL", ""),
		WechatResolverURL:      env("WECHAT_RESOLVER_URL", ""),
		XhsResolverURL:         env("XHS_RESOLVER_URL", ""),
		XhsCookieFile:          env("XHS_COOKIE_FILE", ""),
		XhsCookie:              env("XHS_COOKIE", ""),
		MaxConcurrentDownloads: envInt("MAX_CONCURRENT_DOWNLOADS", 3),
		DefaultUserQuotaBytes:  envInt64("DEFAULT_USER_QUOTA_BYTES", 50*1024*1024*1024),
		FileRetentionDays:      envInt("FILE_RETENTION_DAYS", 30),
	}
}

func (c Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "app.db")
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt64(key string, fallback int64) int64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
