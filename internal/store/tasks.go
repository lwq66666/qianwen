package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalidTaskTransition = errors.New("store: invalid task transition")
	ErrTaskBlocked           = errors.New("store: task is blocked by unfinished dependencies")
	ErrNotTaskAssignee       = errors.New("store: actor is not the task assignee")
)

type TaskRef struct {
	ID     int64
	Title  string
	Status string
}

type Task struct {
	ID                   int64
	ProjectID            int64
	PlanID               int64
	SourceItemID         int64
	Title                string
	Description          string
	Status               string
	AssigneeUserID       *int64
	AssigneeAgentKey     *string
	DueDate              *string
	CreatedBy            int64
	LastReviewComment    *string
	ReviewedBy           *int64
	ReviewedAt           *time.Time
	StartedAt            *time.Time
	SubmittedAt          *time.Time
	CompletedAt          *time.Time
	CancelledAt          *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DependsOn            []TaskRef
	DocumentID           *int64
	LatestRevisionID     *int64
	LatestRevisionNo     *int
	LatestRevisionStatus string
}

const taskColumns = `
	t.id, t.project_id, t.plan_id, t.source_item_id, t.title, t.description, t.assignee_user_id, t.assignee_agent_key, t.due_date,
	t.status, t.created_by, t.last_review_comment, t.reviewed_by, t.reviewed_at, t.started_at, t.submitted_at,
	t.completed_at, t.cancelled_at, t.created_at, t.updated_at`

func scanTask(row scanner) (*Task, error) {
	var task Task
	var assignee, reviewedBy sql.NullInt64
	var assigneeAgent sql.NullString
	var lastComment sql.NullString
	var dueDate, reviewedAt, startedAt, submittedAt, completedAt, cancelledAt sql.NullTime
	err := row.Scan(
		&task.ID, &task.ProjectID, &task.PlanID, &task.SourceItemID, &task.Title, &task.Description,
		&assignee, &assigneeAgent, &dueDate, &task.Status, &task.CreatedBy, &lastComment, &reviewedBy, &reviewedAt,
		&startedAt, &submittedAt, &completedAt, &cancelledAt, &task.CreatedAt, &task.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	task.AssigneeUserID = int64Pointer(assignee)
	if assigneeAgent.Valid {
		key := assigneeAgent.String
		task.AssigneeAgentKey = &key
	}
	task.ReviewedBy = int64Pointer(reviewedBy)
	if lastComment.Valid {
		comment := lastComment.String
		task.LastReviewComment = &comment
	}
	task.DueDate = dateStringPointer(dueDate)
	task.ReviewedAt = timePointer(reviewedAt)
	task.StartedAt = timePointer(startedAt)
	task.SubmittedAt = timePointer(submittedAt)
	task.CompletedAt = timePointer(completedAt)
	task.CancelledAt = timePointer(cancelledAt)
	task.DependsOn = make([]TaskRef, 0)
	return &task, nil
}

func int64Pointer(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	v := value.Int64
	return &v
}

func timePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	v := value.Time
	return &v
}

func dateStringPointer(value sql.NullTime) *string {
	if !value.Valid {
		return nil
	}
	date := value.Time.UTC().Format("2006-01-02")
	return &date
}

func (s *Store) ListTasks(ctx context.Context, projectID int64) ([]Task, error) {
	return listTasks(ctx, s.db, projectID)
}

func listTasks(ctx context.Context, q queryer, projectID int64) ([]Task, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.project_id = ? ORDER BY t.id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	tasks := make([]Task, 0)
	indexByID := make(map[int64]int)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		indexByID[task.ID] = len(tasks)
		tasks = append(tasks, *task)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	depRows, err := q.QueryContext(ctx, `
		SELECT d.task_id, dep.id, dep.title, dep.status
		FROM task_dependencies d
		JOIN tasks dep ON dep.id = d.depends_on_task_id
		JOIN tasks owner ON owner.id = d.task_id
		WHERE owner.project_id = ?
		ORDER BY d.task_id ASC, dep.id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	for depRows.Next() {
		var taskID int64
		var ref TaskRef
		if err := depRows.Scan(&taskID, &ref.ID, &ref.Title, &ref.Status); err != nil {
			depRows.Close()
			return nil, err
		}
		if index, ok := indexByID[taskID]; ok {
			tasks[index].DependsOn = append(tasks[index].DependsOn, ref)
		}
	}
	if err := depRows.Err(); err != nil {
		depRows.Close()
		return nil, err
	}
	depRows.Close()

	docRows, err := q.QueryContext(ctx, `
		SELECT d.task_id, d.id, r.id, r.revision_no, r.status
		FROM documents d
		LEFT JOIN document_revisions r ON r.id = (
			SELECT r2.id FROM document_revisions r2
			WHERE r2.document_id = d.id
			ORDER BY r2.revision_no DESC, r2.id DESC
			LIMIT 1
		)
		WHERE d.project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer docRows.Close()
	for docRows.Next() {
		var taskID, documentID int64
		var revisionID sql.NullInt64
		var revisionNo sql.NullInt64
		var revisionStatus sql.NullString
		if err := docRows.Scan(&taskID, &documentID, &revisionID, &revisionNo, &revisionStatus); err != nil {
			return nil, err
		}
		if index, ok := indexByID[taskID]; ok {
			tasks[index].DocumentID = &documentID
			tasks[index].LatestRevisionID = int64Pointer(revisionID)
			if revisionNo.Valid {
				no := int(revisionNo.Int64)
				tasks[index].LatestRevisionNo = &no
			}
			if revisionStatus.Valid {
				tasks[index].LatestRevisionStatus = revisionStatus.String
			}
		}
	}
	if err := docRows.Err(); err != nil {
		return nil, err
	}
	return tasks, nil
}

// TransitionTask 锁住任务行并校验成员关系、状态、依赖与负责人。
// 权限错误与状态错误使用哨兵错误返回，HTTP 层负责映射为稳定错误码。
func (s *Store) TransitionTask(ctx context.Context, taskID, actorUserID int64, action, comment string, now time.Time) (*Task, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		return nil, err
	}
	var memberCheck int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM project_members WHERE project_id = ? AND user_id = ?`, task.ProjectID, actorUserID).Scan(&memberCheck); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var documentID int64
	docErr := tx.QueryRowContext(ctx, `SELECT id FROM documents WHERE task_id = ? LIMIT 1`, taskID).Scan(&documentID)
	hasDocument := docErr == nil
	if docErr != nil && !errors.Is(docErr, sql.ErrNoRows) {
		return nil, docErr
	}
	if hasDocument && (action == "submit" || action == "approve" || action == "reject") {
		return nil, ErrTaskHasDocument
	}

	var auditAction, summary string
	var details any
	switch action {
	case "start":
		if task.Status != "todo" {
			return nil, ErrInvalidTaskTransition
		}
		if task.AssigneeAgentKey != nil {
			return nil, ErrNotTaskAssignee
		}
		if err := ensureTaskDependenciesDone(ctx, tx, task.ID); err != nil {
			return nil, err
		}
		if task.AssigneeUserID != nil && *task.AssigneeUserID != actorUserID {
			return nil, ErrNotTaskAssignee
		}
		// 未分配的任务在开始时由当前成员认领；已分配的任务只允许负责人开始。
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = 'in_progress', assignee_user_id = COALESCE(assignee_user_id, ?), started_at = ?, updated_at = ?
			WHERE id = ?`, actorUserID, now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "task.started"
		if task.AssigneeUserID == nil {
			summary = fmt.Sprintf("认领并开始了任务「%s」", task.Title)
		} else {
			summary = fmt.Sprintf("开始了任务「%s」", task.Title)
		}
	case "submit":
		if task.Status != "in_progress" {
			return nil, ErrInvalidTaskTransition
		}
		if task.AssigneeAgentKey != nil {
			return nil, ErrNotTaskAssignee
		}
		// 已分配任务只有负责人能提交；负责人被移出项目后任务可能处于“已开始但未分配”状态，
		// 此时任何项目成员都可以接手提交，避免出现永远无法推进的任务。
		if task.AssigneeUserID != nil && *task.AssigneeUserID != actorUserID {
			return nil, ErrNotTaskAssignee
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET status = 'in_review', submitted_at = ?, updated_at = ? WHERE id = ?`,
			now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "task.submitted"
		summary = fmt.Sprintf("提交了任务「%s」，等待验收", task.Title)
	case "approve":
		if task.Status != "in_review" {
			return nil, ErrInvalidTaskTransition
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = 'done', completed_at = ?, reviewed_by = ?, reviewed_at = ?, last_review_comment = NULL, updated_at = ?
			WHERE id = ?`, now, actorUserID, now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "task.approved"
		summary = fmt.Sprintf("验收通过了任务「%s」", task.Title)
	case "reject":
		if task.Status != "in_review" {
			return nil, ErrInvalidTaskTransition
		}
		comment = trimTaskComment(comment)
		if comment == "" {
			return nil, ErrInvalidTaskTransition
		}
		detailsBytes, _ := json.Marshal(map[string]string{"comment": comment})
		details = string(detailsBytes)
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = 'in_progress', submitted_at = NULL, last_review_comment = ?, reviewed_by = ?, reviewed_at = ?, updated_at = ?
			WHERE id = ?`, comment, actorUserID, now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "task.rejected"
		summary = fmt.Sprintf("退回了任务「%s」，等待修改", task.Title)
	case "cancel":
		if task.Status == "done" || task.Status == "cancelled" {
			return nil, ErrInvalidTaskTransition
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks SET status = 'cancelled', cancelled_at = ?, updated_at = ? WHERE id = ?`,
			now, now, taskID); err != nil {
			return nil, err
		}
		if hasDocument {
			if _, err := tx.ExecContext(ctx, `
				UPDATE document_revisions
				SET status = 'changes_requested', reviewed_at = ?, review_comment = '任务已取消，修订不再继续审核。'
				WHERE document_id = ? AND status = 'pending'`, now, documentID); err != nil {
				return nil, err
			}
		}
		auditAction = "task.cancelled"
		summary = fmt.Sprintf("取消了任务「%s」", task.Title)
	default:
		return nil, ErrInvalidTaskTransition
	}

	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, task.ProjectID); err != nil {
		return nil, err
	}
	if err := insertAudit(ctx, tx, task.ProjectID, actorUserID, auditAction, "task", task.ID, summary, details, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	task.Status = updatedStatus(action)
	task.UpdatedAt = now
	return task, nil
}

func ensureTaskDependenciesDone(ctx context.Context, q queryer, taskID int64) error {
	var count int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM task_dependencies d
		JOIN tasks dep ON dep.id = d.depends_on_task_id
		WHERE d.task_id = ? AND dep.status <> 'done'`, taskID).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrTaskBlocked
	}
	return nil
}

func updatedStatus(action string) string {
	switch action {
	case "start", "reject":
		return "in_progress"
	case "submit":
		return "in_review"
	case "approve":
		return "done"
	case "cancel":
		return "cancelled"
	default:
		return ""
	}
}

func trimTaskComment(value string) string {
	runes := []rune(value)
	start, end := 0, len(runes)
	for start < end && (runes[start] == ' ' || runes[start] == '\t' || runes[start] == '\n' || runes[start] == '\r') {
		start++
	}
	for end > start && (runes[end-1] == ' ' || runes[end-1] == '\t' || runes[end-1] == '\n' || runes[end-1] == '\r') {
		end--
	}
	return string(runes[start:end])
}
