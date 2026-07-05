package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestDownloaderRetriesRetryableStatusAndEventuallySucceeds(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			http.Error(w, "temporary unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Length", "18")
		_, _ = w.Write([]byte("retry then success"))
	}))
	defer server.Close()

	var waits []time.Duration
	d := newTestDownloader(http.DefaultClient, func(ctx context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	})

	target := filepath.Join(t.TempDir(), "retry.txt")
	result, err := d.Download(context.Background(), Request{
		URL:      server.URL + "/retry.txt",
		FilePath: target,
	})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempts)
	}
	if len(waits) != 1 || waits[0] != time.Second {
		t.Fatalf("expected one 1s backoff, got %v", waits)
	}
	if result.SizeBytes != 18 {
		t.Fatalf("expected 18 bytes, got %d", result.SizeBytes)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(raw) != "retry then success" {
		t.Fatalf("unexpected file content: %q", raw)
	}
}

func TestDownloaderRetriesIncompleteBodyAndFailsAfterThreeAttempts(t *testing.T) {
	attempts := 0
	bodies := []string{"first", "second", "third"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := bodies[attempts]
		attempts++

		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Fatal("expected http hijacker")
		}
		conn, buf, err := hijacker.Hijack()
		if err != nil {
			t.Fatalf("hijack: %v", err)
		}
		defer conn.Close()

		_, _ = fmt.Fprintf(buf, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 10\r\nConnection: close\r\n\r\n%s", body)
		_ = buf.Flush()
	}))
	defer server.Close()

	var waits []time.Duration
	target := filepath.Join(t.TempDir(), "broken.txt")
	d := newTestDownloader(http.DefaultClient, func(ctx context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	})

	_, err := d.Download(context.Background(), Request{
		URL:      server.URL + "/broken.txt",
		FilePath: target,
	})
	if err == nil {
		t.Fatal("expected download failure")
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
	if len(waits) != 2 || waits[0] != time.Second || waits[1] != 2*time.Second {
		t.Fatalf("expected [1s 2s] backoff, got %v", waits)
	}
	if !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete error, got %v", err)
	}
	raw, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatalf("read file: %v", readErr)
	}
	if string(raw) != "third" {
		t.Fatalf("expected final attempt to truncate file, got %q", raw)
	}
}

func TestDownloaderDoesNotRetryNonRetryableClientErrors(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer server.Close()

	var waits []time.Duration
	d := newTestDownloader(http.DefaultClient, func(ctx context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	})

	_, err := d.Download(context.Background(), Request{
		URL:      server.URL + "/missing.txt",
		FilePath: filepath.Join(t.TempDir(), "missing.txt"),
	})
	if err == nil {
		t.Fatal("expected client error")
	}
	if attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", attempts)
	}
	if len(waits) != 0 {
		t.Fatalf("expected no waits, got %v", waits)
	}
}

func TestDownloaderRejectsUnexpectedPartialContent(t *testing.T) {
	target := filepath.Join(t.TempDir(), "partial.txt")
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Range") != "" {
			t.Fatalf("downloader must not send Range, got %q", req.Header.Get("Range"))
		}
		return &http.Response{
			StatusCode:    http.StatusPartialContent,
			Header:        http.Header{"Content-Type": []string{"video/mp4"}},
			Body:          io.NopCloser(strings.NewReader("part")),
			ContentLength: 4,
		}, nil
	})}

	_, err := newTestDownloader(client, func(context.Context, time.Duration) error {
		t.Fatal("unexpected partial content must not retry")
		return nil
	}).Download(context.Background(), Request{
		URL:      "https://example.com/video.mp4",
		FilePath: target,
	})

	if err == nil || !strings.Contains(err.Error(), "HTTP 206") {
		t.Fatalf("expected HTTP 206 error, got %v", err)
	}
	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("partial response must not create a file, stat error: %v", statErr)
	}
}

func TestDownloaderDoesNotRetryUnsupportedProtocol(t *testing.T) {
	var waits []time.Duration
	d := newTestDownloader(http.DefaultClient, func(ctx context.Context, delay time.Duration) error {
		waits = append(waits, delay)
		return nil
	})

	_, err := d.Download(context.Background(), Request{
		URL:      "ftp://example.com/file.txt",
		FilePath: filepath.Join(t.TempDir(), "unsupported.txt"),
	})
	if err == nil {
		t.Fatal("expected unsupported protocol error")
	}
	if len(waits) != 0 {
		t.Fatalf("unsupported protocol must not retry, got waits %v", waits)
	}
}

func TestDownloaderDoesNotRetryEmptyResponse(t *testing.T) {
	tests := []struct {
		name   string
		client *http.Client
	}{
		{
			name: "known zero length",
			client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        make(http.Header),
					Body:          io.NopCloser(bytes.NewReader(nil)),
					ContentLength: 0,
				}, nil
			})},
		},
		{
			name: "unknown length",
			client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        make(http.Header),
					Body:          io.NopCloser(bytes.NewReader(nil)),
					ContentLength: -1,
				}, nil
			})},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var waits []time.Duration
			d := newTestDownloader(tt.client, func(ctx context.Context, delay time.Duration) error {
				waits = append(waits, delay)
				return nil
			})

			_, err := d.Download(context.Background(), Request{
				URL:      "https://example.com/empty",
				FilePath: filepath.Join(t.TempDir(), "empty.txt"),
			})
			if err == nil || !strings.Contains(err.Error(), "received 0 bytes") {
				t.Fatalf("expected empty response error, got %v", err)
			}
			if len(waits) != 0 {
				t.Fatalf("empty response must not retry, got waits %v", waits)
			}
		})
	}
}

func TestDownloaderReturnsCloseError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("complete"))
	}))
	defer server.Close()

	closeErr := errors.New("close failed")
	d := newTestDownloader(http.DefaultClient, func(context.Context, time.Duration) error {
		return nil
	})
	d.createFile = func(string) (io.WriteCloser, error) {
		return &closeErrorWriter{closeErr: closeErr}, nil
	}

	_, err := d.Download(context.Background(), Request{
		URL:      server.URL + "/file.txt",
		FilePath: filepath.Join(t.TempDir(), "close-error.txt"),
	})
	if !errors.Is(err, closeErr) {
		t.Fatalf("expected close error, got %v", err)
	}
}

func TestDownloaderCanCancelWhileWaitingToRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		http.Error(w, "retry later", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	waiting := make(chan struct{})
	d := newTestDownloader(http.DefaultClient, func(ctx context.Context, delay time.Duration) error {
		close(waiting)
		<-ctx.Done()
		return ctx.Err()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		_, err := d.Download(ctx, Request{
			URL:      server.URL + "/cancel.txt",
			FilePath: filepath.Join(t.TempDir(), "cancel.txt"),
		})
		errCh <- err
	}()

	select {
	case <-waiting:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for retry backoff")
	}
	cancel()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected cancellation error")
		}
		if err != context.Canceled {
			t.Fatalf("expected context canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("download did not stop after cancellation")
	}
	if attempts != 1 {
		t.Fatalf("expected only initial attempt before cancellation, got %d", attempts)
	}
}

func newTestDownloader(client *http.Client, sleep func(context.Context, time.Duration) error) *HTTPDownloader {
	d := NewHTTPDownloader(client)
	d.retryBackoffs = []time.Duration{time.Second, 2 * time.Second}
	d.sleep = sleep
	return d
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type closeErrorWriter struct {
	bytes.Buffer
	closeErr error
}

func (w *closeErrorWriter) Close() error {
	return w.closeErr
}
