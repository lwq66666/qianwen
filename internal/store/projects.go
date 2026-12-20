package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Project struct {
	ID            int64
	Name          string
	Description   string
	OwnerID       int64
	OwnerUsername string
	OwnerName     string
	Status        string
	AgentPaused   bool
	Role          string
	MemberCount   int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Member struct {
	UserID      int64
	Username    string
	DisplayName string
	Role        string
	JoinedAt    time.Time
}

const projectSelect = `
	SELECT p.id, p.name, p.description, p.owner_id, p.status, p.agent_paused, pm.role,
	       owner.username, owner.display_name, p.created_at, p.updated_at,
	       (SELECT COUNT(*) FROM project_members mc WHERE mc.project_id = p.id)
	FROM projects p
	JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = ?
	JOIN users owner ON owner.id = p.owner_id
`

func scanProject(row scanner) (*Project, error) {
	var p Project
	err := row.Scan(
		&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.Status, &p.AgentPaused, &p.Role,
		&p.OwnerUsername, &p.OwnerName, &p.CreatedAt, &p.UpdatedAt, &p.MemberCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) CreateProject(ctx context.Context, ownerID int64, name, description string, now time.Time) (*Project, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO projects (name, description, owner_id, status, created_at, updated_at)
		 VALUES (?, ?, ?, 'active', ?, ?)`, name, description, ownerID, now, now)
	if err != nil {
		return nil, normalizeError(err)
	}
	projectID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES (?, ?, 'owner', ?)`,
		projectID, ownerID, now); err != nil {
		return nil, normalizeError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ProjectByIDForUser(ctx, projectID, ownerID)
}

func (s *Store) ListProjectsForUser(ctx context.Context, userID int64) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx,
		projectSelect+` WHERE p.status = 'active' ORDER BY p.updated_at DESC, p.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := make([]Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return projects, nil
}

func (s *Store) ProjectByIDForUser(ctx context.Context, projectID, userID int64) (*Project, error) {
	row := s.db.QueryRowContext(ctx, projectSelect+` WHERE p.id = ? LIMIT 1`, userID, projectID)
	return scanProject(row)
}

func (s *Store) ListMembers(ctx context.Context, projectID int64) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.display_name, pm.role, pm.joined_at
		FROM project_members pm
		JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = ?
		ORDER BY FIELD(pm.role, 'owner', 'member'), pm.joined_at ASC, u.id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]Member, 0)
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return members, nil
}

func (s *Store) Member(ctx context.Context, projectID, userID int64) (*Member, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.display_name, pm.role, pm.joined_at
		FROM project_members pm
		JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = ? AND pm.user_id = ?`, projectID, userID)
	var m Member
	err := row.Scan(&m.UserID, &m.Username, &m.DisplayName, &m.Role, &m.JoinedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) AddMember(ctx context.Context, projectID, userID int64, now time.Time) (*Member, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`,
		projectID, userID, now); err != nil {
		return nil, normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Member(ctx, projectID, userID)
}

func (s *Store) RemoveMember(ctx context.Context, projectID, userID int64, now time.Time) error {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`DELETE FROM project_members WHERE project_id = ? AND user_id = ? AND role = 'member'`, projectID, userID)
	if err != nil {
		return normalizeError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	// 成员被移出项目时，不能留下只能由“已不在项目中的人”推进的任务。
	// 任务保留但变为待认领；已经开始的未分配任务由任意项目成员接手提交。
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET assignee_user_id = NULL, updated_at = ?
		WHERE project_id = ? AND assignee_user_id = ?`, now, projectID, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE task_plan_items tpi
		JOIN task_plans tp ON tp.id = tpi.plan_id
		SET tpi.assignee_user_id = NULL
		WHERE tp.project_id = ? AND tpi.assignee_user_id = ?`, projectID, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return err
	}
	return tx.Commit()
}
