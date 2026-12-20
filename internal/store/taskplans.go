package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrPlanConfirmed 表示方案已经确认，不能再被草案覆盖或重新生成任务。
	ErrPlanConfirmed = errors.New("store: task plan already confirmed")
	// ErrPlanEmpty 表示确认时方案里没有任何任务项。
	ErrPlanEmpty = errors.New("store: task plan is empty")
)

type TaskPlan struct {
	ID               int64
	ProjectID        int64
	Status           string
	CreatedBy        int64
	CreatedByName    string
	ConfirmedBy      *int64
	ConfirmedByName  string
	ConfirmedAt      *time.Time
	SourceAgentRunID *int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Items            []TaskPlanItem
}

type TaskPlanItem struct {
	ID               int64
	ClientKey        string
	Title            string
	Description      string
	AssigneeUserID   *int64
	AssigneeAgentKey *string
	DueDate          *string
	DependsOn        []string
}

// PlanItemInput 是已经由 HTTP 层完成格式/成员校验的方案项。
// 依赖用 clientKey 表示，确认时再由 store 映射到正式任务 ID。
type PlanItemInput struct {
	ClientKey        string
	Title            string
	Description      string
	AssigneeUserID   *int64
	AssigneeAgentKey *string
	DueDate          *string
	DependsOn        []string
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) GetTaskPlan(ctx context.Context, projectID int64) (*TaskPlan, error) {
	return getTaskPlan(ctx, s.db, projectID)
}

func getTaskPlan(ctx context.Context, q queryer, projectID int64) (*TaskPlan, error) {
	row := q.QueryRowContext(ctx, `
		SELECT p.id, p.project_id, p.status, p.created_by, creator.display_name,
		       p.confirmed_by, COALESCE(confirmer.display_name, ''), p.confirmed_at, p.source_agent_run_id,
		       p.created_at, p.updated_at
		FROM task_plans p
		JOIN users creator ON creator.id = p.created_by
		LEFT JOIN users confirmer ON confirmer.id = p.confirmed_by
		WHERE p.project_id = ?
		LIMIT 1`, projectID)

	var plan TaskPlan
	var confirmedBy sql.NullInt64
	var confirmedAt sql.NullTime
	var sourceAgentRunID sql.NullInt64
	err := row.Scan(
		&plan.ID, &plan.ProjectID, &plan.Status, &plan.CreatedBy, &plan.CreatedByName,
		&confirmedBy, &plan.ConfirmedByName, &confirmedAt, &sourceAgentRunID, &plan.CreatedAt, &plan.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if confirmedBy.Valid {
		plan.ConfirmedBy = &confirmedBy.Int64
	}
	if confirmedAt.Valid {
		t := confirmedAt.Time
		plan.ConfirmedAt = &t
	}
	if sourceAgentRunID.Valid {
		id := sourceAgentRunID.Int64
		plan.SourceAgentRunID = &id
	}

	rows, err := q.QueryContext(ctx, `
		SELECT id, client_key, title, description, assignee_user_id, assignee_agent_key, due_date
		FROM task_plan_items
		WHERE plan_id = ?
		ORDER BY position ASC, id ASC`, plan.ID)
	if err != nil {
		return nil, err
	}
	items := make([]TaskPlanItem, 0)
	byID := make(map[int64]int, 0)
	for rows.Next() {
		var item TaskPlanItem
		var assignee sql.NullInt64
		var assigneeAgent sql.NullString
		var dueDate sql.NullTime
		if err := rows.Scan(&item.ID, &item.ClientKey, &item.Title, &item.Description, &assignee, &assigneeAgent, &dueDate); err != nil {
			rows.Close()
			return nil, err
		}
		if assignee.Valid {
			id := assignee.Int64
			item.AssigneeUserID = &id
		}
		if assigneeAgent.Valid {
			key := assigneeAgent.String
			item.AssigneeAgentKey = &key
		}
		if dueDate.Valid {
			date := dueDate.Time.UTC().Format("2006-01-02")
			item.DueDate = &date
		}
		item.DependsOn = make([]string, 0)
		byID[item.ID] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	depRows, err := q.QueryContext(ctx, `
		SELECT d.item_id, i.client_key
		FROM task_plan_dependencies d
		JOIN task_plan_items i ON i.id = d.depends_on_item_id
		WHERE d.plan_id = ?
		ORDER BY d.item_id ASC, i.position ASC, i.id ASC`, plan.ID)
	if err != nil {
		return nil, err
	}
	defer depRows.Close()
	for depRows.Next() {
		var itemID int64
		var key string
		if err := depRows.Scan(&itemID, &key); err != nil {
			return nil, err
		}
		if index, ok := byID[itemID]; ok {
			items[index].DependsOn = append(items[index].DependsOn, key)
		}
	}
	if err := depRows.Err(); err != nil {
		return nil, err
	}
	plan.Items = items
	return &plan, nil
}

// SaveTaskPlanDraft 以整体替换的方式保存草案。项目行锁让“保存/确认”在同一项目上串行，
// 避免确认和编辑并发时把已确认方案改回草案。确认后的方案永远不再被本方法修改。
func (s *Store) SaveTaskPlanDraft(ctx context.Context, projectID, actorUserID int64, items []PlanItemInput, now time.Time) (*TaskPlan, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}

	var planID int64
	var status string
	err = tx.QueryRowContext(ctx, `SELECT id, status FROM task_plans WHERE project_id = ? FOR UPDATE`, projectID).Scan(&planID, &status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		res, insertErr := tx.ExecContext(ctx,
			`INSERT INTO task_plans (project_id, status, created_by, created_at, updated_at)
			 VALUES (?, 'draft', ?, ?, ?)`, projectID, actorUserID, now, now)
		if insertErr != nil {
			return nil, normalizeError(insertErr)
		}
		planID, err = res.LastInsertId()
		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case status == "confirmed":
		return nil, ErrPlanConfirmed
	default:
		// 历史上若存在其他非确认状态（例如 withdrawn），本轮编辑会把它重新作为草案使用。
		if _, err := tx.ExecContext(ctx, `UPDATE task_plans SET status = 'draft', confirmed_by = NULL, confirmed_at = NULL, updated_at = ? WHERE id = ?`, now, planID); err != nil {
			return nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM task_plan_dependencies WHERE plan_id = ?`, planID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_plan_items WHERE plan_id = ?`, planID); err != nil {
		return nil, err
	}

	if err := insertPlanItems(ctx, tx, planID, items); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE task_plans SET updated_at = ? WHERE id = ?`, now, planID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetTaskPlan(ctx, projectID)
}

// insertPlanItems 插入方案项及它们之间的 clientKey 依赖。
// 调用方必须已在事务中完成方案行/项目行锁与输入合法性校验。
func insertPlanItems(ctx context.Context, tx *sql.Tx, planID int64, items []PlanItemInput) error {
	itemIDs := make(map[string]int64, len(items))
	for index, item := range items {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO task_plan_items
				(plan_id, client_key, position, title, description, assignee_user_id, assignee_agent_key, due_date)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			planID, item.ClientKey, index, item.Title, item.Description, item.AssigneeUserID, item.AssigneeAgentKey, item.DueDate)
		if err != nil {
			return normalizeError(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		itemIDs[item.ClientKey] = id
	}
	for _, item := range items {
		itemID := itemIDs[item.ClientKey]
		for _, dependencyKey := range item.DependsOn {
			dependencyID, ok := itemIDs[dependencyKey]
			if !ok {
				return fmt.Errorf("store: dependency %q of %q not found", dependencyKey, item.ClientKey)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO task_plan_dependencies (plan_id, item_id, depends_on_item_id)
				VALUES (?, ?, ?)`, planID, itemID, dependencyID); err != nil {
				return normalizeError(err)
			}
		}
	}
	return nil
}

// ConfirmTaskPlan 在一个事务里把草案固化为正式任务和任务依赖。
// 如果方案已经是 confirmed，则原样返回当前方案和任务（幂等，不重置任何进度）。
func (s *Store) ConfirmTaskPlan(ctx context.Context, projectID, actorUserID int64, now time.Time) (*TaskPlan, []Task, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, nil, err
	}
	plan, err := getTaskPlan(ctx, tx, projectID)
	if err != nil {
		return nil, nil, err
	}
	if plan.Status == "confirmed" {
		tasks, err := listTasks(ctx, tx, projectID)
		if err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, nil, err
		}
		return plan, tasks, nil
	}
	if plan.Status != "draft" {
		return nil, nil, ErrPlanConfirmed
	}
	if len(plan.Items) == 0 {
		return nil, nil, ErrPlanEmpty
	}

	itemIDByKey := make(map[string]int64, len(plan.Items))
	for _, item := range plan.Items {
		itemIDByKey[item.ClientKey] = item.ID
	}
	taskIDByItem := make(map[int64]int64, len(plan.Items))
	for _, item := range plan.Items {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO tasks
				(project_id, plan_id, source_item_id, title, description, assignee_user_id, assignee_agent_key, due_date,
				 status, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'todo', ?, ?, ?)`,
			projectID, plan.ID, item.ID, item.Title, item.Description, item.AssigneeUserID, item.AssigneeAgentKey, item.DueDate,
			actorUserID, now, now)
		if err != nil {
			return nil, nil, normalizeError(err)
		}
		taskID, err := res.LastInsertId()
		if err != nil {
			return nil, nil, err
		}
		taskIDByItem[item.ID] = taskID
	}
	for _, item := range plan.Items {
		taskID := taskIDByItem[item.ID]
		for _, dependencyKey := range item.DependsOn {
			dependencyItemID, ok := itemIDByKey[dependencyKey]
			if !ok {
				return nil, nil, fmt.Errorf("store: dependency %q of item %d not found", dependencyKey, item.ID)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO task_dependencies (task_id, depends_on_task_id)
				VALUES (?, ?)`, taskID, taskIDByItem[dependencyItemID]); err != nil {
				return nil, nil, normalizeError(err)
			}
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE task_plans
		SET status = 'confirmed', confirmed_by = ?, confirmed_at = ?, updated_at = ?
		WHERE id = ?`, actorUserID, now, now, plan.ID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, nil, err
	}
	if err := insertAudit(ctx, tx, projectID, actorUserID, "task_plan.confirmed", "task_plan", plan.ID,
		fmt.Sprintf("确认了任务方案，生成 %d 个正式任务", len(plan.Items)), nil, now); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	confirmedPlan, err := s.GetTaskPlan(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	tasks, err := s.ListTasks(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	return confirmedPlan, tasks, nil
}

func lockProjectForPlan(ctx context.Context, tx *sql.Tx, projectID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id = ? FOR UPDATE`, projectID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
