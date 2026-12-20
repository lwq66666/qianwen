package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type ProjectBrief struct {
	ID            int64
	ProjectID     int64
	Version       int
	Goal          string
	Deliverables  string
	FocusAreas    string
	Constraints   string
	DueDate       *string
	CreatedBy     int64
	CreatedByName string
	CreatedAt     time.Time
}

// BriefInput 是已经由 HTTP 层完成长度/日期校验的简报内容。
type BriefInput struct {
	Goal         string
	Deliverables string
	FocusAreas   string
	Constraints  string
	DueDate      *string
}

func (s *Store) GetLatestBrief(ctx context.Context, projectID int64) (*ProjectBrief, error) {
	return getLatestBrief(ctx, s.db, projectID)
}

func getLatestBrief(ctx context.Context, q queryer, projectID int64) (*ProjectBrief, error) {
	row := q.QueryRowContext(ctx, `
		SELECT b.id, b.project_id, b.version, b.goal, b.deliverables, b.focus_areas, b.constraint_notes,
		       b.due_date, b.created_by, u.display_name, b.created_at
		FROM project_brief_revisions b
		JOIN users u ON u.id = b.created_by
		WHERE b.project_id = ?
		ORDER BY b.version DESC, b.id DESC
		LIMIT 1`, projectID)
	var brief ProjectBrief
	var dueDate sql.NullTime
	err := row.Scan(
		&brief.ID, &brief.ProjectID, &brief.Version, &brief.Goal, &brief.Deliverables, &brief.FocusAreas,
		&brief.Constraints, &dueDate, &brief.CreatedBy, &brief.CreatedByName, &brief.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	brief.DueDate = dateStringPointer(dueDate)
	return &brief, nil
}

// SaveBriefRevision 追加一个新版本。项目行锁让并发保存得到不同版本号。
func (s *Store) SaveBriefRevision(ctx context.Context, projectID, actorUserID int64, input BriefInput, now time.Time) (*ProjectBrief, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	var currentVersion int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM project_brief_revisions WHERE project_id = ?`, projectID).Scan(&currentVersion); err != nil {
		return nil, err
	}
	version := currentVersion + 1
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_brief_revisions
			(project_id, version, goal, deliverables, focus_areas, constraint_notes, due_date, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, version, input.Goal, input.Deliverables, input.FocusAreas, input.Constraints,
		input.DueDate, actorUserID, now); err != nil {
		return nil, normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetLatestBrief(ctx, projectID)
}
