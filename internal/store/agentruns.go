package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const (
	ProjectManagerAgentKey  = "project_manager"
	ProjectManagerAgentName = "项目经理 Agent"
)

var (
	ErrAgentBusy          = errors.New("store: an agent run is already active for this project")
	ErrBriefRequired      = errors.New("store: project brief is required before mentioning the project manager")
	ErrPlanExists         = errors.New("store: a task plan already exists for this project")
	ErrAgentRunNotRunning = errors.New("store: agent run is not running")
	ErrAgentRunCancelled  = errors.New("store: agent run was cancelled by a human")
	ErrAgentRunTerminal   = errors.New("store: agent run is already in a terminal state")
)

type AgentRun struct {
	ID                int64
	ProjectID         int64
	TaskID            *int64
	AgentKey          string
	TriggeredByUserID *int64
	TriggeredByName   string
	TriggerMessageID  *int64
	BriefRevisionID   *int64
	Status            string
	AttemptCount      int
	InputJSON         string
	OutputJSON        *string
	ErrorMessage      *string
	CancelRequestedAt *time.Time
	CreatedAt         time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	UpdatedAt         time.Time
}

type Message struct {
	ID           int64
	ProjectID    int64
	AuthorKind   string
	AuthorUserID *int64
	AuthorName   string
	AgentKey     *string
	AgentRunID   *int64
	Body         string
	CreatedAt    time.Time
}

func scanMessage(row scanner) (*Message, error) {
	var message Message
	var authorUserID, agentRunID sql.NullInt64
	var agentKey sql.NullString
	err := row.Scan(
		&message.ID, &message.ProjectID, &message.AuthorKind, &authorUserID, &message.AuthorName,
		&agentKey, &agentRunID, &message.Body, &message.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if authorUserID.Valid {
		id := authorUserID.Int64
		message.AuthorUserID = &id
	}
	if agentRunID.Valid {
		id := agentRunID.Int64
		message.AgentRunID = &id
	}
	if agentKey.Valid {
		key := agentKey.String
		message.AgentKey = &key
	}
	return &message, nil
}

func scanAgentRun(row scanner) (*AgentRun, error) {
	var run AgentRun
	var taskID, triggeredBy, triggerMessageID, briefRevisionID sql.NullInt64
	var outputJSON, errorMessage sql.NullString
	var startedAt, finishedAt, cancelRequestedAt sql.NullTime
	err := row.Scan(
		&run.ID, &run.ProjectID, &taskID, &run.AgentKey, &triggeredBy, &run.TriggeredByName,
		&triggerMessageID, &briefRevisionID, &run.Status, &run.AttemptCount, &run.InputJSON,
		&outputJSON, &errorMessage, &cancelRequestedAt, &run.CreatedAt, &startedAt, &finishedAt, &run.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	run.TriggeredByUserID = int64Pointer(triggeredBy)
	run.TaskID = int64Pointer(taskID)
	run.TriggerMessageID = int64Pointer(triggerMessageID)
	run.BriefRevisionID = int64Pointer(briefRevisionID)
	if outputJSON.Valid {
		output := outputJSON.String
		run.OutputJSON = &output
	}
	if errorMessage.Valid {
		message := errorMessage.String
		run.ErrorMessage = &message
	}
	run.StartedAt = timePointer(startedAt)
	run.FinishedAt = timePointer(finishedAt)
	run.CancelRequestedAt = timePointer(cancelRequestedAt)
	return &run, nil
}

// CreateHumanMessage 在一个事务中：
//   - 校验调用者是项目成员，保存人类消息；
//   - 仅当 mentionsPM 为真且触发条件全部满足时，再插一条 queued 的 Agent 运行。
//
// 触发条件不满足时整个事务回滚（包括消息），调用方用错误码提示用户，不留下无法解释的孤立消息。
func (s *Store) CreateHumanMessage(ctx context.Context, projectID, authorUserID int64, body string, mentionsPM bool, now time.Time) (*Message, *AgentRun, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var authorName string
	err = tx.QueryRowContext(ctx, `
		SELECT u.display_name
		FROM project_members pm
		JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = ? AND pm.user_id = ? AND u.status = 'active'`, projectID, authorUserID).Scan(&authorName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, nil, err
	}

	var triggeredRun *AgentRun
	var inputJSON []byte
	var brief *ProjectBrief
	if mentionsPM {
		var activeRunID int64
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM agent_runs
			WHERE project_id = ? AND status IN ('queued', 'running')
			ORDER BY id DESC LIMIT 1`, projectID).Scan(&activeRunID)
		if err == nil {
			return nil, nil, ErrAgentBusy
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}

		var existingPlanID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM task_plans WHERE project_id = ? LIMIT 1`, projectID).Scan(&existingPlanID)
		if err == nil {
			return nil, nil, ErrPlanExists
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}

		brief, err = getLatestBrief(ctx, tx, projectID)
		if errors.Is(err, ErrNotFound) {
			return nil, nil, ErrBriefRequired
		}
		if err != nil {
			return nil, nil, err
		}
		var projectName string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = ?`, projectID).Scan(&projectName); err != nil {
			return nil, nil, err
		}
		dueDate := ""
		if brief.DueDate != nil {
			dueDate = *brief.DueDate
		}
		inputJSON, err = json.Marshal(map[string]any{
			"projectName": projectName, "briefRevisionId": brief.ID, "briefVersion": brief.Version,
			"goal": brief.Goal, "deliverables": brief.Deliverables, "focusAreas": brief.FocusAreas,
			"constraints": brief.Constraints, "dueDate": dueDate,
		})
		if err != nil {
			return nil, nil, err
		}
	}

	messageResult, err := tx.ExecContext(ctx, `
		INSERT INTO messages (project_id, author_kind, author_user_id, author_name, body, created_at)
		VALUES (?, 'human', ?, ?, ?, ?)`, projectID, authorUserID, authorName, body, now)
	if err != nil {
		return nil, nil, normalizeError(err)
	}
	messageID, err := messageResult.LastInsertId()
	if err != nil {
		return nil, nil, err
	}

	if mentionsPM {
		runResult, err := tx.ExecContext(ctx, `
			INSERT INTO agent_runs
				(project_id, agent_key, triggered_by_user_id, triggered_by_name, trigger_message_id,
				 brief_revision_id, status, attempt_count, input_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'queued', 0, ?, ?, ?)`,
			projectID, ProjectManagerAgentKey, authorUserID, authorName, messageID, brief.ID, string(inputJSON), now, now)
		if err != nil {
			return nil, nil, normalizeError(err)
		}
		runID, err := runResult.LastInsertId()
		if err != nil {
			return nil, nil, err
		}
		triggeredRun = &AgentRun{
			ID: runID, ProjectID: projectID, AgentKey: ProjectManagerAgentKey,
			TriggeredByUserID: &authorUserID, TriggeredByName: authorName, TriggerMessageID: &messageID,
			BriefRevisionID: &brief.ID, Status: "queued", AttemptCount: 0, InputJSON: string(inputJSON),
			CreatedAt: now, UpdatedAt: now,
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	message := &Message{
		ID: messageID, ProjectID: projectID, AuthorKind: "human", AuthorUserID: &authorUserID,
		AuthorName: authorName, Body: body, CreatedAt: now,
	}
	return message, triggeredRun, nil
}

func (s *Store) ListMessages(ctx context.Context, projectID int64) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, project_id, author_kind, author_user_id, author_name, agent_key, agent_run_id, body, created_at
		FROM messages WHERE project_id = ? ORDER BY id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]Message, 0)
	for rows.Next() {
		message, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, *message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return messages, nil
}

func (s *Store) ListAgentRuns(ctx context.Context, projectID int64, limit int) ([]AgentRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, project_id, task_id, agent_key, triggered_by_user_id, triggered_by_name, trigger_message_id,
		       brief_revision_id, status, attempt_count, input_json, output_json, error_message, cancel_requested_at,
		       created_at, started_at, finished_at, updated_at
		FROM agent_runs WHERE project_id = ? ORDER BY id DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := make([]AgentRun, 0)
	for rows.Next() {
		run, err := scanAgentRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, *run)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return runs, nil
}

// ClaimNextAgentRun 用 SKIP LOCKED 认领最早的一条 queued 运行，并置为 running。
// 项目经理与任务 Agent 共用同一队列；worker 按 agent_key 路由到对应处理器。
func (s *Store) ClaimNextAgentRun(ctx context.Context, now time.Time) (*AgentRun, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	run, err := scanAgentRun(tx.QueryRowContext(ctx, `
		SELECT id, project_id, task_id, agent_key, triggered_by_user_id, triggered_by_name, trigger_message_id,
		       brief_revision_id, status, attempt_count, input_json, output_json, error_message, cancel_requested_at,
		       created_at, started_at, finished_at, updated_at
		FROM agent_runs
		WHERE status = 'queued' AND project_id NOT IN (SELECT id FROM projects WHERE agent_paused = TRUE)
		ORDER BY id ASC
		LIMIT 1
		FOR UPDATE SKIP LOCKED`))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE agent_runs
		SET status = 'running', attempt_count = attempt_count + 1, started_at = ?, updated_at = ?
		WHERE id = ? AND status = 'queued'`, now, now, run.ID)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, ErrAgentRunNotRunning
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	run.Status = "running"
	run.AttemptCount++
	run.StartedAt = &now
	run.UpdatedAt = now
	return run, nil
}

// RequeueRunningAgentRuns 在 worker 启动时恢复上次进程中断留下的 running 运行。
// 完成/失败写入与运行状态更新都在同一事务，因此不会出现“已产出方案但运行仍 running”的重复处理。
func (s *Store) RequeueRunningAgentRuns(ctx context.Context, now time.Time) (int64, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_runs
		SET status = 'cancelled', finished_at = COALESCE(finished_at, ?), updated_at = ?
		WHERE status = 'running' AND cancel_requested_at IS NOT NULL`, now, now); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE agent_runs SET status = 'queued', started_at = NULL, updated_at = ? WHERE status = 'running'`, now)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

// CompleteProjectManagerRun 在一个事务中把运行结果落为方案草案、Agent 回复消息并标记 succeeded。
// 若人类在运行期间已经创建/确认了方案，返回 ErrPlanExists，由 worker 转为失败并解释，绝不覆盖。
func (s *Store) CompleteProjectManagerRun(ctx context.Context, run *AgentRun, items []PlanItemInput, replyBody, outputJSON string, now time.Time) error {
	now = now.UTC()
	if run == nil || run.TriggeredByUserID == nil {
		return ErrAgentRunNotRunning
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

	var existingPlanID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM task_plans WHERE project_id = ? LIMIT 1`, run.ProjectID).Scan(&existingPlanID)
	if err == nil {
		return ErrPlanExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	planResult, err := tx.ExecContext(ctx, `
		INSERT INTO task_plans (project_id, status, created_by, created_at, updated_at, source_agent_run_id)
		VALUES (?, 'draft', ?, ?, ?, ?)`,
		run.ProjectID, *run.TriggeredByUserID, now, now, run.ID)
	if err != nil {
		return normalizeError(err)
	}
	planID, err := planResult.LastInsertId()
	if err != nil {
		return err
	}
	if err := insertPlanItems(ctx, tx, planID, items); err != nil {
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
		run.ProjectID, ProjectManagerAgentName, ProjectManagerAgentKey, run.ID, replyBody, now); err != nil {
		return normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, run.ProjectID); err != nil {
		return err
	}
	return tx.Commit()
}

// FailAgentRun 记录一次失败的运行并插入 Agent 的说明消息；replyBody 让人类知道为什么没有产出。
func (s *Store) FailAgentRun(ctx context.Context, runID int64, reason, replyBody string, now time.Time) error {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	var agentKey string
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT project_id, agent_key, status FROM agent_runs WHERE id = ? FOR UPDATE`, runID).Scan(&projectID, &agentKey, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status != "queued" && status != "running" {
		return ErrAgentRunNotRunning
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE agent_runs
		SET status = 'failed', error_message = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status IN ('queued', 'running')`,
		truncateRunes(reason, 500), now, now, runID)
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
		projectID, AgentDisplayName(agentKey), agentKey, runID, truncateRunes(replyBody, 2000), now); err != nil {
		return normalizeError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return err
	}
	return tx.Commit()
}
