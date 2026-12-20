package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Session struct {
	ID         int64
	UserID     int64
	CSRFToken  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
	User       User
}

func (s *Store) CreateSession(
	ctx context.Context,
	userID int64,
	tokenHash []byte,
	csrfToken string,
	expiresAt time.Time,
	ipAddress string,
	userAgent string,
	now time.Time,
) error {
	now = now.UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, csrf_token, expires_at, created_at, last_seen_at, ip_address, user_agent)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, tokenHash, csrfToken, expiresAt.UTC(), now, now, ipAddress, userAgent)
	return normalizeError(err)
}

func (s *Store) SessionByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (*Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.user_id, s.csrf_token, s.expires_at, s.created_at, s.last_seen_at,
		       u.id, u.username, u.email, u.display_name, u.password_hash, u.status, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.status = 'active'
		LIMIT 1`, tokenHash, now.UTC())

	var sess Session
	var u User
	err := row.Scan(
		&sess.ID, &sess.UserID, &sess.CSRFToken, &sess.ExpiresAt, &sess.CreatedAt, &sess.LastSeenAt,
		&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.PasswordHash, &u.Status, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sess.User = u
	return &sess, nil
}

func (s *Store) DeleteSession(ctx context.Context, sessionID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionID)
	return normalizeError(err)
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TouchSession 最多每五分钟更新一次 last_seen_at，避免每个请求都产生写入。
func (s *Store) TouchSession(ctx context.Context, sessionID int64, now time.Time) error {
	now = now.UTC()
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ? WHERE id = ? AND last_seen_at < ?`,
		now, sessionID, now.Add(-5*time.Minute))
	return normalizeError(err)
}
