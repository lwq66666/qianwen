package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tongzhou.local/app/internal/store"
)

const (
	maxTaskPlanItems    = 30
	maxTaskTitleRunes   = 80
	maxTaskDescRunes    = 500
	maxReviewComment    = 500
	defaultAuditLimit   = 20
	maxAuditLimit       = 50
	maxPlanClientKeyLen = 40
)

var taskClientKeyRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)

type taskPlanDTO struct {
	ID               int64             `json:"id"`
	ProjectID        int64             `json:"projectId"`
	Status           string            `json:"status"`
	CreatedBy        int64             `json:"createdBy"`
	CreatedByName    string            `json:"createdByName"`
	ConfirmedBy      *int64            `json:"confirmedBy"`
	ConfirmedByName  string            `json:"confirmedByName"`
	ConfirmedAt      *time.Time        `json:"confirmedAt"`
	SourceAgentRunID *int64            `json:"sourceAgentRunId"`
	CreatedAt        time.Time         `json:"createdAt"`
	UpdatedAt        time.Time         `json:"updatedAt"`
	Items            []taskPlanItemDTO `json:"items"`
}

type taskPlanItemDTO struct {
	ClientKey        string   `json:"clientKey"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	AssigneeUserID   *int64   `json:"assigneeUserId"`
	AssigneeAgentKey *string  `json:"assigneeAgentKey"`
	DueDate          *string  `json:"dueDate"`
	DependsOn        []string `json:"dependsOn"`
}

type blockedTaskDTO struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

type taskDTO struct {
	ID                   int64            `json:"id"`
	ProjectID            int64            `json:"projectId"`
	Number               int              `json:"number"`
	Title                string           `json:"title"`
	Description          string           `json:"description"`
	Status               string           `json:"status"`
	AssigneeUserID       *int64           `json:"assigneeUserId"`
	AssigneeAgentKey     *string          `json:"assigneeAgentKey"`
	DueDate              *string          `json:"dueDate"`
	LastReviewComment    string           `json:"lastReviewComment,omitempty"`
	IsBlocked            bool             `json:"isBlocked"`
	DependsOn            []blockedTaskDTO `json:"dependsOn"`
	BlockedBy            []blockedTaskDTO `json:"blockedBy"`
	Actions              []string         `json:"actions"`
	DocumentID           *int64           `json:"documentId"`
	LatestRevisionID     *int64           `json:"latestRevisionId"`
	LatestRevisionNo     *int             `json:"latestRevisionNo"`
	LatestRevisionStatus string           `json:"latestRevisionStatus"`
	CreatedAt            time.Time        `json:"createdAt"`
	UpdatedAt            time.Time        `json:"updatedAt"`
	StartedAt            *time.Time       `json:"startedAt"`
	SubmittedAt          *time.Time       `json:"submittedAt"`
	CompletedAt          *time.Time       `json:"completedAt"`
	CancelledAt          *time.Time       `json:"cancelledAt"`
}

type auditLogDTO struct {
	ID         int64     `json:"id"`
	Action     string    `json:"action"`
	EntityType string    `json:"entityType"`
	EntityID   *int64    `json:"entityId"`
	Summary    string    `json:"summary"`
	ActorName  string    `json:"actorName"`
	CreatedAt  time.Time `json:"createdAt"`
}

type taskPlanSaveInput struct {
	Items []taskPlanItemInput `json:"items"`
}

type taskPlanItemInput struct {
	ClientKey        string   `json:"clientKey"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	AssigneeUserID   *int64   `json:"assigneeUserId"`
	AssigneeAgentKey *string  `json:"assigneeAgentKey"`
	DueDate          *string  `json:"dueDate"`
	DependsOn        []string `json:"dependsOn"`
}

func makeTaskPlanDTO(plan store.TaskPlan) taskPlanDTO {
	items := make([]taskPlanItemDTO, 0, len(plan.Items))
	for _, item := range plan.Items {
		deps := append([]string(nil), item.DependsOn...)
		if deps == nil {
			deps = []string{}
		}
		items = append(items, taskPlanItemDTO{
			ClientKey: item.ClientKey, Title: item.Title, Description: item.Description,
			AssigneeUserID: item.AssigneeUserID, AssigneeAgentKey: item.AssigneeAgentKey,
			DueDate: item.DueDate, DependsOn: deps,
		})
	}
	return taskPlanDTO{
		ID: plan.ID, ProjectID: plan.ProjectID, Status: plan.Status,
		CreatedBy: plan.CreatedBy, CreatedByName: plan.CreatedByName,
		ConfirmedBy: plan.ConfirmedBy, ConfirmedByName: plan.ConfirmedByName,
		ConfirmedAt: plan.ConfirmedAt, SourceAgentRunID: plan.SourceAgentRunID,
		CreatedAt: plan.CreatedAt, UpdatedAt: plan.UpdatedAt,
		Items: items,
	}
}

func makeTaskDTOs(tasks []store.Task, actorUserID int64) []taskDTO {
	result := make([]taskDTO, 0, len(tasks))
	for index, task := range tasks {
		result = append(result, makeTaskDTO(task, index+1, actorUserID))
	}
	return result
}

func makeTaskDTO(task store.Task, number int, actorUserID int64) taskDTO {
	dependsOn := make([]blockedTaskDTO, 0, len(task.DependsOn))
	blockedBy := make([]blockedTaskDTO, 0)
	for _, dep := range task.DependsOn {
		dependsOn = append(dependsOn, blockedTaskDTO{ID: dep.ID, Title: dep.Title, Status: dep.Status})
		if dep.Status != "done" {
			blockedBy = append(blockedBy, blockedTaskDTO{ID: dep.ID, Title: dep.Title, Status: dep.Status})
		}
	}
	actions := make([]string, 0, 3)
	hasDocument := task.DocumentID != nil
	switch task.Status {
	case "todo":
		canActOnAssignment := task.AssigneeUserID == nil || *task.AssigneeUserID == actorUserID
		if task.AssigneeAgentKey == nil && len(blockedBy) == 0 && canActOnAssignment {
			actions = append(actions, "start")
		}
		actions = append(actions, "reassign", "cancel")
	case "in_progress":
		canHumanSubmit := task.AssigneeAgentKey == nil && (task.AssigneeUserID == nil || *task.AssigneeUserID == actorUserID)
		if hasDocument {
			if canHumanSubmit {
				actions = append(actions, "revise")
			}
		} else if canHumanSubmit {
			actions = append(actions, "submit")
		}
		if task.AssigneeAgentKey != nil {
			actions = append(actions, "retry")
		}
		actions = append(actions, "cancel")
	case "in_review":
		// v0.2 的规则：任何项目成员都可以验收或退回；没有强制“双人复核”。
		// 有文档的修订任务由审核接口处理，旧的直接 approve/reject 被禁止，避免绕过审核闸门。
		if hasDocument {
			actions = append(actions, "review", "cancel")
		} else {
			actions = append(actions, "approve", "reject", "cancel")
		}
	}
	dto := taskDTO{
		ID: task.ID, ProjectID: task.ProjectID, Number: number, Title: task.Title,
		Description: task.Description, Status: task.Status, AssigneeUserID: task.AssigneeUserID,
		AssigneeAgentKey: task.AssigneeAgentKey,
		DueDate:          task.DueDate, IsBlocked: len(blockedBy) > 0, DependsOn: dependsOn, BlockedBy: blockedBy, Actions: actions,
		DocumentID: task.DocumentID, LatestRevisionID: task.LatestRevisionID,
		LatestRevisionNo: task.LatestRevisionNo, LatestRevisionStatus: task.LatestRevisionStatus,
		CreatedAt: task.CreatedAt, UpdatedAt: task.UpdatedAt, StartedAt: task.StartedAt,
		SubmittedAt: task.SubmittedAt, CompletedAt: task.CompletedAt, CancelledAt: task.CancelledAt,
	}
	if task.LastReviewComment != nil {
		dto.LastReviewComment = *task.LastReviewComment
	}
	return dto
}

func makeAuditLogDTOs(logs []store.AuditLog) []auditLogDTO {
	result := make([]auditLogDTO, 0, len(logs))
	for _, log := range logs {
		result = append(result, auditLogDTO{
			ID: log.ID, Action: log.Action, EntityType: log.EntityType, EntityID: log.EntityID,
			Summary: log.Summary, ActorName: log.ActorName, CreatedAt: log.CreatedAt,
		})
	}
	return result
}

// loadProjectForMember 是所有“按项目 ID 读取/写入任务域资源”的统一成员校验入口。
// 非成员和不存在都返回同一个 404，避免泄露项目是否存在。
func (s *Server) loadProjectForMember(w http.ResponseWriter, r *http.Request, projectID int64) (*store.Project, bool) {
	session := sessionFromContext(r.Context())
	project, err := s.store.ProjectByIDForUser(r.Context(), projectID, session.User.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return nil, false
		}
		fail(w, "load project for tasks", err)
		return nil, false
	}
	return project, true
}

func parseProjectIDForTask(w http.ResponseWriter, r *http.Request) (int64, bool) {
	projectID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeProjectNotFound(w)
		return 0, false
	}
	return projectID, true
}

func writePlanNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "PLAN_NOT_FOUND", "这个项目还没有任务方案。", nil)
}

func writeTaskNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "TASK_NOT_FOUND", "任务不存在，或者你还不是这个项目的成员。", nil)
}

func (s *Server) handleGetTaskPlan(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	plan, err := s.store.GetTaskPlan(r.Context(), projectID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writePlanNotFound(w)
			return
		}
		fail(w, "get task plan", err)
		return
	}
	writeData(w, http.StatusOK, makeTaskPlanDTO(*plan))
}

func (s *Server) handleSaveTaskPlan(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	var input taskPlanSaveInput
	if !decodeJSON(w, r, &input) {
		return
	}
	members, err := s.store.ListMembers(r.Context(), projectID)
	if err != nil {
		fail(w, "list members for task plan", err)
		return
	}
	items, fields := normalizeTaskPlanInput(input, members)
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查任务方案。", fields)
		return
	}

	session := sessionFromContext(r.Context())
	plan, err := s.store.SaveTaskPlanDraft(r.Context(), projectID, session.User.ID, items, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrPlanConfirmed):
			writeError(w, http.StatusConflict, "PLAN_ALREADY_CONFIRMED", "这个任务方案已经确认，不能再修改。", nil)
		case errors.Is(err, store.ErrNotFound):
			writeProjectNotFound(w)
		default:
			fail(w, "save task plan", err)
		}
		return
	}
	writeData(w, http.StatusOK, makeTaskPlanDTO(*plan))
}

func (s *Server) handleConfirmTaskPlan(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	session := sessionFromContext(r.Context())
	plan, tasks, err := s.store.ConfirmTaskPlan(r.Context(), projectID, session.User.ID, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writePlanNotFound(w)
		case errors.Is(err, store.ErrPlanEmpty):
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请先给任务方案添加至少一个任务。",
				map[string]string{"items": "任务方案至少需要 1 个任务。"})
		case errors.Is(err, store.ErrPlanConfirmed):
			writeError(w, http.StatusConflict, "PLAN_ALREADY_CONFIRMED", "这个任务方案当前不能确认，请刷新页面。", nil)
		default:
			fail(w, "confirm task plan", err)
		}
		return
	}
	writeData(w, http.StatusOK, map[string]any{
		"plan":  makeTaskPlanDTO(*plan),
		"tasks": makeTaskDTOs(tasks, session.User.ID),
	})
}

// normalizeTaskPlanInput 完成 trim、长度/成员/依赖合法性/环检测。
// 错误统一放在 fields["items"]，前端以表单顶部提示；更具体的规则由 message 表达。
func normalizeTaskPlanInput(input taskPlanSaveInput, members []store.Member) ([]store.PlanItemInput, map[string]string) {
	fields := make(map[string]string)
	setError := func(message string) {
		if fields["items"] == "" {
			fields["items"] = message
		}
	}
	if len(input.Items) == 0 {
		setError("任务方案至少需要 1 个任务。")
		return nil, fields
	}
	if len(input.Items) > maxTaskPlanItems {
		setError("任务方案最多 30 个任务，请先拆成更小的方案。")
		return nil, fields
	}

	memberIDs := make(map[int64]struct{}, len(members))
	for _, member := range members {
		memberIDs[member.UserID] = struct{}{}
	}

	normalized := make([]store.PlanItemInput, 0, len(input.Items))
	keySet := make(map[string]struct{}, len(input.Items))
	for index, raw := range input.Items {
		clientKey := strings.TrimSpace(raw.ClientKey)
		title := strings.Join(strings.Fields(raw.Title), " ")
		description := strings.TrimSpace(raw.Description)
		prefix := "第 " + strconv.Itoa(index+1) + " 个任务"
		if !taskClientKeyRE.MatchString(clientKey) || len(clientKey) > maxPlanClientKeyLen {
			setError(prefix + "缺少合法的 clientKey（1–40 位字母、数字、下划线或连字符）。")
		}
		if _, exists := keySet[clientKey]; exists {
			setError("任务编号重复，请刷新页面后重试。")
		}
		keySet[clientKey] = struct{}{}
		titleLen := utf8.RuneCountInString(title)
		if titleLen < 1 || titleLen > maxTaskTitleRunes {
			setError(prefix + "需要填写 1–80 个字符的任务名称。")
		}
		if utf8.RuneCountInString(description) > maxTaskDescRunes {
			setError(prefix + "的说明最多 500 个字符。")
		}
		if raw.AssigneeUserID != nil {
			if _, ok := memberIDs[*raw.AssigneeUserID]; !ok {
				setError(prefix + "的负责人必须是当前项目成员，请重新选择。")
			}
		}
		var assigneeAgentKey *string
		if raw.AssigneeAgentKey != nil {
			key := strings.TrimSpace(*raw.AssigneeAgentKey)
			switch {
			case key == "":
				// 前端“未分配”不提交或提交 null；空字符串也按未分配处理。
			case !store.IsTaskAgentKey(key):
				setError(prefix + "的 AI 负责人不是内置 Agent，请重新选择。")
			case raw.AssigneeUserID != nil:
				setError(prefix + "只能分配给一位人类成员或一个内置 Agent。")
			default:
				value := key
				assigneeAgentKey = &value
			}
		}
		var dueDate *string
		if raw.DueDate != nil {
			trimmed := strings.TrimSpace(*raw.DueDate)
			if trimmed != "" {
				if _, err := time.Parse("2006-01-02", trimmed); err != nil {
					setError(prefix + "的截止日期格式应为 YYYY-MM-DD。")
				} else {
					dueDate = &trimmed
				}
			}
		}
		normalized = append(normalized, store.PlanItemInput{
			ClientKey: clientKey, Title: title, Description: description,
			AssigneeUserID: raw.AssigneeUserID, AssigneeAgentKey: assigneeAgentKey,
			DueDate: dueDate, DependsOn: make([]string, 0),
		})
	}

	resultByKey := make(map[string]*store.PlanItemInput, len(normalized))
	for i := range normalized {
		resultByKey[normalized[i].ClientKey] = &normalized[i]
	}
	for index, raw := range input.Items {
		item := resultByKey[strings.TrimSpace(raw.ClientKey)]
		if item == nil {
			continue
		}
		seenDeps := make(map[string]struct{}, len(raw.DependsOn))
		for _, rawDep := range raw.DependsOn {
			dep := strings.TrimSpace(rawDep)
			if dep == "" {
				setError("第 " + strconv.Itoa(index+1) + " 个任务包含空的前置任务。")
				continue
			}
			if dep == item.ClientKey {
				setError("任务不能依赖自己，请检查前置任务。")
				continue
			}
			if _, exists := keySet[dep]; !exists {
				setError("第 " + strconv.Itoa(index+1) + " 个任务引用了不存在的前置任务。")
				continue
			}
			if _, duplicate := seenDeps[dep]; duplicate {
				setError("同一个前置任务不能重复添加。")
				continue
			}
			seenDeps[dep] = struct{}{}
			item.DependsOn = append(item.DependsOn, dep)
		}
	}

	if len(fields) == 0 && hasTaskPlanCycle(normalized) {
		setError("任务依赖不能形成循环，请检查前置任务。")
	}
	if len(fields) > 0 {
		return nil, fields
	}
	return normalized, fields
}

func hasTaskPlanCycle(items []store.PlanItemInput) bool {
	// 每个任务对“前置任务”有依赖；能够被拓扑排序完就不存在环。
	dependencies := make(map[string]int, len(items))
	dependents := make(map[string][]string, len(items))
	for _, item := range items {
		dependencies[item.ClientKey] = len(item.DependsOn)
		for _, dep := range item.DependsOn {
			dependents[dep] = append(dependents[dep], item.ClientKey)
		}
	}
	queue := make([]string, 0, len(items))
	for _, item := range items {
		if dependencies[item.ClientKey] == 0 {
			queue = append(queue, item.ClientKey)
		}
	}
	visited := 0
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		visited++
		for _, dependent := range dependents[key] {
			dependencies[dependent]--
			if dependencies[dependent] == 0 {
				queue = append(queue, dependent)
			}
		}
	}
	return visited != len(items)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	session := sessionFromContext(r.Context())
	tasks, err := s.store.ListTasks(r.Context(), projectID)
	if err != nil {
		fail(w, "list tasks", err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"tasks": makeTaskDTOs(tasks, session.User.ID)})
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	limit := defaultAuditLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxAuditLimit {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "limit 需为 1–50 的整数。",
				map[string]string{"limit": "limit 需为 1–50 的整数"})
			return
		}
		limit = parsed
	}
	logs, err := s.store.ListAuditLogs(r.Context(), projectID, limit)
	if err != nil {
		fail(w, "list audit logs", err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"logs": makeAuditLogDTOs(logs)})
}

func (s *Server) handleTaskStart(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, "start", "")
}

func (s *Server) handleTaskSubmit(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, "submit", "")
}

func (s *Server) handleTaskApprove(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, "approve", "")
}

func (s *Server) handleTaskCancel(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, "cancel", "")
}

func (s *Server) handleTaskReject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	comment := strings.TrimSpace(input.Comment)
	if comment == "" || utf8.RuneCountInString(comment) > maxReviewComment {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请填写 1–500 个字符的退回意见。",
			map[string]string{"comment": "请填写 1–500 个字符的退回意见"})
		return
	}
	s.handleTaskAction(w, r, "reject", comment)
}

func (s *Server) handleTaskAction(w http.ResponseWriter, r *http.Request, action, comment string) {
	taskID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeTaskNotFound(w)
		return
	}
	session := sessionFromContext(r.Context())
	task, err := s.store.TransitionTask(r.Context(), taskID, session.User.ID, action, comment, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeTaskNotFound(w)
		case errors.Is(err, store.ErrInvalidTaskTransition):
			writeError(w, http.StatusConflict, "INVALID_TASK_STATE", "当前任务状态不允许这个操作，请刷新看板后再试。", nil)
		case errors.Is(err, store.ErrTaskBlocked):
			writeError(w, http.StatusConflict, "TASK_BLOCKED", "还有前置任务没有完成，这项任务暂时不能开始。", nil)
		case errors.Is(err, store.ErrNotTaskAssignee):
			writeError(w, http.StatusForbidden, "NOT_TASK_ASSIGNEE", "只有这项任务的负责人可以执行这个操作。", nil)
		case errors.Is(err, store.ErrTaskHasDocument):
			writeError(w, http.StatusConflict, "TASK_HAS_DOCUMENT", "这项任务有修订文档，请到【文档】提交修订或审核。", nil)
		default:
			fail(w, "transition task", err)
		}
		return
	}

	tasks, err := s.store.ListTasks(r.Context(), task.ProjectID)
	if err != nil {
		fail(w, "list tasks after transition", err)
		return
	}
	for index, item := range tasks {
		if item.ID == taskID {
			writeData(w, http.StatusOK, makeTaskDTO(item, index+1, session.User.ID))
			return
		}
	}
	fail(w, "find updated task", errors.New("task missing after transition"))
}
