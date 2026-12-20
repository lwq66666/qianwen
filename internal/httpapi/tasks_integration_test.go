package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func taskPlanItemPayload(key, title string, assignee any, dueDate any, dependsOn []string) map[string]any {
	if dependsOn == nil {
		dependsOn = []string{}
	}
	return map[string]any{
		"clientKey": key, "title": title, "description": "", "assigneeUserId": assignee,
		"dueDate": dueDate, "dependsOn": dependsOn,
	}
}

func savePlanRequest(client *apiClient, projectID int64, items []map[string]any, csrf string) apiResponse {
	return client.request(http.MethodPut, fmt.Sprintf("/api/projects/%d/task-plan", projectID),
		map[string]any{"items": items}, csrf)
}

func confirmPlanRequest(client *apiClient, projectID int64, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/task-plan/confirm", projectID), nil, csrf)
}

func listTasksRequest(client *apiClient, projectID int64) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/tasks", projectID), nil, "")
}

func listAuditRequest(client *apiClient, projectID int64, limit int) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/audit-logs?limit=%d", projectID, limit), nil, "")
}

func taskActionRequest(client *apiClient, taskID int64, action string, csrf string, body any) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/tasks/%d/%s", taskID, action), body, csrf)
}

func addMemberForTaskTest(t *testing.T, owner *apiClient, projectID int64, account string) int64 {
	t.Helper()
	resp := owner.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID),
		map[string]any{"account": account}, owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	return int64(responseData(t, resp)["userId"].(float64))
}

func createProjectForTaskTest(t *testing.T, client *apiClient, name string) int64 {
	t.Helper()
	resp := client.request(http.MethodPost, "/api/projects", map[string]any{"name": name}, client.csrf)
	requireStatus(t, resp, http.StatusCreated)
	return int64(responseData(t, resp)["id"].(float64))
}

func fetchTasks(t *testing.T, client *apiClient, projectID int64) []map[string]any {
	t.Helper()
	resp := listTasksRequest(client, projectID)
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "tasks")
	tasks := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		tasks = append(tasks, item.(map[string]any))
	}
	return tasks
}

func tasksByTitle(t *testing.T, tasks []map[string]any) map[string]map[string]any {
	t.Helper()
	result := make(map[string]map[string]any, len(tasks))
	for _, task := range tasks {
		result[stringField(t, task, "title")] = task
	}
	return result
}

func taskID(t *testing.T, task map[string]any) int64 {
	t.Helper()
	return int64(task["id"].(float64))
}

func taskActions(task map[string]any) []string {
	raw, _ := task["actions"].([]any)
	result := make([]string, 0, len(raw))
	for _, value := range raw {
		if text, ok := value.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func requireTaskStatus(t *testing.T, task map[string]any, want string) {
	t.Helper()
	if got := stringField(t, task, "status"); got != want {
		t.Fatalf("task status = %q, want %q; task=%v", got, want, task)
	}
}

func auditLogs(t *testing.T, client *apiClient, projectID int64, limit int) []map[string]any {
	t.Helper()
	resp := listAuditRequest(client, projectID, limit)
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "logs")
	logs := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		logs = append(logs, item.(map[string]any))
	}
	return logs
}

func auditHasAction(logs []map[string]any, action string) bool {
	for _, log := range logs {
		if log["action"] == action {
			return true
		}
	}
	return false
}

func TestTaskPlanValidationAndMembership(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("v2_owner", "v2_owner@example.com", "方案负责人", "Study2026!")
	member.register("v2_member", "v2_member@example.com", "方案成员", "Study2026!")
	outsider.register("v2_outsider", "v2_outsider@example.com", "方案局外人", "Study2026!")

	projectID := createProjectForTaskTest(t, owner, "任务方案验证项目")
	memberID := addMemberForTaskTest(t, owner, projectID, "v2_member")
	ownerID := int64(owner.user["id"].(float64))
	outsiderID := int64(outsider.user["id"].(float64))

	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, ""),
		http.StatusNotFound, "PLAN_NOT_FOUND")
	resp := listTasksRequest(owner, projectID)
	requireStatus(t, resp, http.StatusOK)
	if len(listField(t, responseData(t, resp), "tasks")) != 0 {
		t.Fatalf("a new project must have no tasks: %s", resp.Raw)
	}
	if len(auditLogs(t, owner, projectID, 20)) != 0 {
		t.Fatal("new project should have no audit logs")
	}

	// 非成员不能读取任何任务域数据，也不能保存方案。
	for _, path := range []string{"task-plan", "tasks", "audit-logs"} {
		requireError(t, outsider.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/%s", projectID, path), nil, ""),
			http.StatusNotFound, "PROJECT_NOT_FOUND")
	}
	validDraft := []map[string]any{
		taskPlanItemPayload("a", "任务 A", ownerID, "2026-12-28", nil),
		taskPlanItemPayload("b", "任务 B", memberID, nil, []string{"a"}),
	}
	requireError(t, savePlanRequest(outsider, projectID, validDraft, outsider.csrf), http.StatusNotFound, "PROJECT_NOT_FOUND")
	requireError(t, savePlanRequest(owner, projectID, validDraft, ""), http.StatusForbidden, "CSRF_INVALID")

	invalidCases := []struct {
		name       string
		items      []map[string]any
		messageHas string
	}{
		{"empty", []map[string]any{}, "至少需要 1 个"},
		{"missing title", []map[string]any{taskPlanItemPayload("a", "   ", ownerID, nil, nil)}, "任务名称"},
		{"title too long", []map[string]any{taskPlanItemPayload("a", strings.Repeat("长", 81), ownerID, nil, nil)}, "任务名称"},
		{"unknown dependency", []map[string]any{taskPlanItemPayload("a", "任务 A", ownerID, nil, []string{"missing"})}, "不存在的前置任务"},
		{"self dependency", []map[string]any{taskPlanItemPayload("a", "任务 A", ownerID, nil, []string{"a"})}, "依赖自己"},
		{"dependency cycle", []map[string]any{
			taskPlanItemPayload("a", "任务 A", ownerID, nil, []string{"b"}),
			taskPlanItemPayload("b", "任务 B", ownerID, nil, []string{"a"}),
		}, "循环"},
		{"assignee not a member", []map[string]any{taskPlanItemPayload("a", "任务 A", outsiderID, nil, nil)}, "负责人必须是当前项目成员"},
		{"invalid due date", []map[string]any{taskPlanItemPayload("a", "任务 A", ownerID, "2026-13-40", nil)}, "截止日期格式"},
		{"duplicate key", []map[string]any{
			taskPlanItemPayload("a", "任务 A", ownerID, nil, nil),
			taskPlanItemPayload("a", "任务 B", ownerID, nil, nil),
		}, "编号重复"},
		{"invalid client key", []map[string]any{taskPlanItemPayload("bad key!", "任务 A", ownerID, nil, nil)}, "clientKey"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := savePlanRequest(member, projectID, tc.items, member.csrf)
			payload := requireError(t, resp, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
			fields := mapField(t, payload, "fields")
			message := stringField(t, fields, "items")
			if !strings.Contains(message, tc.messageHas) {
				t.Fatalf("validation message %q does not contain %q; body=%s", message, tc.messageHas, resp.Raw)
			}
		})
	}
	if got := fetchTasks(t, owner, projectID); len(got) != 0 {
		t.Fatalf("invalid plan saves must not create tasks, got %d", len(got))
	}

	// 普通成员也可以保存草案（v0.2 规则：任何人类项目成员都能制定方案）。
	resp = savePlanRequest(member, projectID, validDraft, member.csrf)
	requireStatus(t, resp, http.StatusOK)
	plan := responseData(t, resp)
	if plan["status"] != "draft" || plan["createdByName"] != "方案成员" || plan["confirmedAt"] != nil {
		t.Fatalf("unexpected draft plan: %s", resp.Raw)
	}
	if int64(plan["createdBy"].(float64)) != int64(member.user["id"].(float64)) {
		t.Fatalf("draft creator not recorded: %s", resp.Raw)
	}
	items := listField(t, plan, "items")
	if len(items) != 2 {
		t.Fatalf("unexpected plan item count: %s", resp.Raw)
	}
	itemA := items[0].(map[string]any)
	itemB := items[1].(map[string]any)
	if itemA["dueDate"] != "2026-12-28" || itemA["assigneeUserId"] != float64(ownerID) || itemB["dueDate"] != nil {
		t.Fatalf("plan item normalization failed: %s", resp.Raw)
	}
	deps := listField(t, itemB, "dependsOn")
	if len(deps) != 1 || deps[0] != "a" {
		t.Fatalf("dependency key not preserved: %s", resp.Raw)
	}

	// 草案不产生正式任务，也不能被 worker 看到（当前 v0.2 的正式任务只由确认事务创建）。
	if got := fetchTasks(t, owner, projectID); len(got) != 0 {
		t.Fatalf("draft plan must not create tasks, got %d", len(got))
	}
	resp = owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, "")
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["status"] != "draft" {
		t.Fatalf("GET task-plan lost draft: %s", resp.Raw)
	}

	requireError(t, confirmPlanRequest(owner, projectID, ""), http.StatusForbidden, "CSRF_INVALID")
	requireError(t, confirmPlanRequest(outsider, projectID, outsider.csrf), http.StatusNotFound, "PROJECT_NOT_FOUND")
	resp = confirmPlanRequest(member, projectID, member.csrf)
	requireStatus(t, resp, http.StatusOK)
	confirmed := responseData(t, resp)
	confirmedPlan := mapField(t, confirmed, "plan")
	if confirmedPlan["status"] != "confirmed" || confirmedPlan["confirmedByName"] != "方案成员" || confirmedPlan["confirmedAt"] == nil {
		t.Fatalf("unexpected confirmed plan: %s", resp.Raw)
	}
	created := listField(t, confirmed, "tasks")
	if len(created) != 2 {
		t.Fatalf("confirm should create 2 tasks, got %s", resp.Raw)
	}
	firstIDs := []float64{created[0].(map[string]any)["id"].(float64), created[1].(map[string]any)["id"].(float64)}

	// 确认后不能再覆盖草案；重复确认是幂等的，不会重复建任务或重写进度。
	requireError(t, savePlanRequest(owner, projectID, validDraft, owner.csrf), http.StatusConflict, "PLAN_ALREADY_CONFIRMED")
	resp = confirmPlanRequest(owner, projectID, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	againTasks := listField(t, responseData(t, resp), "tasks")
	if len(againTasks) != 2 {
		t.Fatalf("repeat confirm created extra tasks: %s", resp.Raw)
	}
	for i, raw := range againTasks {
		if raw.(map[string]any)["id"].(float64) != firstIDs[i] {
			t.Fatalf("repeat confirm changed task IDs: %s", resp.Raw)
		}
	}

	logs := auditLogs(t, owner, projectID, 50)
	if len(logs) != 1 || logs[0]["action"] != "task_plan.confirmed" || logs[0]["actorName"] != "方案成员" {
		t.Fatalf("unexpected audit logs after confirm/idempotent retry: %v", logs)
	}
	if !strings.Contains(stringField(t, logs[0], "summary"), "生成 2 个正式任务") {
		t.Fatalf("audit summary missing generated count: %v", logs[0])
	}
	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/audit-logs?limit=0", projectID), nil, ""),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, outsider.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/tasks", projectID), nil, ""),
		http.StatusNotFound, "PROJECT_NOT_FOUND")
}

func TestTaskBoardTransitionsAndDependencies(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("board_owner", "board_owner@example.com", "看板负责人", "Study2026!")
	member.register("board_member", "board_member@example.com", "看板成员", "Study2026!")
	ownerID := int64(owner.user["id"].(float64))
	memberID := int64(member.user["id"].(float64))
	projectID := createProjectForTaskTest(t, owner, "人工智能行业调研报告")
	addMemberForTaskTest(t, owner, projectID, "board_member")

	items := []map[string]any{
		taskPlanItemPayload("t1", "搜集行业现状素材", ownerID, "2026-12-25", nil),
		taskPlanItemPayload("t2", "搜集技术趋势与风险素材", memberID, "2026-12-25", nil),
		taskPlanItemPayload("t3", "撰写调研报告草稿", ownerID, nil, []string{"t1", "t2"}),
		taskPlanItemPayload("t4", "校对并生成终稿", nil, nil, []string{"t3"}),
	}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	resp := confirmPlanRequest(owner, projectID, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	tasks := tasksByTitle(t, fetchTasks(t, owner, projectID))
	t1, t2, t3, t4 := tasks["搜集行业现状素材"], tasks["搜集技术趋势与风险素材"], tasks["撰写调研报告草稿"], tasks["校对并生成终稿"]
	if len(tasks) != 4 {
		t.Fatalf("expected 4 tasks after confirm, got %d", len(tasks))
	}
	for _, task := range tasks {
		requireTaskStatus(t, task, "todo")
	}
	if t1["isBlocked"] != false || len(listField(t, t1, "blockedBy")) != 0 || !containsString(taskActions(t1), "start") {
		t.Fatalf("root task t1 should be unblocked and startable by its assignee: %v", t1)
	}
	if t3["isBlocked"] != true || len(listField(t, t3, "blockedBy")) != 2 || containsString(taskActions(t3), "start") {
		t.Fatalf("t3 should be blocked by t1+t2: %v", t3)
	}
	if len(listField(t, t3, "dependsOn")) != 2 {
		t.Fatalf("task DTO should expose the full dependency list for display: %v", t3)
	}
	if t4["isBlocked"] != true || len(listField(t, t4, "blockedBy")) != 1 {
		t.Fatalf("t4 should be blocked by t3: %v", t4)
	}
	memberView := tasksByTitle(t, fetchTasks(t, member, projectID))
	if !containsString(taskActions(memberView["搜集技术趋势与风险素材"]), "start") {
		t.Fatal("member should be able to start their own assigned task t2")
	}
	if containsString(taskActions(memberView["搜集行业现状素材"]), "start") {
		t.Fatal("member must not be able to start t1 assigned to the owner")
	}

	requireError(t, taskActionRequest(owner, taskID(t, t3), "start", owner.csrf, nil), http.StatusConflict, "TASK_BLOCKED")
	requireError(t, taskActionRequest(owner, taskID(t, t2), "start", owner.csrf, nil), http.StatusForbidden, "NOT_TASK_ASSIGNEE")

	// 任务 2：成员执行 → 提交 → 被退回并带意见 → 重新提交 → 通过。
	resp = taskActionRequest(member, taskID(t, t2), "start", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	t2 = responseData(t, resp)
	requireTaskStatus(t, t2, "in_progress")
	if !containsString(taskActions(t2), "submit") || t2["assigneeUserId"] != float64(memberID) {
		t.Fatalf("unexpected t2 after start: %v", t2)
	}
	requireError(t, taskActionRequest(owner, taskID(t, t2), "submit", owner.csrf, nil), http.StatusForbidden, "NOT_TASK_ASSIGNEE")
	resp = taskActionRequest(member, taskID(t, t2), "submit", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	t2 = responseData(t, resp)
	requireTaskStatus(t, t2, "in_review")
	for _, action := range []string{"approve", "reject", "cancel"} {
		if !containsString(taskActions(t2), action) {
			t.Fatalf("in_review task should expose %q to project members: %v", action, t2)
		}
	}
	requireError(t, taskActionRequest(owner, taskID(t, t2), "reject", owner.csrf, map[string]any{"comment": "   "}),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	resp = taskActionRequest(owner, taskID(t, t2), "reject", owner.csrf, map[string]any{"comment": "请补充近三年的数据案例。"})
	requireStatus(t, resp, http.StatusOK)
	t2 = responseData(t, resp)
	requireTaskStatus(t, t2, "in_progress")
	if t2["lastReviewComment"] != "请补充近三年的数据案例。" || t2["submittedAt"] != nil {
		t.Fatalf("rejection feedback/timestamps not recorded: %v", t2)
	}
	memberView = tasksByTitle(t, fetchTasks(t, member, projectID))
	if !containsString(taskActions(memberView["搜集技术趋势与风险素材"]), "submit") {
		t.Fatal("assignee should be able to resubmit after rejection")
	}
	resp = taskActionRequest(member, taskID(t, t2), "submit", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "in_review")
	resp = taskActionRequest(owner, taskID(t, t2), "approve", owner.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	t2 = responseData(t, resp)
	requireTaskStatus(t, t2, "done")
	if t2["completedAt"] == nil || t2["lastReviewComment"] != nil || len(taskActions(t2)) != 0 {
		t.Fatalf("unexpected task state after approval: %v", t2)
	}

	// 任务 1：负责人执行，普通成员也可以验收；只有任务 1、2 都通过后任务 3 才解锁。
	requireStatus(t, taskActionRequest(owner, taskID(t, t1), "start", owner.csrf, nil), http.StatusOK)
	requireStatus(t, taskActionRequest(owner, taskID(t, t1), "submit", owner.csrf, nil), http.StatusOK)
	resp = taskActionRequest(member, taskID(t, t1), "approve", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "done")

	afterUpstream := tasksByTitle(t, fetchTasks(t, owner, projectID))
	if afterUpstream["撰写调研报告草稿"]["isBlocked"] != false || len(listField(t, afterUpstream["撰写调研报告草稿"], "blockedBy")) != 0 ||
		!containsString(taskActions(afterUpstream["撰写调研报告草稿"]), "start") {
		t.Fatalf("t3 should unlock only after both t1 and t2 are done: %v", afterUpstream["撰写调研报告草稿"])
	}
	if afterUpstream["校对并生成终稿"]["isBlocked"] != true {
		t.Fatal("t4 must stay blocked while t3 is not done")
	}

	requireStatus(t, taskActionRequest(owner, taskID(t, t3), "start", owner.csrf, nil), http.StatusOK)
	requireStatus(t, taskActionRequest(owner, taskID(t, t3), "submit", owner.csrf, nil), http.StatusOK)
	resp = taskActionRequest(member, taskID(t, t3), "reject", member.csrf, map[string]any{"comment": "结构需要再压缩。"})
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "in_progress")
	requireStatus(t, taskActionRequest(owner, taskID(t, t3), "submit", owner.csrf, nil), http.StatusOK)
	requireStatus(t, taskActionRequest(member, taskID(t, t3), "approve", member.csrf, nil), http.StatusOK)

	// 任务 4 未分配：成员开始时自动认领；之后只有该成员能提交，其他成员仍可验收。
	unblocked4 := tasksByTitle(t, fetchTasks(t, member, projectID))["校对并生成终稿"]
	if unblocked4["isBlocked"] != false || !containsString(taskActions(unblocked4), "start") {
		t.Fatalf("t4 should be unblocked after t3 is done: %v", unblocked4)
	}
	resp = taskActionRequest(member, taskID(t, unblocked4), "start", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	t4 = responseData(t, resp)
	requireTaskStatus(t, t4, "in_progress")
	if t4["assigneeUserId"] != float64(memberID) {
		t.Fatalf("unassigned task should be claimed by starter: %v", t4)
	}
	requireError(t, taskActionRequest(owner, taskID(t, t4), "submit", owner.csrf, nil), http.StatusForbidden, "NOT_TASK_ASSIGNEE")
	requireStatus(t, taskActionRequest(member, taskID(t, t4), "submit", member.csrf, nil), http.StatusOK)
	resp = taskActionRequest(owner, taskID(t, t4), "approve", owner.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "done")

	finalTasks := fetchTasks(t, owner, projectID)
	if len(finalTasks) != 4 {
		t.Fatalf("expected exactly 4 tasks, got %d", len(finalTasks))
	}
	for _, task := range finalTasks {
		requireTaskStatus(t, task, "done")
		if task["isBlocked"] != false || len(taskActions(task)) != 0 || len(listField(t, task, "blockedBy")) != 0 {
			t.Fatalf("done task should have no blocked/action state: %v", task)
		}
	}
	requireError(t, taskActionRequest(owner, taskID(t, t1), "cancel", owner.csrf, nil), http.StatusConflict, "INVALID_TASK_STATE")
	requireError(t, taskActionRequest(owner, taskID(t, t1), "approve", owner.csrf, nil), http.StatusConflict, "INVALID_TASK_STATE")

	logsBeforeRepeat := auditLogs(t, owner, projectID, 50)
	for _, action := range []string{"task_plan.confirmed", "task.started", "task.submitted", "task.approved", "task.rejected"} {
		if !auditHasAction(logsBeforeRepeat, action) {
			t.Errorf("audit logs missing %q: %v", action, logsBeforeRepeat)
		}
	}
	confirmCount := 0
	for _, log := range logsBeforeRepeat {
		if log["action"] == "task_plan.confirmed" {
			confirmCount++
		}
		if log["actorName"] == nil || log["actorName"] == "" || log["createdAt"] == nil || log["summary"] == nil {
			t.Errorf("audit log missing snapshot fields: %v", log)
		}
	}
	if confirmCount != 1 {
		t.Fatalf("expected exactly one confirm audit event, got %d", confirmCount)
	}
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	afterRepeat := fetchTasks(t, owner, projectID)
	for _, task := range afterRepeat {
		requireTaskStatus(t, task, "done")
	}
	if len(auditLogs(t, owner, projectID, 50)) != len(logsBeforeRepeat) {
		t.Fatal("idempotent repeat confirm must not add audit events")
	}
}

func TestTaskClaimCancelAndMemberRemoval(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("claim_owner", "claim_owner@example.com", "认领负责人", "Study2026!")
	member.register("claim_member", "claim_member@example.com", "认领成员", "Study2026!")
	ownerID := int64(owner.user["id"].(float64))
	memberID := int64(member.user["id"].(float64))
	projectID := createProjectForTaskTest(t, owner, "认领与取消项目")
	addMemberForTaskTest(t, owner, projectID, "claim_member")

	items := []map[string]any{
		taskPlanItemPayload("c1", "未分配的可认领任务", nil, nil, nil),
		taskPlanItemPayload("c2", "会被取消的前置任务", memberID, nil, nil),
		taskPlanItemPayload("c3", "等待已取消前置的任务", nil, nil, []string{"c2"}),
		taskPlanItemPayload("c4", "移除负责人后仍能推进的任务", memberID, nil, nil),
	}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	tasks := tasksByTitle(t, fetchTasks(t, member, projectID))
	c1, c2, c3, c4 := tasks["未分配的可认领任务"], tasks["会被取消的前置任务"], tasks["等待已取消前置的任务"], tasks["移除负责人后仍能推进的任务"]

	resp := taskActionRequest(member, taskID(t, c1), "start", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	c1 = responseData(t, resp)
	requireTaskStatus(t, c1, "in_progress")
	if c1["assigneeUserId"] != float64(memberID) {
		t.Fatalf("starting an unassigned task should claim it: %v", c1)
	}
	requireError(t, taskActionRequest(owner, taskID(t, c1), "submit", owner.csrf, nil), http.StatusForbidden, "NOT_TASK_ASSIGNEE")
	requireStatus(t, taskActionRequest(member, taskID(t, c1), "submit", member.csrf, nil), http.StatusOK)
	requireStatus(t, taskActionRequest(owner, taskID(t, c1), "approve", owner.csrf, nil), http.StatusOK)

	resp = taskActionRequest(member, taskID(t, c2), "cancel", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	c2 = responseData(t, resp)
	requireTaskStatus(t, c2, "cancelled")
	if c2["cancelledAt"] == nil || len(taskActions(c2)) != 0 {
		t.Fatalf("unexpected cancelled task state: %v", c2)
	}
	afterCancel := tasksByTitle(t, fetchTasks(t, owner, projectID))
	c3 = afterCancel["等待已取消前置的任务"]
	if c3["isBlocked"] != true {
		t.Fatalf("dependent of a cancelled task must remain blocked: %v", c3)
	}
	blockedBy := listField(t, c3, "blockedBy")
	if len(blockedBy) != 1 || blockedBy[0].(map[string]any)["status"] != "cancelled" {
		t.Fatalf("blocked reason should expose the cancelled dependency: %v", c3)
	}
	if containsString(taskActions(c3), "start") {
		t.Fatalf("blocked task must not offer start: %v", c3)
	}
	requireError(t, taskActionRequest(owner, taskID(t, c3), "start", owner.csrf, nil), http.StatusConflict, "TASK_BLOCKED")
	requireError(t, taskActionRequest(owner, taskID(t, c2), "start", owner.csrf, nil), http.StatusConflict, "INVALID_TASK_STATE")
	resp = taskActionRequest(owner, taskID(t, c3), "cancel", owner.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "cancelled")

	// 成员先开始 c4，再被负责人移除：任务保留但变为待认领，任何项目成员都可以继续提交。
	resp = taskActionRequest(member, taskID(t, c4), "start", member.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireStatus(t, owner.request(http.MethodDelete, fmt.Sprintf("/api/projects/%d/members/%d", projectID, memberID), nil, owner.csrf),
		http.StatusNoContent)
	requireError(t, member.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/tasks", projectID), nil, ""),
		http.StatusNotFound, "PROJECT_NOT_FOUND")
	requireError(t, taskActionRequest(member, taskID(t, c4), "submit", member.csrf, nil), http.StatusNotFound, "TASK_NOT_FOUND")

	afterRemoval := tasksByTitle(t, fetchTasks(t, owner, projectID))
	c4 = afterRemoval["移除负责人后仍能推进的任务"]
	requireTaskStatus(t, c4, "in_progress")
	if c4["assigneeUserId"] != nil {
		t.Fatalf("removed member must be unassigned from tasks: %v", c4)
	}
	if !containsString(taskActions(c4), "submit") {
		t.Fatalf("unassigned in-progress task should be continuable by remaining members: %v", c4)
	}
	for _, title := range []string{"未分配的可认领任务", "会被取消的前置任务"} {
		if afterRemoval[title]["assigneeUserId"] != nil {
			t.Fatalf("removed member still assigned to %s: %v", title, afterRemoval[title])
		}
	}
	planResp := owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, "")
	requireStatus(t, planResp, http.StatusOK)
	for _, raw := range listField(t, responseData(t, planResp), "items") {
		item := raw.(map[string]any)
		if item["assigneeUserId"] != nil {
			t.Fatalf("removed member still assigned in saved plan: %v", item)
		}
	}

	resp = taskActionRequest(owner, taskID(t, c4), "submit", owner.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "in_review")
	resp = taskActionRequest(owner, taskID(t, c4), "approve", owner.csrf, nil)
	requireStatus(t, resp, http.StatusOK)
	requireTaskStatus(t, responseData(t, resp), "done")
	if ownerID == memberID {
		t.Fatal("test fixture must use two distinct users")
	}
	// 移除成员前的审计仍保留操作者姓名快照，之后仍可由负责人查看。
	logs := auditLogs(t, owner, projectID, 50)
	if !auditHasAction(logs, "task.cancelled") || !auditHasAction(logs, "task.approved") {
		t.Fatalf("audit trail lost after member removal: %v", logs)
	}
	foundRemovedActor := false
	for _, log := range logs {
		if log["actorName"] == "认领成员" {
			foundRemovedActor = true
		}
	}
	if !foundRemovedActor {
		t.Fatal("audit did not retain removed member's display-name snapshot")
	}
}

func TestTaskEndpointsRequireAuthentication(t *testing.T) {
	env := newTestEnv(t)
	anon := env.newClient(t)
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/projects/1/task-plan"},
		{http.MethodPut, "/api/projects/1/task-plan"},
		{http.MethodPost, "/api/projects/1/task-plan/confirm"},
		{http.MethodGet, "/api/projects/1/tasks"},
		{http.MethodGet, "/api/projects/1/audit-logs"},
		{http.MethodPost, "/api/tasks/1/start"},
		{http.MethodPost, "/api/tasks/1/submit"},
		{http.MethodPost, "/api/tasks/1/approve"},
		{http.MethodPost, "/api/tasks/1/reject"},
		{http.MethodPost, "/api/tasks/1/cancel"},
	} {
		resp := anon.request(tc.method, tc.path, nil, "")
		if resp.Status != http.StatusUnauthorized {
			t.Errorf("%s %s: status=%d, want 401; body=%s", tc.method, tc.path, resp.Status, resp.Raw)
		}
		errorPayload(t, resp)
	}
}
