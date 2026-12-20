package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"tongzhou.local/app/internal/agent"
	"tongzhou.local/app/internal/store"
)

func briefPayload(goal, deliverables, focusAreas, constraints string, dueDate any) map[string]any {
	return map[string]any{
		"goal": goal, "deliverables": deliverables, "focusAreas": focusAreas,
		"constraints": constraints, "dueDate": dueDate,
	}
}

func putBriefRequest(client *apiClient, projectID int64, payload map[string]any, csrf string) apiResponse {
	return client.request(http.MethodPut, fmt.Sprintf("/api/projects/%d/brief", projectID), payload, csrf)
}

func postMessageRequest(client *apiClient, projectID int64, body, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/messages", projectID), map[string]any{"body": body}, csrf)
}

func listMessagesRequest(client *apiClient, projectID int64) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/messages", projectID), nil, "")
}

func listRunsRequest(client *apiClient, projectID int64, limit int) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/agent-runs?limit=%d", projectID, limit), nil, "")
}

func messageMaps(t *testing.T, resp apiResponse) []map[string]any {
	t.Helper()
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "messages")
	items := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		items = append(items, item.(map[string]any))
	}
	return items
}

func runMaps(t *testing.T, resp apiResponse) []map[string]any {
	t.Helper()
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "runs")
	items := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		items = append(items, item.(map[string]any))
	}
	return items
}

func TestBriefVersionsValidationAndAccess(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("brief_owner", "brief_owner@example.com", "简报负责人", "Study2026!")
	member.register("brief_member", "brief_member@example.com", "简报成员", "Study2026!")
	outsider.register("brief_outsider", "brief_outsider@example.com", "简报局外人", "Study2026!")

	projectID := createProjectForTaskTest(t, owner, "项目简报验证")
	addMemberForTaskTest(t, owner, projectID, "brief_member")

	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID), nil, ""),
		http.StatusNotFound, "BRIEF_NOT_FOUND")
	requireError(t, outsider.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID), nil, ""),
		http.StatusNotFound, "PROJECT_NOT_FOUND")
	requireError(t, env.newClient(t).request(http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID), nil, ""),
		http.StatusUnauthorized, "AUTH_REQUIRED")

	valid := briefPayload("完成一份 3000 字的人工智能行业调研报告。", "一份 3000 字的 Markdown 调研报告终稿。",
		"行业现状、技术趋势、风险挑战", "两周内完成；引用素材需可追溯。", "2026-12-31")
	requireError(t, putBriefRequest(owner, projectID, valid, ""), http.StatusForbidden, "CSRF_INVALID")
	requireError(t, putBriefRequest(outsider, projectID, valid, outsider.csrf), http.StatusNotFound, "PROJECT_NOT_FOUND")

	invalidCases := []struct {
		name    string
		payload map[string]any
		field   string
	}{
		{"empty goal", briefPayload("  ", "", "", "", nil), "goal"},
		{"goal too long", briefPayload(strings.Repeat("长", 501), "", "", "", nil), "goal"},
		{"deliverables too long", briefPayload("目标", strings.Repeat("长", 501), "", "", nil), "deliverables"},
		{"focus too long", briefPayload("目标", "", strings.Repeat("长", 501), "", nil), "focusAreas"},
		{"constraints too long", briefPayload("目标", "", "", strings.Repeat("长", 501), nil), "constraints"},
		{"bad due date", briefPayload("目标", "", "", "", "2026-13-40"), "dueDate"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			resp := putBriefRequest(member, projectID, tc.payload, member.csrf)
			payload := requireError(t, resp, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
			fields := mapField(t, payload, "fields")
			if fields[tc.field] == nil || fields[tc.field] == "" {
				t.Fatalf("expected field %q validation message, got %s", tc.field, resp.Raw)
			}
		})
	}

	resp := putBriefRequest(member, projectID, valid, member.csrf)
	requireStatus(t, resp, http.StatusOK)
	v1 := responseData(t, resp)
	if v1["version"] != float64(1) || v1["createdByName"] != "简报成员" || v1["goal"] != valid["goal"] ||
		v1["deliverables"] != valid["deliverables"] || v1["focusAreas"] != valid["focusAreas"] ||
		v1["constraints"] != valid["constraints"] || v1["dueDate"] != "2026-12-31" {
		t.Fatalf("unexpected brief v1: %s", resp.Raw)
	}
	firstVersionID := int64(v1["id"].(float64))

	// GET 返回最新版本；负责人也可以继续保存，版本号递增而不覆盖历史。
	resp = owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID), nil, "")
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["version"] != float64(1) {
		t.Fatalf("owner should read same latest brief: %s", resp.Raw)
	}
	second := briefPayload("完成一份面向课程评审的 AI 行业调研报告，重点覆盖风险挑战。", "", "风险挑战", "两周内完成；只使用已审核素材。", nil)
	resp = putBriefRequest(owner, projectID, second, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	v2 := responseData(t, resp)
	if v2["version"] != float64(2) || v2["createdByName"] != "简报负责人" || v2["dueDate"] != nil {
		t.Fatalf("unexpected brief v2: %s", resp.Raw)
	}
	if int64(v2["id"].(float64)) == firstVersionID {
		t.Fatal("saving brief should append a new revision, not overwrite v1")
	}
	var historyCount int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM project_brief_revisions WHERE project_id = ?`, projectID).Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if historyCount != 2 {
		t.Fatalf("expected 2 brief revisions (append-only), got %d", historyCount)
	}
	resp = member.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID), nil, "")
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["version"] != float64(2) || responseData(t, resp)["goal"] != second["goal"] {
		t.Fatalf("GET brief did not return latest v2: %s", resp.Raw)
	}
}

func TestDiscussionTriggerAndMockProjectManagerRun(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("pm_owner", "pm_owner@example.com", "项目经理负责人", "Study2026!")
	member.register("pm_member", "pm_member@example.com", "项目经理成员", "Study2026!")
	outsider.register("pm_outsider", "pm_outsider@example.com", "项目经理局外人", "Study2026!")
	ownerID := int64(owner.user["id"].(float64))
	memberID := int64(member.user["id"].(float64))
	projectID := createProjectForTaskTest(t, owner, "人工智能行业调研报告")
	addMemberForTaskTest(t, owner, projectID, "pm_member")
	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	ctx := context.Background()

	// 初始频道为空；普通消息不需要简报、不触发 Agent。
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 0 {
		t.Fatalf("new project should have no messages: %v", got)
	}
	if got := runMaps(t, listRunsRequest(owner, projectID, 10)); len(got) != 0 {
		t.Fatalf("new project should have no agent runs: %v", got)
	}
	requireError(t, postMessageRequest(owner, projectID, "大家好，先交流一下。", ""), http.StatusForbidden, "CSRF_INVALID")
	resp := postMessageRequest(owner, projectID, "大家好，先交流一下。", owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	data := responseData(t, resp)
	if data["run"] != nil {
		t.Fatalf("normal message must not trigger a run: %s", resp.Raw)
	}
	normalMessage := mapField(t, data, "message")
	if normalMessage["authorKind"] != "human" || normalMessage["authorName"] != "项目经理负责人" ||
		int64(normalMessage["authorUserId"].(float64)) != ownerID || normalMessage["body"] != "大家好，先交流一下。" {
		t.Fatalf("unexpected normal message: %s", resp.Raw)
	}

	// 没有简报时 @PM 被明确拒绝，消息/运行都不留下半成品。
	requireError(t, postMessageRequest(member, projectID, "@项目经理 Agent 请拆解任务", member.csrf),
		http.StatusConflict, "BRIEF_REQUIRED")
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 1 {
		t.Fatalf("BRIEF_REQUIRED must roll back the message, got %d messages", len(got))
	}
	if got := runMaps(t, listRunsRequest(owner, projectID, 10)); len(got) != 0 {
		t.Fatalf("BRIEF_REQUIRED must not queue a run, got %v", got)
	}

	brief := briefPayload("完成一份 3000 字的人工智能行业调研报告，覆盖行业现状、技术趋势和风险挑战。",
		"一份 3000 字的 Markdown 调研报告终稿。", "行业现状、技术趋势、风险挑战", "两周内完成；引用素材需可追溯。", "2026-12-31")
	resp = putBriefRequest(owner, projectID, brief, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	briefDTO := responseData(t, resp)
	briefID := int64(briefDTO["id"].(float64))

	// 正式触发：消息和 queued 运行在同一事务里写入；模板大小写/空白不影响识别。
	resp = postMessageRequest(member, projectID, "  @项目经理 Agent 请根据简报拆解任务  ", member.csrf)
	requireStatus(t, resp, http.StatusCreated)
	data = responseData(t, resp)
	triggerMessage := mapField(t, data, "message")
	if triggerMessage["body"] != "@项目经理 Agent 请根据简报拆解任务" ||
		triggerMessage["authorKind"] != "human" || triggerMessage["authorName"] != "项目经理成员" {
		t.Fatalf("unexpected trigger message: %s", resp.Raw)
	}
	run := mapField(t, data, "run")
	runID := int64(run["id"].(float64))
	if run["status"] != "queued" || run["agentKey"] != "project_manager" || run["agentName"] != "项目经理 Agent" ||
		run["triggeredByName"] != "项目经理成员" || int64(run["triggeredByUserId"].(float64)) != memberID ||
		int64(run["triggerMessageId"].(float64)) != int64(triggerMessage["id"].(float64)) ||
		int64(run["briefRevisionId"].(float64)) != briefID || run["startedAt"] != nil || run["finishedAt"] != nil {
		t.Fatalf("unexpected queued run DTO: %s", resp.Raw)
	}
	if got := runMaps(t, listRunsRequest(owner, projectID, 10)); len(got) != 1 || got[0]["status"] != "queued" {
		t.Fatalf("new run should be listed as queued: %v", got)
	}
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 2 {
		t.Fatalf("expected human messages only before worker runs, got %d", len(got))
	}

	// 同一项目同时只允许一个活跃运行；第二条 @ 被拒绝且不保存。
	requireError(t, postMessageRequest(owner, projectID, "@项目经理 Agent 再拆一次", owner.csrf),
		http.StatusConflict, "AGENT_BUSY")
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 2 {
		t.Fatalf("AGENT_BUSY must not save another message, got %d", len(got))
	}
	if got := runMaps(t, listRunsRequest(owner, projectID, 10)); len(got) != 1 {
		t.Fatalf("AGENT_BUSY must not create another run, got %d", len(got))
	}

	// 草案阶段：没有正式任务，任务方案也还没有落地。
	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, ""),
		http.StatusNotFound, "PLAN_NOT_FOUND")
	if got := fetchTasks(t, owner, projectID); len(got) != 0 {
		t.Fatalf("queued/running Agent run must not create formal tasks, got %d", len(got))
	}

	// 手动驱动一条 queued 运行（生产进程中由 Worker.Run 轮询调用）。
	processed, err := worker.ProcessNext(ctx)
	if err != nil || !processed {
		t.Fatalf("ProcessNext = %v, %v; want processed true, nil", processed, err)
	}
	if processed, err := worker.ProcessNext(ctx); err != nil || processed {
		t.Fatalf("empty queue ProcessNext = %v, %v; want false, nil", processed, err)
	}
	runs := runMaps(t, listRunsRequest(owner, projectID, 10))
	if len(runs) != 1 {
		t.Fatalf("expected one run, got %v", runs)
	}
	run = runs[0]
	if run["status"] != "succeeded" || run["startedAt"] == nil || run["finishedAt"] == nil || run["errorMessage"] != nil {
		t.Fatalf("unexpected completed run: %v", run)
	}
	output := mapField(t, run, "output")
	if output["simulated"] != true || len(listField(t, output, "items")) != 4 {
		t.Fatalf("unexpected mock output: %v", output)
	}
	if !strings.Contains(stringField(t, output, "summary"), "模拟") {
		t.Fatalf("mock summary should be explicitly simulated: %v", output)
	}

	// Agent 回复出现在频道；它只是说明，方案本身仍是 draft。
	messages := messageMaps(t, listMessagesRequest(owner, projectID))
	if len(messages) != 3 {
		t.Fatalf("expected 3 messages after run, got %d", len(messages))
	}
	reply := messages[2]
	if reply["authorKind"] != "agent" || reply["authorName"] != "项目经理 Agent" || reply["agentKey"] != "project_manager" ||
		int64(reply["agentRunId"].(float64)) != runID || !strings.Contains(stringField(t, reply, "body"), "模拟 Agent") ||
		!strings.Contains(stringField(t, reply, "body"), "确认") {
		t.Fatalf("unexpected agent reply: %v", reply)
	}
	if got := fetchTasks(t, owner, projectID); len(got) != 0 {
		t.Fatalf("Agent plan is still a draft; no formal tasks may exist yet, got %d", len(got))
	}
	planResp := owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, "")
	requireStatus(t, planResp, http.StatusOK)
	plan := responseData(t, planResp)
	if plan["status"] != "draft" || plan["createdByName"] != "项目经理成员" ||
		int64(plan["sourceAgentRunId"].(float64)) != runID {
		t.Fatalf("unexpected agent-drafted plan metadata: %s", planResp.Raw)
	}
	items := listField(t, plan, "items")
	if len(items) != 4 {
		t.Fatalf("expected 4 drafted plan items, got %d", len(items))
	}
	titles := make([]string, 0, 4)
	for _, raw := range items {
		item := raw.(map[string]any)
		titles = append(titles, stringField(t, item, "title"))
		if item["assigneeUserId"] != nil {
			t.Fatalf("mock PM should leave assignee for humans: %v", item)
		}
	}
	if titles[0] != "搜集行业现状素材" || titles[1] != "搜集技术趋势与风险素材" || titles[2] != "撰写调研报告草稿" || titles[3] != "校对并生成终稿" {
		t.Fatalf("unexpected mock task titles: %v", titles)
	}
	depsThird := listField(t, items[2].(map[string]any), "dependsOn")
	depsFourth := listField(t, items[3].(map[string]any), "dependsOn")
	if len(depsThird) != 2 || depsThird[0] != "pm_1" || depsThird[1] != "pm_2" || len(depsFourth) != 1 || depsFourth[0] != "pm_3" {
		t.Fatalf("unexpected mock dependencies: third=%v fourth=%v", depsThird, depsFourth)
	}
	if items[3].(map[string]any)["dueDate"] != "2026-12-31" || items[0].(map[string]any)["dueDate"] != nil {
		t.Fatalf("only the final mock task should inherit brief due date: %v", items)
	}

	// 已有草案后，PM 不覆盖人类内容。
	requireError(t, postMessageRequest(owner, projectID, "@项目经理 Agent 重新给我一份", owner.csrf),
		http.StatusConflict, "PLAN_ALREADY_EXISTS")
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 3 {
		t.Fatalf("PLAN_ALREADY_EXISTS must not save the mention message, got %d", len(got))
	}

	// 人类确认 Agent 起草的草案：与普通方案走同一闸门，来源字段保留。
	confirmResp := confirmPlanRequest(owner, projectID, owner.csrf)
	requireStatus(t, confirmResp, http.StatusOK)
	confirmedData := responseData(t, confirmResp)
	confirmedPlan := mapField(t, confirmedData, "plan")
	if confirmedPlan["status"] != "confirmed" || int64(confirmedPlan["sourceAgentRunId"].(float64)) != runID {
		t.Fatalf("confirm should keep agent source and mark confirmed: %s", confirmResp.Raw)
	}
	createdTasks := listField(t, confirmedData, "tasks")
	if len(createdTasks) != 4 {
		t.Fatalf("expected 4 formal tasks after human confirmation, got %d", len(createdTasks))
	}
	for _, raw := range createdTasks {
		requireTaskStatus(t, raw.(map[string]any), "todo")
	}
	// 再次 @ 时已有确认方案，仍然不允许覆盖。
	requireError(t, postMessageRequest(member, projectID, "@项目经理 Agent 再做一次", member.csrf),
		http.StatusConflict, "PLAN_ALREADY_EXISTS")
}

func TestProjectManagerRunDoesNotOverwriteHumanDraft(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("race_owner", "race_owner@example.com", "并发负责人", "Study2026!")
	member.register("race_member", "race_member@example.com", "并发成员", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "并发保护项目")
	addMemberForTaskTest(t, owner, projectID, "race_member")
	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	ctx := context.Background()

	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("目标", "", "", "", nil), owner.csrf), http.StatusOK)
	resp := postMessageRequest(member, projectID, "@项目经理 Agent 帮我拆一下", member.csrf)
	requireStatus(t, resp, http.StatusCreated)
	run := mapField(t, responseData(t, resp), "run")
	runID := int64(run["id"].(float64))

	// 在 worker 处理之前，人类先保存了自己的草案（例如另一位成员抢先开始写方案）。
	humanDraft := []map[string]any{
		taskPlanItemPayload("human_1", "人类自己写的任务", nil, nil, nil),
	}
	requireStatus(t, savePlanRequest(owner, projectID, humanDraft, owner.csrf), http.StatusOK)

	processed, err := worker.ProcessNext(ctx)
	if err != nil || !processed {
		t.Fatalf("ProcessNext = %v, %v; want processed true, nil", processed, err)
	}
	runs := runMaps(t, listRunsRequest(owner, projectID, 10))
	if len(runs) != 1 || int64(runs[0]["id"].(float64)) != runID {
		t.Fatalf("unexpected runs after protected failure: %v", runs)
	}
	if runs[0]["status"] != "failed" || runs[0]["errorMessage"] == nil || runs[0]["output"] != nil {
		t.Fatalf("run should be failed without output when plan already exists: %v", runs[0])
	}
	if runs[0]["finishedAt"] == nil {
		t.Fatalf("failed run should record finishedAt: %v", runs[0])
	}
	messages := messageMaps(t, listMessagesRequest(owner, projectID))
	if len(messages) != 2 {
		t.Fatalf("expected trigger + agent explanation, got %d", len(messages))
	}
	if messages[1]["authorKind"] != "agent" || !strings.Contains(stringField(t, messages[1], "body"), "不会覆盖") {
		t.Fatalf("failure should leave a clear agent explanation: %v", messages[1])
	}

	planResp := owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, "")
	requireStatus(t, planResp, http.StatusOK)
	plan := responseData(t, planResp)
	if plan["status"] != "draft" || plan["sourceAgentRunId"] != nil {
		t.Fatalf("human draft metadata must remain untouched: %s", planResp.Raw)
	}
	items := listField(t, plan, "items")
	if len(items) != 1 || items[0].(map[string]any)["title"] != "人类自己写的任务" {
		t.Fatalf("human draft was overwritten: %s", planResp.Raw)
	}
}

func TestCollaborationInputLimitsAndAccess(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("limits_owner", "limits_owner@example.com", "限制负责人", "Study2026!")
	outsider.register("limits_outsider", "limits_outsider@example.com", "限制局外人", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "限制验证项目")
	anon := env.newClient(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, fmt.Sprintf("/api/projects/%d/brief", projectID)},
		{http.MethodPut, fmt.Sprintf("/api/projects/%d/brief", projectID)},
		{http.MethodGet, fmt.Sprintf("/api/projects/%d/messages", projectID)},
		{http.MethodPost, fmt.Sprintf("/api/projects/%d/messages", projectID)},
		{http.MethodGet, fmt.Sprintf("/api/projects/%d/agent-runs", projectID)},
	} {
		requireError(t, anon.request(tc.method, tc.path, nil, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
		requireError(t, outsider.request(tc.method, tc.path, nil, outsider.csrf), http.StatusNotFound, "PROJECT_NOT_FOUND")
	}
	for _, body := range []string{"", "   ", strings.Repeat("长", 2001)} {
		resp := postMessageRequest(owner, projectID, body, owner.csrf)
		payload := requireError(t, resp, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if mapField(t, payload, "fields")["body"] == nil {
			t.Fatalf("message length error should identify body field: %s", resp.Raw)
		}
	}
	if got := messageMaps(t, listMessagesRequest(owner, projectID)); len(got) != 0 {
		t.Fatalf("invalid messages must not be stored: %v", got)
	}
	for _, limit := range []int{0, 51} {
		requireError(t, listRunsRequest(owner, projectID, limit), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/agent-runs?limit=abc", projectID), nil, ""),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	resp := listRunsRequest(owner, projectID, 10)
	requireStatus(t, resp, http.StatusOK)
	if len(listField(t, responseData(t, resp), "runs")) != 0 {
		t.Fatalf("new project should have empty runs array: %s", resp.Raw)
	}
}
