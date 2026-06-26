package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloaderWritesFileAndProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello downloader"))
	}))
	defer server.Close()

	var progress []Progress
	target := filepath.Join(t.TempDir(), "demo.txt")
	d := NewHTTPDownloader(http.DefaultClient)
	result, err := d.Download(context.Background(), Request{
		URL:      server.URL + "/file.txt",
		FilePath: target,
		OnProgress: func(p Progress) {
			progress = append(progress, p)
		},
	})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	raw, err := os.ReadFile(result.FilePath)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(raw) != "hello downloader" {
		t.Fatalf("unexpected file content: %q", raw)
	}
	if len(progress) == 0 {
		t.Fatal("expected progress callbacks")
	}
}

func TestDownloaderCanCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher := w.(http.Flusher)
		for i := 0; i < 1000; i++ {
			_, _ = w.Write([]byte("chunk"))
			flusher.Flush()
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	d := NewHTTPDownloader(http.DefaultClient)
	_, err := d.Download(ctx, Request{
		URL:      server.URL + "/file.txt",
		FilePath: filepath.Join(t.TempDir(), "demo.txt"),
	})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}
