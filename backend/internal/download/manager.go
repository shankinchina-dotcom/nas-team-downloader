package download

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"nas-downloader/backend/internal/db"
	"nas-downloader/backend/internal/storage"
)

type Manager struct {
	store       *db.Store
	files       *storage.Store
	downloader  *HTTPDownloader
	concurrency int
	retention   time.Duration
	cancel      context.CancelFunc
	taskMu      sync.Mutex
	taskCancels map[int64]context.CancelFunc
	wg          sync.WaitGroup
}

func NewManager(store *db.Store, files *storage.Store, concurrency int, retentionDays int) *Manager {
	if concurrency <= 0 {
		concurrency = 3
	}
	if retentionDays <= 0 {
		retentionDays = 30
	}
	return &Manager{
		store:       store,
		files:       files,
		downloader:  NewHTTPDownloader(http.DefaultClient),
		concurrency: concurrency,
		retention:   time.Duration(retentionDays) * 24 * time.Hour,
		taskCancels: map[int64]context.CancelFunc{},
	}
}

func (m *Manager) Start(ctx context.Context) {
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	for i := 0; i < m.concurrency; i++ {
		m.wg.Add(1)
		go m.worker(runCtx)
	}
}

func (m *Manager) Stop() {
	if m.cancel != nil {
		m.cancel()
	}
	m.wg.Wait()
}

func (m *Manager) worker(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.runOne(ctx)
		}
	}
}

func (m *Manager) runOne(ctx context.Context) {
	task, resource, err := m.store.NextQueuedTask(ctx)
	if err != nil {
		return
	}
	if resource.Type == "page" {
		_ = m.store.FailTask(ctx, task.ID, db.TaskError, "page candidates must be parsed into direct media before downloading")
		return
	}
	target := m.files.PathFor(task.OwnerID, resource.Title, resource.Suffix)
	taskCtx, cancel := context.WithCancel(ctx)
	m.trackTask(task.ID, cancel)
	defer m.untrackTask(task.ID)

	result, err := m.downloader.Download(taskCtx, Request{
		URL:      resource.URL,
		FilePath: target,
		Headers:  resource.Headers,
		OnProgress: func(progress Progress) {
			_ = m.store.UpdateTaskProgress(ctx, task.ID, progress.Percent)
		},
	})
	if err != nil {
		status := db.TaskError
		if errors.Is(err, context.Canceled) {
			status = db.TaskCanceled
		}
		_ = m.store.FailTask(context.Background(), task.ID, status, err.Error())
		return
	}
	asset := db.FileAsset{
		OwnerID:     task.OwnerID,
		TaskID:      task.ID,
		ResourceID:  resource.ID,
		FileName:    resource.Title,
		FilePath:    result.FilePath,
		SizeBytes:   result.SizeBytes,
		ContentType: firstNonEmpty(result.ContentType, resource.ContentType),
		ExpiresAt:   time.Now().Add(m.retention),
	}
	_ = m.store.CompleteTask(context.Background(), task.ID, asset)
}

func (m *Manager) Cancel(taskID int64) {
	m.taskMu.Lock()
	cancel := m.taskCancels[taskID]
	m.taskMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *Manager) trackTask(taskID int64, cancel context.CancelFunc) {
	m.taskMu.Lock()
	m.taskCancels[taskID] = cancel
	m.taskMu.Unlock()
}

func (m *Manager) untrackTask(taskID int64) {
	m.taskMu.Lock()
	delete(m.taskCancels, taskID)
	m.taskMu.Unlock()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return "application/octet-stream"
}
