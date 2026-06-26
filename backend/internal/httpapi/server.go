package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"nas-downloader/backend/internal/auth"
	"nas-downloader/backend/internal/config"
	"nas-downloader/backend/internal/db"
	"nas-downloader/backend/internal/download"
	"nas-downloader/backend/internal/parser"
	"nas-downloader/backend/internal/rules"
	"nas-downloader/backend/internal/storage"
)

type Server struct {
	cfg      config.Config
	store    *db.Store
	parser   *parser.Service
	worker   *download.Manager
	files    *storage.Store
	rules    *rules.Service
	sessions *auth.SessionManager
}

func NewServer(cfg config.Config, store *db.Store, parserSvc *parser.Service, worker *download.Manager, files *storage.Store, rulesSvc *rules.Service) *Server {
	return &Server{
		cfg:      cfg,
		store:    store,
		parser:   parserSvc,
		worker:   worker,
		files:    files,
		rules:    rulesSvc,
		sessions: auth.NewSessionManager(cfg.SessionSecret),
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login", s.handleLogin)
	mux.HandleFunc("/api/auth/register", s.handleRegister)
	mux.HandleFunc("/api/invites", s.requireAuth(s.handleInvites))
	mux.HandleFunc("/api/links/parse", s.requireAuth(s.handleParse))
	mux.HandleFunc("/api/batches", s.requireAuth(s.handleCreateBatch))
	mux.HandleFunc("/api/tasks", s.requireAuth(s.handleTasks))
	mux.HandleFunc("/api/tasks/", s.requireAuth(s.handleTaskAction))
	mux.HandleFunc("/api/files", s.requireAuth(s.handleFiles))
	mux.HandleFunc("/api/files/", s.requireAuth(s.handleFileDownload))
	mux.HandleFunc("/api/rules/check-update", s.requireAuth(s.handleRuleCheck))
	mux.HandleFunc("/api/rules/update", s.requireAuth(s.handleRuleUpdate))
	mux.HandleFunc("/", s.handleHealth)
	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	user, err := s.store.Authenticate(r.Context(), req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": s.sessions.Create(user), "user": user})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Invite   string `json:"invite"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	user, err := s.store.RegisterWithInvite(r.Context(), req.Username, req.Password, req.Invite)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": s.sessions.Create(user), "user": user})
}

func (s *Server) handleInvites(w http.ResponseWriter, r *http.Request, user db.User) {
	if user.Role != db.RoleAdmin {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	invite, err := s.store.CreateInvite(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, invite)
}

func (s *Server) handleParse(w http.ResponseWriter, r *http.Request, user db.User) {
	var req struct {
		Links []string `json:"links"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	resources, err := s.parser.Parse(r.Context(), req.Links)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resources)
}

func (s *Server) handleCreateBatch(w http.ResponseWriter, r *http.Request, user db.User) {
	var req struct {
		RawInput  string            `json:"rawInput"`
		Resources []parser.Resource `json:"resources"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	resources := make([]db.Resource, 0, len(req.Resources))
	var requestedBytes int64
	for _, item := range req.Resources {
		requestedBytes += item.SizeBytes
		resources = append(resources, db.Resource{
			Platform: item.Platform, Type: item.Type, URL: item.URL, Title: item.Title,
			Suffix: item.Suffix, ContentType: item.ContentType, SizeBytes: item.SizeBytes,
			Headers: item.Headers,
		})
	}
	usedBytes, err := s.store.UserStorageBytes(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if usedBytes+requestedBytes > s.cfg.DefaultUserQuotaBytes {
		writeError(w, http.StatusBadRequest, "user storage quota exceeded")
		return
	}
	batch, created, err := s.store.CreateBatch(r.Context(), user.ID, req.RawInput, resources)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ids := make([]int64, 0, len(created))
	for _, item := range created {
		if item.Type != "page" {
			ids = append(ids, item.ID)
		}
	}
	tasks, err := s.store.CreateTasks(r.Context(), user.ID, ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": batch, "resources": created, "tasks": tasks})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request, user db.User) {
	tasks, err := s.store.ListTasks(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleTaskAction(w http.ResponseWriter, r *http.Request, user db.User) {
	id, action, ok := parseActionPath(r.URL.Path, "/api/tasks/")
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch action {
	case "cancel":
		if err := s.store.CancelTask(r.Context(), user, id); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.worker.Cancel(id)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "start":
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "queued tasks start automatically"})
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request, user db.User) {
	files, err := s.store.ListFiles(r.Context(), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, files)
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request, user db.User) {
	id, action, ok := parseActionPath(r.URL.Path, "/api/files/")
	if !ok || action != "download" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	file, err := s.store.GetFile(r.Context(), user, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.FileName+`"`)
	http.ServeFile(w, r, file.FilePath)
}

func (s *Server) handleRuleCheck(w http.ResponseWriter, r *http.Request, user db.User) {
	result, err := s.rules.CheckUpdate(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleRuleUpdate(w http.ResponseWriter, r *http.Request, user db.User) {
	if user.Role != db.RoleAdmin {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	result, err := s.rules.Update(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type authHandler func(http.ResponseWriter, *http.Request, db.User)

func (s *Server) requireAuth(next authHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		token := strings.TrimPrefix(header, "Bearer ")
		user, err := s.sessions.Parse(token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r, user)
	}
}

func parseActionPath(rawPath, prefix string) (int64, string, bool) {
	rest := strings.TrimPrefix(rawPath, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) != 2 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, "", false
	}
	return id, parts[1], true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
