package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var ErrAgentTaskState = errors.New("store: task is not in the state required for agent completion")

func projectNameTx(ctx context.Context, q queryer, projectID int64) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = ?`, projectID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

func taskAgentInputJSON(projectName string, brief *ProjectBrief, task *Task) ([]byte, error) {
	dueDate := ""
	if brief.DueDate != nil {
		dueDate = *brief.DueDate
	}
	return json.Marshal(map[string]any{
		"projectName": projectName, "briefRevisionId": brief.ID, "briefVersion": brief.Version,
		"goal": brief.Goal, "deliverables": brief.Deliverables, "focusAreas": brief.FocusAreas,
		"constraints": brief.Constraints, "dueDate": dueDate,
		"taskId": task.ID, "taskTitle": task.Title, "taskDescription": task.Description,
		"agentKey": *task.AssigneeAgentKey,
	})
}

func insertTaskAgentRunTx(ctx context.Context, tx *sql.Tx, projectName string, brief *ProjectBrief, task *Task, now time.Time) (int64, error) {
	if task.AssigneeAgentKey == nil {
		return 0, ErrAgentTaskState
	}
	input, err := taskAgentInputJSON(projectName, brief, task)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO agent_runs
			(project_id, task_id, agent_key, triggered_by_user_id, triggered_by_name, trigger_message_id,
			 brief_revision_id, status, attempt_count, input_json, created_at, updated_at)
		VALUES (?, ?, ?, NULL, '系统调度', NULL, ?, 'queued', 0, ?, ?, ?)`,
		task.ProjectID, task.ID, *task.AssigneeAgentKey, brief.ID, string(input), now, now)
	if err != nil {
		return 0, normalizeError(err)
	}
	return res.LastInsertId()
}

// enqueueTaskAgentRetryTx 在退回 Agent 修订的同一事务里排入下一次运行。
// 没有项目简报时跳过，不阻止退回审核本身完成。
func enqueueTaskAgentRetryTx(ctx context.Context, tx *sql.Tx, task *Task, now time.Time) error {
	if task.AssigneeAgentKey == nil || !IsTaskAgentKey(*task.AssigneeAgentKey) {
		return nil
	}
	name, err := projectNameTx(ctx, tx, task.ProjectID)
	if err != nil {
		return err
	}
	brief, err := getLatestBrief(ctx, tx, task.ProjectID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = insertTaskAgentRunTx(ctx, tx, name, brief, task, now)
	return err
}

// DispatchReadyAgentTasks 为依赖已全部完成、尚未开始的 Agent 任务入队并开始。
// 没有项目简报时不会派发，任务保持 todo，等人类补全简报。
func (s *Store) DispatchReadyAgentTasks(ctx context.Context, now time.Time) (int, error) {
	now = now.UTC()
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id
		FROM tasks t
		WHERE t.status = 'todo' AND t.assignee_agent_key IN (?, ?)
		  AND t.project_id NOT IN (SELECT id FROM projects WHERE agent_paused = TRUE)
		  AND NOT EXISTS (
			SELECT 1 FROM task_dependencies d JOIN tasks dep ON dep.id = d.depends_on_task_id
			WHERE d.task_id = t.id AND dep.status <> 'done'
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM agent_runs r WHERE r.task_id = t.id AND r.status IN ('queued', 'running')
		  )
		ORDER BY t.id ASC
		LIMIT 20`, ResearchAgentKey, WritingAgentKey)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	dispatched := 0
	for _, id := range ids {
		ok, err := s.dispatchReadyAgentTask(ctx, id, now)
		if err != nil {
			return dispatched, err
		}
		if ok {
			dispatched++
		}
	}
	return dispatched, nil
}

func (s *Store) dispatchReadyAgentTask(ctx context.Context, taskID int64, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	if err := tx.QueryRowContext(ctx, `SELECT project_id FROM tasks WHERE id = ?`, taskID).Scan(&projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return false, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if task.Status != "todo" || task.AssigneeAgentKey == nil || !IsTaskAgentKey(*task.AssigneeAgentKey) {
		return false, nil
	}
	if err := ensureTaskDependenciesDone(ctx, tx, task.ID); err != nil {
		if errors.Is(err, ErrTaskBlocked) {
			return false, nil
		}
		return false, err
	}
	var activeID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM agent_runs WHERE task_id = ? AND status IN ('queued', 'running') ORDER BY id DESC LIMIT 1`, task.ID).Scan(&activeID)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	name, err := projectNameTx(ctx, tx, projectID)
	if err != nil {
		return false, err
	}
	brief, err := getLatestBrief(ctx, tx, projectID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	runID, err := insertTaskAgentRunTx(ctx, tx, name, brief, task, now)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET status = 'in_progress', started_at = ?, updated_at = ? WHERE id = ?`, now, now, task.ID); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return false, err
	}
	summary := "将任务「" + task.Title + "」自动派发给" + AgentDisplayName(*task.AssigneeAgentKey)
	details, _ := json.Marshal(map[string]any{"agentKey": *task.AssigneeAgentKey, "runId": runID})
	if err := insertAuditActor(ctx, tx, projectID, nil, "系统调度", "task.dispatched", "task", task.ID, summary,
		string(details), now); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// CompleteTaskAgentRun 把 Agent 的产出写为 pending 修订、任务 in_review、运行 succeeded、频道回复和审计，
// 全部在一个事务中完成；若任务被取消/状态改变，返回 ErrAgentTaskState 让 worker 记为失败。
func (s *Store) CompleteTaskAgentRun(ctx context.Context, run *AgentRun, content, outputJSON, replyBody string, now time.Time) error {
	now = now.UTC()
	if run == nil || run.TaskID == nil || !IsTaskAgentKey(run.AgentKey) {
		return ErrAgentTaskState
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectForPlan(ctx, tx, run.ProjectID); err != nil {
		return err
	}
	var status string
	var cancelRequestedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT status, cancel_requested_at FROM agent_runs WHERE id = ? FOR UPDATE`, run.ID).Scan(&status, &cancelRequestedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "running" {
		return ErrAgentRunNotRunning
	}
	if cancelRequestedAt.Valid {
		return ErrAgentRunCancelled
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, *run.TaskID))
	if err != nil {
		return err
	}
	if task.ProjectID != run.ProjectID || task.Status != "in_progress" || task.AssigneeAgentKey == nil || *task.AssigneeAgentKey != run.AgentKey {
		return ErrAgentTaskState
	}
	agentName := AgentDisplayName(run.AgentKey)
	var documentID int64
	var documentTitle string
	var latestNo int
	var latestStatus string
	docErr := tx.QueryRowContext(ctx, `SELECT id, title FROM documents WHERE task_id = ? FOR UPDATE`, task.ID).Scan(&documentID, &documentTitle)
	isNewDocument := errors.Is(docErr, sql.ErrNoRows)
	if docErr != nil && !isNewDocument {
		return docErr
	}
	if isNewDocument {
		documentTitle = task.Title
		res, err := tx.ExecContext(ctx, `
			INSERT INTO documents (project_id, task_id, title, created_by_user_id, created_by_name, created_at, updated_at)
			VALUES (?, ?, ?, NULL, ?, ?, ?)`, run.ProjectID, task.ID, documentTitle, agentName, now, now)
		if err != nil {
			return normalizeError(err)
		}
		documentID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		err = tx.QueryRowContext(ctx, `
			SELECT revision_no, status FROM document_revisions
			WHERE document_id = ? ORDER BY revision_no DESC, id DESC LIMIT 1 FOR UPDATE`, documentID).Scan(&latestNo, &latestStatus)
		if errors.Is(err, sql.ErrNoRows) {
			isNewDocument = true
		} else if err != nil {
			return err
		}
		if !isNewDocument {
			if latestStatus == "pending" {
				return ErrRevisionPending
			}
			if latestStatus != "changes_requested" {
				return ErrDocumentState
			}
		}
	}
	revisionNo := latestNo + 1
	if isNewDocument {
		revisionNo = 1
	}
	agentKey := run.AgentKey
	revisionID, err := insertRevisionTx(ctx, tx, documentID, run.ProjectID, revisionNo, content, "agent", nil, &agentKey, agentName, now)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE documents SET updated_at = ? WHERE id = ?`, now, documentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET status = 'in_review', submitted_at = ?, last_review_comment = NULL, updated_at = ? WHERE id = ?`,
		now, now, task.ID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE agent_runs
		SET status = 'succeeded', output_json = ?, error_message = NULL, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = 'running'`, outputJSON, now, now, run.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrAgentRunNotRunning
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO messages (project_id, author_kind, author_name, agent_key, agent_run_id, body, created_at)
		VALUES (?, 'agent', ?, ?, ?, ?, ?)`,
		run.ProjectID, agentName, run.AgentKey, run.ID, replyBody, now); err != nil {
		return normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, run.ProjectID); err != nil {
		return err
	}
	if err := insertRevisionSubmittedAudit(ctx, tx, run.ProjectID, nil, agentName, task.Title, revisionNo, revisionID, now); err != nil {
		return err
	}
	return tx.Commit()
}
