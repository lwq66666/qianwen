package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// SetAgentPaused 暂停/恢复项目的 Agent 自动化。暂停后 worker 不再派发或认领新运行，
// 已经 running 的请求会继续到结束；人类仍可取消正在排队的运行。
func (s *Store) SetAgentPaused(ctx context.Context, projectID, actorUserID int64, paused bool, now time.Time) error {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	actorName, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID)
	if err != nil {
		return err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET agent_paused = ?, updated_at = ? WHERE id = ?`, paused, now, projectID); err != nil {
		return err
	}
	action := "agent.resumed"
	summary := "恢复了项目的 Agent 自动化"
	if paused {
		action = "agent.paused"
		summary = "暂停了项目的 Agent 自动化"
	}
	if err := insertAudit(ctx, tx, projectID, actorUserID, action, "project", projectID, summary, nil, now); err != nil {
		return err
	}
	if actorName == "" {
		return ErrNotFound
	}
	return tx.Commit()
}

// CancelAgentRun 取消 queued 运行，或给 running 运行写入取消请求（worker 在当前请求返回后丢弃结果）。
func (s *Store) CancelAgentRun(ctx context.Context, projectID, runID, actorUserID int64, now time.Time) (*AgentRun, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID); err != nil {
		return nil, err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	run, err := scanAgentRun(tx.QueryRowContext(ctx, `
		SELECT id, project_id, task_id, agent_key, triggered_by_user_id, triggered_by_name, trigger_message_id,
		       brief_revision_id, status, attempt_count, input_json, output_json, error_message, cancel_requested_at,
		       created_at, started_at, finished_at, updated_at
		FROM agent_runs WHERE id = ? FOR UPDATE`, runID))
	if err != nil {
		return nil, err
	}
	if run.ProjectID != projectID {
		return nil, ErrNotFound
	}
	if run.Status == "cancelled" || (run.Status == "running" && run.CancelRequestedAt != nil) {
		return run, nil
	}
	if run.Status == "queued" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_runs SET status = 'cancelled', cancel_requested_at = COALESCE(cancel_requested_at, ?),
			       finished_at = ?, updated_at = ? WHERE id = ? AND status = 'queued'`, now, now, now, run.ID); err != nil {
			return nil, err
		}
		run.Status = "cancelled"
		run.CancelRequestedAt = &now
		run.FinishedAt = &now
		run.UpdatedAt = now
		if err := insertAudit(ctx, tx, projectID, actorUserID, "agent.cancelled", "agent_run", run.ID,
			"取消了"+AgentDisplayName(run.AgentKey)+"的排队运行", nil, now); err != nil {
			return nil, err
		}
	} else if run.Status == "running" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_runs SET cancel_requested_at = ?, updated_at = ? WHERE id = ? AND status = 'running'`, now, now, run.ID); err != nil {
			return nil, err
		}
		run.CancelRequestedAt = &now
		run.UpdatedAt = now
		if err := insertAudit(ctx, tx, projectID, actorUserID, "agent.cancel_requested", "agent_run", run.ID,
			"请求取消"+AgentDisplayName(run.AgentKey)+"的运行，等待当前步骤结束", nil, now); err != nil {
			return nil, err
		}
	} else {
		return nil, ErrAgentRunTerminal
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return run, nil
}

// FinishCancelledAgentRun 在 worker 收到取消请求并丢弃结果后，把 running 运行标为 cancelled 并解释。
func (s *Store) FinishCancelledAgentRun(ctx context.Context, runID int64, replyBody string, now time.Time) error {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var projectID int64
	var agentKey string
	var status string
	var cancelAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `
		SELECT project_id, agent_key, status, cancel_requested_at FROM agent_runs WHERE id = ? FOR UPDATE`, runID).
		Scan(&projectID, &agentKey, &status, &cancelAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status == "cancelled" {
		return tx.Commit()
	}
	if status != "running" || !cancelAt.Valid {
		return ErrAgentRunNotRunning
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_runs SET status = 'cancelled', finished_at = ?, updated_at = ? WHERE id = ? AND status = 'running'`,
		now, now, runID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO messages (project_id, author_kind, author_name, agent_key, agent_run_id, body, created_at)
		VALUES (?, 'agent', ?, ?, ?, ?, ?)`,
		projectID, AgentDisplayName(agentKey), agentKey, runID, truncateRunes(replyBody, 2000), now); err != nil {
		return normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// ReassignTask 只允许改派尚未开始（todo）的任务。新负责人必须是当前项目成员或内置任务 Agent。
// 调用方已校验参数二选一及目标合法性。
func (s *Store) ReassignTask(ctx context.Context, taskID, actorUserID int64, assigneeUserID *int64, assigneeAgentKey *string, now time.Time) (*Task, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var projectID int64
	if err := tx.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id = ?`, taskID).Scan(&projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	if _, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID); err != nil {
		return nil, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		return nil, err
	}
	if task.Status != "todo" {
		return nil, ErrInvalidTaskTransition
	}
	var targetName string
	if assigneeUserID != nil {
		err := tx.QueryRowContext(ctx, `
			SELECT u.display_name FROM project_members pm JOIN users u ON u.id = pm.user_id
			WHERE pm.project_id = ? AND pm.user_id = ? AND u.status = 'active'`, projectID, *assigneeUserID).Scan(&targetName)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	} else if assigneeAgentKey != nil {
		targetName = AgentDisplayName(*assigneeAgentKey)
	} else {
		return nil, ErrInvalidTaskTransition
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET assignee_user_id = ?, assignee_agent_key = ?, updated_at = ? WHERE id = ?`,
		assigneeUserID, assigneeAgentKey, now, taskID); err != nil {
		return nil, normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	details, _ := json.Marshal(map[string]any{"assigneeUserId": assigneeUserID, "assigneeAgentKey": assigneeAgentKey})
	if err := insertAudit(ctx, tx, projectID, actorUserID, "task.reassigned", "task", taskID,
		"把任务「"+task.Title+"」改派给"+targetName, string(details), now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	task.AssigneeUserID = assigneeUserID
	task.AssigneeAgentKey = assigneeAgentKey
	task.UpdatedAt = now
	return task, nil
}

// RetryAgentTask 为已派发但失败/取消后停在 in_progress 的 Agent 任务重新入队（不重复创建修订）。
func (s *Store) RetryAgentTask(ctx context.Context, taskID, actorUserID int64, now time.Time) (int64, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var projectID int64
	if err := tx.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id = ?`, taskID).Scan(&projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return 0, err
	}
	actorName, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID)
	if err != nil {
		return 0, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		return 0, err
	}
	if task.Status != "in_progress" || task.AssigneeAgentKey == nil || !IsTaskAgentKey(*task.AssigneeAgentKey) {
		return 0, ErrInvalidTaskTransition
	}
	var activeID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM agent_runs WHERE task_id = ? AND status IN ('queued', 'running') ORDER BY id DESC LIMIT 1`, task.ID).Scan(&activeID)
	if err == nil {
		return 0, ErrAgentBusy
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var latestStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT r.status FROM documents d JOIN document_revisions r ON r.document_id = d.id
		WHERE d.task_id = ? ORDER BY r.revision_no DESC LIMIT 1`, task.ID).Scan(&latestStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if err == nil && latestStatus != "changes_requested" {
		if latestStatus == "pending" {
			return 0, ErrRevisionPending
		}
		return 0, ErrDocumentState
	}
	name, err := projectNameTx(ctx, tx, projectID)
	if err != nil {
		return 0, err
	}
	brief, err := getLatestBrief(ctx, tx, projectID)
	if errors.Is(err, ErrNotFound) {
		return 0, ErrBriefRequired
	}
	if err != nil {
		return 0, err
	}
	runID, err := insertTaskAgentRunTx(ctx, tx, name, brief, task, now)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return 0, err
	}
	if err := insertAudit(ctx, tx, projectID, actorUserID, "task.retry_requested", "task", taskID,
		actorName+"重新派发了任务「"+task.Title+"」给"+AgentDisplayName(*task.AssigneeAgentKey), nil, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return runID, nil
}
