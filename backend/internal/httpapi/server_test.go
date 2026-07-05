package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nas-downloader/backend/internal/config"
	"nas-downloader/backend/internal/db"
	"nas-downloader/backend/internal/parser"
)

type fakeParserService struct {
	resources []parser.Resource
	parseErr  error
	status    parser.ResolverStatus
	update    parser.ResolverUpdateStatus
}

func (f fakeParserService) Parse(context.Context, []string) ([]parser.Resource, error) {
	return f.resources, f.parseErr
}

func (f fakeParserService) Status(context.Context) parser.ResolverStatus {
	return f.status
}

func (f fakeParserService) CheckUpdate(context.Context) parser.ResolverUpdateStatus {
	return f.update
}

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
		SessionSecret:         "test-secret",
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

func TestDouyinResolverEndpointsRequireAuthAndStrictMethods(t *testing.T) {
	server := NewServer(config.Config{SessionSecret: "test-secret"}, nil, fakeParserService{}, nil, nil, nil)
	handler := server.Routes()

	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/resolvers/douyin/status", nil),
		httptest.NewRequest(http.MethodPost, "/api/resolvers/douyin/check-update", nil),
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for %s, got %d", request.URL.Path, response.Code)
		}
	}

	token := server.sessions.Create(db.User{ID: 7, Role: db.RoleMember})
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/resolvers/douyin/status", nil),
		httptest.NewRequest(http.MethodGet, "/api/resolvers/douyin/check-update", nil),
	} {
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 for %s %s, got %d", request.Method, request.URL.Path, response.Code)
		}
	}
}

func TestDouyinResolverStatusAndCheckUpdateEndpoints(t *testing.T) {
	const currentRevision = "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
	const latestRevision = "abc1234def567890abc1234def567890abc1234d"
	parserSvc := fakeParserService{
		status: parser.ResolverStatus{Configured: true, Healthy: true, Revision: currentRevision},
		update: parser.ResolverUpdateStatus{
			ResolverStatus: parser.ResolverStatus{Configured: true, Healthy: true, Revision: currentRevision},
			LatestRevision: latestRevision, UpdateAvailable: true,
		},
	}
	server := NewServer(config.Config{SessionSecret: "test-secret"}, nil, parserSvc, nil, nil, nil)
	handler := server.Routes()
	token := server.sessions.Create(db.User{ID: 7, Role: db.RoleMember})

	statusRequest := httptest.NewRequest(http.MethodGet, "/api/resolvers/douyin/status", nil)
	statusRequest.Header.Set("Authorization", "Bearer "+token)
	statusResponse := httptest.NewRecorder()
	handler.ServeHTTP(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", statusResponse.Code, statusResponse.Body.String())
	}
	var status parser.ResolverStatus
	if err := json.NewDecoder(statusResponse.Body).Decode(&status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status != parserSvc.status {
		t.Fatalf("unexpected status: %+v", status)
	}

	updateRequest := httptest.NewRequest(http.MethodPost, "/api/resolvers/douyin/check-update", nil)
	updateRequest.Header.Set("Authorization", "Bearer "+token)
	updateResponse := httptest.NewRecorder()
	handler.ServeHTTP(updateResponse, updateRequest)
	if updateResponse.Code != http.StatusOK {
		t.Fatalf("expected check update 200, got %d: %s", updateResponse.Code, updateResponse.Body.String())
	}
	var updateFields map[string]any
	if err := json.Unmarshal(updateResponse.Body.Bytes(), &updateFields); err != nil {
		t.Fatalf("decode update fields: %v", err)
	}
	if _, ok := updateFields["checkError"]; !ok {
		t.Fatalf("update response must include checkError: %s", updateResponse.Body.String())
	}
	var update parser.ResolverUpdateStatus
	if err := json.Unmarshal(updateResponse.Body.Bytes(), &update); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if update.LatestRevision != latestRevision || !update.UpdateAvailable || !update.Healthy {
		t.Fatalf("unexpected update: %+v", update)
	}
}

func TestParseEndpointMapsDouyinErrorsWithoutLeakingDetails(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{
			name:       "cookie required",
			err:        fmt.Errorf("DOUYIN_COOKIE=do-not-leak: %w", &parser.ParseError{Code: parser.ErrorCookieRequired}),
			wantStatus: http.StatusConflict,
			wantError:  parser.ErrorCookieRequired,
		},
		{
			name:       "resolver unavailable",
			err:        fmt.Errorf("resolver secret: %w", &parser.ParseError{Code: parser.ErrorResolverUnavailable}),
			wantStatus: http.StatusBadGateway,
			wantError:  parser.ErrorResolverUnavailable,
		},
		{
			name:       "detail unavailable",
			err:        fmt.Errorf("DOUYIN_COOKIE=do-not-leak: %w", &parser.ParseError{Code: parser.ErrorDetailUnavailable}),
			wantStatus: http.StatusBadRequest,
			wantError:  parser.ErrorDetailUnavailable,
		},
		{
			name:       "ordinary input",
			err:        errors.New("no supported resources found"),
			wantStatus: http.StatusBadRequest,
			wantError:  "no supported resources found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := NewServer(config.Config{SessionSecret: "test-secret"}, nil, fakeParserService{parseErr: tt.err}, nil, nil, nil)
			token := server.sessions.Create(db.User{ID: 7, Role: db.RoleMember})
			request := httptest.NewRequest(http.MethodPost, "/api/links/parse", strings.NewReader(`{"links":["https://www.douyin.com/video/123"]}`))
			request.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()

			server.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tt.wantStatus, response.Code, response.Body.String())
			}
			bodyBytes := response.Body.Bytes()
			var body struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(bodyBytes, &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Error != tt.wantError {
				t.Fatalf("expected safe error %q, got %q", tt.wantError, body.Error)
			}
			bodyText := string(bodyBytes)
			if strings.Contains(bodyText, "do-not-leak") || strings.Contains(bodyText, "resolver secret") {
				t.Fatalf("response leaked sensitive text: %s", bodyText)
			}
		})
	}
}
