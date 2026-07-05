package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type Progress struct {
	Downloaded int64
	Total      int64
	Percent    int
}

type Request struct {
	URL        string
	FilePath   string
	Headers    map[string]string
	OnProgress func(Progress)
}

type Result struct {
	FilePath    string
	SizeBytes   int64
	ContentType string
}

type HTTPDownloader struct {
	client        *http.Client
	retryBackoffs []time.Duration
	sleep         func(context.Context, time.Duration) error
	createFile    func(string) (io.WriteCloser, error)
}

func NewHTTPDownloader(client *http.Client) *HTTPDownloader {
	if client == nil {
		client = http.DefaultClient
	}
	return &HTTPDownloader{
		client:        client,
		retryBackoffs: []time.Duration{time.Second, 2 * time.Second},
		sleep:         sleepWithContext,
		createFile: func(path string) (io.WriteCloser, error) {
			return os.Create(path)
		},
	}
}

func (d *HTTPDownloader) Download(ctx context.Context, req Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(filepath.Dir(req.FilePath), 0750); err != nil {
		return Result{}, err
	}

	attempts := len(d.retryBackoffs) + 1
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		result, err := d.downloadOnce(ctx, req)
		if err == nil {
			return result, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return Result{}, err
		}
		lastErr = err
		if !isRetryableDownloadError(err) || attempt == attempts-1 {
			return Result{}, err
		}
		if err := d.sleep(ctx, d.retryBackoffs[attempt]); err != nil {
			return Result{}, err
		}
	}
	return Result{}, lastErr
}

func (d *HTTPDownloader) downloadOnce(ctx context.Context, req Request) (Result, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return Result{}, nonRetryableDownloadError(err)
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 NASDownloader/1.0")
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}

	resp, err := d.client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if isRetryableNetworkError(err) {
			return Result{}, retryableDownloadError(err)
		}
		return Result{}, nonRetryableDownloadError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
		if isRetryableStatus(resp.StatusCode) {
			return Result{}, retryableDownloadError(err)
		}
		return Result{}, nonRetryableDownloadError(err)
	}

	file, err := d.createFile(req.FilePath)
	if err != nil {
		return Result{}, nonRetryableDownloadError(err)
	}
	fileClosed := false
	defer func() {
		if !fileClosed {
			_ = file.Close()
		}
	}()

	total := resp.ContentLength
	var downloaded int64
	buffer := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			written, writeErr := file.Write(buffer[:n])
			if writeErr != nil {
				return Result{}, nonRetryableDownloadError(writeErr)
			}
			if written != n {
				return Result{}, nonRetryableDownloadError(io.ErrShortWrite)
			}
			downloaded += int64(written)
			if req.OnProgress != nil {
				percent := 0
				if total > 0 {
					percent = int(downloaded * 100 / total)
				}
				req.OnProgress(Progress{Downloaded: downloaded, Total: total, Percent: percent})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			return Result{}, retryableDownloadError(incompleteDownloadError(total, downloaded, readErr))
		}
	}

	if err := validateDownloadedBytes(total, downloaded); err != nil {
		if downloaded == 0 {
			return Result{}, nonRetryableDownloadError(err)
		}
		return Result{}, retryableDownloadError(err)
	}
	closeErr := file.Close()
	fileClosed = true
	if closeErr != nil {
		return Result{}, nonRetryableDownloadError(closeErr)
	}
	return Result{FilePath: req.FilePath, SizeBytes: downloaded, ContentType: resp.Header.Get("Content-Type")}, nil
}

type downloadError struct {
	err       error
	retryable bool
}

func (e *downloadError) Error() string {
	return e.err.Error()
}

func (e *downloadError) Unwrap() error {
	return e.err
}

func retryableDownloadError(err error) error {
	return &downloadError{err: err, retryable: true}
}

func nonRetryableDownloadError(err error) error {
	return &downloadError{err: err, retryable: false}
}

func isRetryableDownloadError(err error) bool {
	var downloadErr *downloadError
	return errors.As(err, &downloadErr) && downloadErr.retryable
}

func isRetryableStatus(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests ||
		(status >= http.StatusInternalServerError && status <= 599)
}

func isRetryableNetworkError(err error) bool {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var networkErr net.Error
	return errors.As(err, &networkErr)
}

func validateDownloadedBytes(total, downloaded int64) error {
	if downloaded == 0 {
		return fmt.Errorf("incomplete download: received 0 bytes")
	}
	if total >= 0 && downloaded != total {
		return fmt.Errorf("incomplete download: expected %d bytes, got %d", total, downloaded)
	}
	return nil
}

func incompleteDownloadError(total, downloaded int64, cause error) error {
	if total >= 0 {
		return fmt.Errorf("incomplete download: expected %d bytes, got %d: %w", total, downloaded, cause)
	}
	return fmt.Errorf("incomplete download after %d bytes: %w", downloaded, cause)
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
