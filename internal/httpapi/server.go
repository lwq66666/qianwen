package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"runtime/debug"
	"strings"
	"time"

	"tongzhou.local/app/internal/auth"
	"tongzhou.local/app/internal/config"
	"tongzhou.local/app/internal/store"
)

const (
	sessionCookieName = "tz_session"
	cspPolicy         = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
)

type Server struct {
	cfg        config.Config
	db         *sql.DB
	store      *store.Store
	static     fs.FS
	index      []byte
	fileServer http.Handler
	dummyHash  string
	now        func() time.Time
	handler    http.Handler
}

func New(cfg config.Config, db *sql.DB, staticFS fs.FS) (*Server, error) {
	index, err := fs.ReadFile(staticFS, "index.html")
	if err != nil {
		return nil, err
	}
	// 即使用户不存在也执行一次 bcrypt 比较，避免通过响应时间判断账号是否存在。
	dummyHash, err := auth.HashPassword("tongzhou-timing-equalizer", cfg.BcryptCost)
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg:        cfg,
		db:         db,
		store:      store.New(db),
		static:     staticFS,
		index:      index,
		fileServer: http.FileServer(http.FS(staticFS)),
		dummyHash:  dummyHash,
		now:        func() time.Time { return time.Now().UTC() },
	}

	var handler http.Handler = s.routes()
	handler = s.sameOrigin(handler)
	handler = s.logRequests(handler)
	handler = s.recoverPanic(handler)
	handler = s.securityHeaders(handler)
	s.handler = handler
	return s, nil
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.Handle("POST /api/auth/logout", s.requireAuth(s.handleLogout))

	mux.Handle("GET /api/projects", s.requireAuth(s.handleListProjects))
	mux.Handle("POST /api/projects", s.requireAuth(s.handleCreateProject))
	mux.Handle("GET /api/projects/{id}", s.requireAuth(s.handleGetProject))
	mux.Handle("POST /api/projects/{id}/members", s.requireAuth(s.handleAddMember))
	mux.Handle("DELETE /api/projects/{id}/members/{userId}", s.requireAuth(s.handleRemoveMember))

	mux.Handle("GET /api/projects/{id}/task-plan", s.requireAuth(s.handleGetTaskPlan))
	mux.Handle("PUT /api/projects/{id}/task-plan", s.requireAuth(s.handleSaveTaskPlan))
	mux.Handle("POST /api/projects/{id}/task-plan/confirm", s.requireAuth(s.handleConfirmTaskPlan))
	mux.Handle("GET /api/projects/{id}/tasks", s.requireAuth(s.handleListTasks))
	mux.Handle("GET /api/projects/{id}/audit-logs", s.requireAuth(s.handleListAuditLogs))

	mux.Handle("GET /api/projects/{id}/brief", s.requireAuth(s.handleGetBrief))
	mux.Handle("PUT /api/projects/{id}/brief", s.requireAuth(s.handleSaveBrief))
	mux.Handle("GET /api/projects/{id}/messages", s.requireAuth(s.handleListMessages))
	mux.Handle("POST /api/projects/{id}/messages", s.requireAuth(s.handlePostMessage))
	mux.Handle("GET /api/projects/{id}/agent-runs", s.requireAuth(s.handleListAgentRuns))
	mux.Handle("POST /api/projects/{id}/agent-pause", s.requireAuth(s.handleSetAgentPaused))
	mux.Handle("POST /api/projects/{id}/agent-runs/{runId}/cancel", s.requireAuth(s.handleCancelAgentRun))
	mux.Handle("POST /api/projects/{id}/tasks/{taskId}/reassign", s.requireAuth(s.handleReassignTask))
	mux.Handle("POST /api/projects/{id}/tasks/{taskId}/agent-retry", s.requireAuth(s.handleRetryAgentTask))

	mux.Handle("GET /api/projects/{id}/documents", s.requireAuth(s.handleListDocuments))
	mux.Handle("POST /api/projects/{id}/documents", s.requireAuth(s.handleCreateDocument))
	mux.Handle("POST /api/projects/{id}/documents/{docId}/revisions", s.requireAuth(s.handleAddDocumentRevision))
	mux.Handle("POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/approve", s.requireAuth(s.handleApproveDocumentRevision))
	mux.Handle("POST /api/projects/{id}/documents/{docId}/revisions/{revisionId}/reject", s.requireAuth(s.handleRejectDocumentRevision))
	mux.Handle("GET /api/projects/{id}/knowledge", s.requireAuth(s.handleKnowledgeSearch))

	mux.Handle("POST /api/tasks/{id}/start", s.requireAuth(s.handleTaskStart))
	mux.Handle("POST /api/tasks/{id}/submit", s.requireAuth(s.handleTaskSubmit))
	mux.Handle("POST /api/tasks/{id}/approve", s.requireAuth(s.handleTaskApprove))
	mux.Handle("POST /api/tasks/{id}/reject", s.requireAuth(s.handleTaskReject))
	mux.Handle("POST /api/tasks/{id}/cancel", s.requireAuth(s.handleTaskCancel))

	mux.HandleFunc("/api/", s.handleAPINotFound)
	mux.HandleFunc("/", s.handleStatic)
	return mux
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "接口不存在。", nil)
}

// handleStatic 服务 index.html 与 assets/ 下的静态文件；
// 其他不带扩展名的路径回退到 index.html，让前端 History 路由刷新也能工作。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p != "" && p != "index.html" && !strings.HasPrefix(p, "api/") {
		info, err := fs.Stat(s.static, p)
		if err == nil && !info.IsDir() {
			r2 := r.Clone(r.Context())
			u := *r.URL
			u.Path = "/" + p
			r2.URL = &u
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=300")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			s.fileServer.ServeHTTP(w, r2)
			return
		}
		if (err == nil && info.IsDir()) || path.Ext(p) != "" || strings.HasPrefix(p, "assets/") {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(s.index))
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", cspPolicy)
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if s.cfg.CookieSecure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
				writeError(w, http.StatusForbidden, "CSRF_INVALID", "请求来源校验失败。", nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(p)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func (s *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic serving %s %s: %v\n%s", r.Method, r.URL.Path, recovered, debug.Stack())
				writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时出了点问题，请稍后重试。", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func contextWithSession(ctx context.Context, session *store.Session) context.Context {
	return context.WithValue(ctx, sessionContextKey{}, session)
}
