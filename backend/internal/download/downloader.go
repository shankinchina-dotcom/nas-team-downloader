package download

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	client *http.Client
}

func NewHTTPDownloader(client *http.Client) *HTTPDownloader {
	if client == nil {
		client = http.DefaultClient
	}
	return &HTTPDownloader{client: client}
}

func (d *HTTPDownloader) Download(ctx context.Context, req Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.URL, nil)
	if err != nil {
		return Result{}, err
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 NASDownloader/1.0")
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}
	resp, err := d.client.Do(httpReq)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(req.FilePath), 0750); err != nil {
		return Result{}, err
	}
	file, err := os.Create(req.FilePath)
	if err != nil {
		return Result{}, err
	}
	defer file.Close()

	total := resp.ContentLength
	var downloaded int64
	buffer := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			written, writeErr := file.Write(buffer[:n])
			if writeErr != nil {
				return Result{}, writeErr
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
			return Result{}, readErr
		}
	}
	return Result{FilePath: req.FilePath, SizeBytes: downloaded, ContentType: resp.Header.Get("Content-Type")}, nil
}
