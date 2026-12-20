package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type AuditLog struct {
	ID          int64
	ProjectID   int64
	ActorUserID *int64
	ActorName   string
	Action      string
	EntityType  string
	EntityID    *int64
	Summary     string
	CreatedAt   time.Time
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// insertAudit 必须在业务事务内调用；actor 的显示名按当时快照保存，
// 之后账号被停用或删除也不影响审计可读性。
func insertAudit(ctx context.Context, q execer, projectID, actorUserID int64, action, entityType string, entityID int64, summary string, details any, now time.Time) error {
	var actorName string
	err := q.QueryRowContext(ctx, `SELECT display_name FROM users WHERE id = ?`, actorUserID).Scan(&actorName)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	return insertAuditActor(ctx, q, projectID, &actorUserID, actorName, action, entityType, entityID, summary, details, now)
}

// insertAuditActor 允许系统/Agent 事件使用 nil actorUserID 加姓名快照，也供人类事件复用。
func insertAuditActor(ctx context.Context, q execer, projectID int64, actorUserID *int64, actorName, action, entityType string, entityID int64, summary string, details any, now time.Time) error {
	var detailsValue any
	if details != nil {
		detailsValue = details
	}
	_, err := q.ExecContext(ctx, `
		INSERT INTO audit_logs
			(project_id, actor_user_id, actor_display_name, action_code, entity_type, entity_id, summary, details, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, actorUserID, actorName, action, entityType, entityID, truncateRunes(summary, 255), detailsValue, now.UTC())
	return normalizeError(err)
}

func (s *Store) ListAuditLogs(ctx context.Context, projectID int64, limit int) ([]AuditLog, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, project_id, actor_user_id, actor_display_name, action_code, entity_type, entity_id, summary, created_at
		FROM audit_logs
		WHERE project_id = ?
		ORDER BY id DESC
		LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]AuditLog, 0)
	for rows.Next() {
		var log AuditLog
		var actorID, entityID sql.NullInt64
		if err := rows.Scan(&log.ID, &log.ProjectID, &actorID, &log.ActorName, &log.Action, &log.EntityType, &entityID, &log.Summary, &log.CreatedAt); err != nil {
			return nil, err
		}
		if actorID.Valid {
			id := actorID.Int64
			log.ActorUserID = &id
		}
		if entityID.Valid {
			id := entityID.Int64
			log.EntityID = &id
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
