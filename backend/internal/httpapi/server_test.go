package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nas-downloader/backend/internal/config"
	"nas-downloader/backend/internal/db"
)

func TestDownloadContentDispositionUsesSafeUTF8Filename(t *testing.T) {
	file := db.FileAsset{
		FileName: "影视二创/口播剪辑：AI粗剪全包了！",
		FilePath: "/data/downloads/user-1/2026-06-26/video.mp4",
	}

	header := downloadContentDisposition(file)

	if !strings.Contains(header, `filename="download.mp4"`) {
		t.Fatalf("expected ascii fallback with extension, got %q", header)
	}
	if !strings.Contains(header, `filename*=UTF-8''`) {
		t.Fatalf("expected utf8 filename parameter, got %q", header)
	}
	if strings.Contains(header, "/") {
		t.Fatalf("header contains unsafe path separator: %q", header)
	}
	if !strings.Contains(header, "%E5%BD%B1%E8%A7%86%E4%BA%8C%E5%88%9B_%E5%8F%A3%E6%92%AD%E5%89%AA%E8%BE%91") {
		t.Fatalf("expected escaped sanitized utf8 filename, got %q", header)
	}
}

func TestClearTasksEndpointRequiresAuthAndClearsPlatform(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_, resources, err := store.CreateBatch(ctx, 7, "direct", []db.Resource{{
		Platform: "direct", Type: "video", URL: "https://cdn.example.com/error.mp4",
		Title: "error.mp4", Suffix: ".mp4", ContentType: "video/mp4",
	}})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	tasks, err := store.CreateTasks(ctx, 7, []int64{resources[0].ID})
	if err != nil {
		t.Fatalf("create tasks: %v", err)
	}
	if err := store.FailTask(ctx, tasks[0].ID, db.TaskError, "test"); err != nil {
		t.Fatalf("fail task: %v", err)
	}

	server := NewServer(config.Config{SessionSecret: "test-secret"}, store, nil, nil, nil, nil)
	handler := server.Routes()
	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/tasks/clear", strings.NewReader(`{"platform":"direct"}`)))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", unauthorized.Code)
	}

	token := server.sessions.Create(db.User{ID: 7, Role: db.RoleMember})
	request := httptest.NewRequest(http.MethodPost, "/api/tasks/clear", strings.NewReader(`{"platform":"direct"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Cleared int64 `json:"cleared"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Cleared != 1 {
		t.Fatalf("expected 1 cleared task, got %d", body.Cleared)
	}
}

func TestDownloadTokenRoundTripIsScopedToFile(t *testing.T) {
	server := Server{cfg: config.Config{SessionSecret: "test-secret"}}
	user := db.User{ID: 7, Role: db.RoleMember}

	token := server.createDownloadToken(user, 42, time.Now().Add(time.Minute))

	parsed, err := server.parseDownloadToken(token, 42)
	if err != nil {
		t.Fatalf("parse download token: %v", err)
	}
	if parsed.ID != user.ID || parsed.Role != user.Role {
		t.Fatalf("unexpected user from token: %+v", parsed)
	}
	if _, err := server.parseDownloadToken(token, 43); err == nil {
		t.Fatal("expected token to be rejected for another file")
	}
}

func TestQuotaEndpointReturnsUsageAndQuota(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	quotaBytes := int64(53687091200)
	server := NewServer(config.Config{
		SessionSecret:          "test-secret",
		DefaultUserQuotaBytes: quotaBytes,
	}, store, nil, nil, nil, nil)
	handler := server.Routes()

	// Unauthorized request should be rejected.
	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/quota", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", unauthorized.Code)
	}

	// Authenticated user with no files should get usedBytes=0.
	token := server.sessions.Create(db.User{ID: 7, Role: db.RoleMember})
	request := httptest.NewRequest(http.MethodGet, "/api/quota", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		UsedBytes  int64 `json:"usedBytes"`
		QuotaBytes int64 `json:"quotaBytes"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.UsedBytes != 0 {
		t.Fatalf("expected usedBytes=0 for empty library, got %d", body.UsedBytes)
	}
	if body.QuotaBytes != quotaBytes {
		t.Fatalf("expected quotaBytes=%d, got %d", quotaBytes, body.QuotaBytes)
	}
}

func TestBatchDeleteEndpoint(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	server := NewServer(config.Config{
		SessionSecret: "test-secret",
	}, store, nil, nil, nil, nil)
	handler := server.Routes()

	// Unauthorized request should be rejected.
	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/api/files/batch-delete", strings.NewReader(`{"ids":[1]}`)))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", unauthorized.Code)
	}

	token := server.sessions.Create(db.User{ID: 1, Role: db.RoleAdmin})

	// Empty IDs should return bad request.
	emptyReq := httptest.NewRequest(http.MethodPost, "/api/files/batch-delete", strings.NewReader(`{"ids":[]}`))
	emptyReq.Header.Set("Authorization", "Bearer "+token)
	emptyResp := httptest.NewRecorder()
	handler.ServeHTTP(emptyResp, emptyReq)
	if emptyResp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty ids, got %d", emptyResp.Code)
	}

	// Non-existent IDs should succeed with deleted=0.
	validReq := httptest.NewRequest(http.MethodPost, "/api/files/batch-delete", strings.NewReader(`{"ids":[999,888]}`))
	validReq.Header.Set("Authorization", "Bearer "+token)
	validResp := httptest.NewRecorder()
	handler.ServeHTTP(validResp, validReq)
	if validResp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", validResp.Code, validResp.Body.String())
	}
	var body struct {
		OK      bool  `json:"ok"`
		Deleted int64 `json:"deleted"`
	}
	if err := json.NewDecoder(validResp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.OK || body.Deleted != 0 {
		t.Fatalf("expected ok=true deleted=0, got ok=%v deleted=%d", body.OK, body.Deleted)
	}
}
