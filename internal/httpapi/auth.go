package httpapi

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"
	"unicode/utf8"

	"tongzhou.local/app/internal/auth"
	"tongzhou.local/app/internal/store"
)

type sessionContextKey struct{}

func sessionFromContext(ctx context.Context) *store.Session {
	session, _ := ctx.Value(sessionContextKey{}).(*store.Session)
	return session
}

type userDTO struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	Email       string    `json:"email,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

func makeUserDTO(user store.User, includeEmail bool) userDTO {
	dto := userDTO{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		CreatedAt:   user.CreatedAt,
	}
	if includeEmail {
		dto.Email = user.Email
	}
	return dto
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	session, err := s.readSession(r)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// 浏览器可能保留着过期 Cookie，顺手清掉；没有 Cookie 也没有问题。
			if _, cookieErr := r.Cookie(sessionCookieName); cookieErr == nil {
				s.clearSessionCookie(w)
			}
			writeData(w, http.StatusOK, map[string]any{"authenticated": false})
			return
		}
		fail(w, "read session", err)
		return
	}
	s.touchSessionIfNeeded(r.Context(), session)
	writeData(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"user":          makeUserDTO(session.User, true),
		"csrfToken":     session.CSRFToken,
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var raw auth.RegisterInput
	if !decodeJSON(w, r, &raw) {
		return
	}
	in := auth.NormalizeRegister(raw)
	if fields := auth.ValidateRegister(in); len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查填写内容。", fields)
		return
	}

	usernameTaken, err := s.store.UsernameExists(r.Context(), in.Username)
	if err != nil {
		fail(w, "check username", err)
		return
	}
	emailTaken, err := s.store.EmailExists(r.Context(), in.Email)
	if err != nil {
		fail(w, "check email", err)
		return
	}
	if usernameTaken || emailTaken {
		fields := make(map[string]string)
		if usernameTaken {
			fields["username"] = "这个用户名已被使用，换一个试试"
		}
		if emailTaken {
			fields["email"] = "这个邮箱已注册，可以直接登录"
		}
		writeError(w, http.StatusConflict, "ACCOUNT_TAKEN", "用户名或邮箱已被使用。", fields)
		return
	}

	hash, err := auth.HashPassword(in.Password, s.cfg.BcryptCost)
	if err != nil {
		fail(w, "hash password", err)
		return
	}
	now := s.now()
	user, err := s.store.CreateUser(r.Context(), in.Username, in.Email, in.DisplayName, hash, now)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			// 并发注册同一用户名/邮箱时由唯一索引兜底。
			writeError(w, http.StatusConflict, "ACCOUNT_TAKEN", "用户名或邮箱已被使用，请换一组信息再试。", nil)
			return
		}
		fail(w, "create user", err)
		return
	}

	csrfToken, err := s.startSession(w, r, user)
	if err != nil {
		fail(w, "start session after register", err)
		return
	}
	writeData(w, http.StatusCreated, map[string]any{
		"user":      makeUserDTO(*user, true),
		"csrfToken": csrfToken,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var raw auth.LoginInput
	if !decodeJSON(w, r, &raw) {
		return
	}
	in := auth.NormalizeLogin(raw)
	if fields := auth.ValidateLogin(in); len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请输入用户名或邮箱和密码。", fields)
		return
	}

	user, err := s.store.UserByAccount(r.Context(), in.Account)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// 执行一次耗时相当的计算，避免通过响应时间枚举账号。
			_ = auth.VerifyPassword(s.dummyHash, in.Password)
			writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码不正确。", nil)
			return
		}
		fail(w, "find user for login", err)
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, in.Password) {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码不正确。", nil)
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "ACCOUNT_DISABLED", "该账号已停用，请联系项目管理员。", nil)
		return
	}

	csrfToken, err := s.startSession(w, r, user)
	if err != nil {
		fail(w, "start session after login", err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{
		"user":      makeUserDTO(*user, true),
		"csrfToken": csrfToken,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	session := sessionFromContext(r.Context())
	if session == nil {
		writeError(w, http.StatusUnauthorized, "AUTH_REQUIRED", "请先登录。", nil)
		return
	}
	if err := s.store.DeleteSession(r.Context(), session.ID); err != nil {
		fail(w, "delete session", err)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := s.readSession(r)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				s.clearSessionCookie(w)
				writeError(w, http.StatusUnauthorized, "AUTH_REQUIRED", "登录状态已失效，请重新登录。", nil)
				return
			}
			fail(w, "read session", err)
			return
		}

		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			// 读请求不需要 CSRF 令牌。
		default:
			token := r.Header.Get("X-CSRF-Token")
			if token == "" || !auth.SecureEqual(token, session.CSRFToken) {
				writeError(w, http.StatusForbidden, "CSRF_INVALID", "请求校验失败，请刷新页面后重试。", nil)
				return
			}
		}

		s.touchSessionIfNeeded(r.Context(), session)
		next(w, r.WithContext(contextWithSession(r.Context(), session)))
	})
}

func (s *Server) readSession(r *http.Request) (*store.Session, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" || len(cookie.Value) > 256 {
		return nil, store.ErrNotFound
	}
	session, err := s.store.SessionByTokenHash(r.Context(), auth.HashSessionToken(cookie.Value), s.now())
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user *store.User) (string, error) {
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", err
	}
	csrfToken, err := auth.NewCSRFToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	expiresAt := now.Add(s.cfg.SessionTTL)
	ipAddress := clientIP(r)
	userAgent := truncateRunes(r.UserAgent(), 512)

	if err := s.store.CreateSession(r.Context(), user.ID, tokenHash, csrfToken, expiresAt, ipAddress, userAgent, now); err != nil {
		return "", err
	}
	s.setSessionCookie(w, token, expiresAt)
	return csrfToken, nil
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(s.cfg.SessionTTL / time.Second),
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) touchSessionIfNeeded(ctx context.Context, session *store.Session) {
	if s.now().Sub(session.LastSeenAt) < 5*time.Minute {
		return
	}
	if err := s.store.TouchSession(ctx, session.ID, s.now()); err != nil {
		// 这是一个非关键优化，不应让正常请求失败。
		log.Printf("touch session: %v", err)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return truncateRunes(host, 45)
	}
	return truncateRunes(r.RemoteAddr, 45)
}

func truncateRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}
