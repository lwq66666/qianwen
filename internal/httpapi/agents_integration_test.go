package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tongzhou.local/app/internal/agent"
	"tongzhou.local/app/internal/store"
)

func agentPlanItemPayload(key, title, agentKey string, dependsOn []string) map[string]any {
	item := taskPlanItemPayload(key, title, nil, nil, dependsOn)
	item["assigneeAgentKey"] = agentKey
	return item
}

func listDocumentsForTest(t *testing.T, client *apiClient, projectID int64) []map[string]any {
	t.Helper()
	resp := listDocumentsRequest(client, projectID)
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "documents")
	docs := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		docs = append(docs, item.(map[string]any))
	}
	return docs
}

func docForTask(t *testing.T, docs []map[string]any, taskIDValue int64) map[string]any {
	t.Helper()
	for _, doc := range docs {
		if int64(doc["taskId"].(float64)) == taskIDValue {
			return doc
		}
	}
	t.Fatalf("document for task %d not found in %v", taskIDValue, docs)
	return nil
}

func TestAgentTasksAutoDispatchReviewAndRetry(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("team_owner", "team_owner@example.com", "协作负责人", "Study2026!")
	member.register("team_member", "team_member@example.com", "协作成员", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "多 Agent 协作项目")
	addMemberForTaskTest(t, owner, projectID, "team_member")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成一份人工智能行业调研报告", "一份 3000 字的调研报告终稿", "行业现状、技术趋势、风险挑战", "两周内完成", nil), owner.csrf), http.StatusOK)

	// 先验证非法 Agent 分配与“人类 + Agent”冲突会被校验。
	bad := []map[string]any{
		agentPlanItemPayload("bad_agent", "不存在的 Agent 任务", "unknown_agent", nil),
	}
	requireError(t, savePlanRequest(owner, projectID, bad, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	conflict := agentPlanItemPayload("conflict", "同时分配给人和 Agent", store.ResearchAgentKey, nil)
	conflict["assigneeUserId"] = member.user["id"]
	requireError(t, savePlanRequest(owner, projectID, []map[string]any{conflict}, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	items := []map[string]any{
		agentPlanItemPayload("agent_1", "搜集行业现状素材", store.ResearchAgentKey, nil),
		agentPlanItemPayload("agent_2", "搜集技术趋势与风险素材", store.ResearchAgentKey, nil),
		agentPlanItemPayload("agent_3", "撰写调研报告草稿", store.WritingAgentKey, []string{"agent_1", "agent_2"}),
		agentPlanItemPayload("agent_4", "校对并生成终稿", store.WritingAgentKey, []string{"agent_3"}),
	}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	initial := tasksByTitle(t, fetchTasks(t, owner, projectID))
	if initial["搜集行业现状素材"]["assigneeAgentKey"] != store.ResearchAgentKey || initial["搜集行业现状素材"]["assigneeUserId"] != nil {
		t.Fatalf("task should carry agent assignee and no human assignee: %v", initial["搜集行业现状素材"])
	}
	if containsString(taskActions(initial["搜集行业现状素材"]), "start") {
		t.Fatalf("human must not see start action for agent task: %v", taskActions(initial["搜集行业现状素材"]))
	}
	requireError(t, taskActionRequest(owner, taskID(t, initial["搜集行业现状素材"]), "start", owner.csrf, nil),
		http.StatusForbidden, "NOT_TASK_ASSIGNEE")
	if got := listDocumentsForTest(t, owner, projectID); len(got) != 0 {
		t.Fatalf("no documents before worker runs: %v", got)
	}

	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	ctx := context.Background()
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick: %v", err)
	}

	// 两个无依赖的调研任务自动开始并提交 pending 修订；下游仍被阻塞。
	afterFirstTick := tasksByTitle(t, fetchTasks(t, owner, projectID))
	for _, title := range []string{"搜集行业现状素材", "搜集技术趋势与风险素材"} {
		task := afterFirstTick[title]
		requireTaskStatus(t, task, "in_review")
		if task["documentId"] == nil || task["latestRevisionStatus"] != "pending" || task["latestRevisionNo"] != float64(1) {
			t.Fatalf("research task should have pending revision after Tick: %v", task)
		}
		if !containsString(taskActions(task), "review") || containsString(taskActions(task), "approve") {
			t.Fatalf("agent-document task should expose review action only: %v", taskActions(task))
		}
	}
	for _, title := range []string{"撰写调研报告草稿", "校对并生成终稿"} {
		task := afterFirstTick[title]
		requireTaskStatus(t, task, "todo")
		if task["isBlocked"] != true || containsString(taskActions(task), "start") {
			t.Fatalf("downstream agent task must remain blocked and not human-startable: %v", task)
		}
	}

	docs := listDocumentsForTest(t, owner, projectID)
	if len(docs) != 2 {
		t.Fatalf("expected 2 research documents, got %d", len(docs))
	}
	for _, doc := range docs {
		revisions := documentRevisions(t, doc)
		if len(revisions) != 1 || revisions[0]["authorKind"] != "agent" || revisions[0]["authorName"] != store.ResearchAgentName ||
			revisions[0]["authorAgentKey"] != store.ResearchAgentKey || revisions[0]["status"] != "pending" {
			t.Fatalf("unexpected research revision: %v", revisions)
		}
		if !strings.Contains(revisions[0]["content"].(string), "Mock") {
			t.Fatalf("mock research output should be identifiable: %v", revisions[0]["content"])
		}
	}
	messages := messageMaps(t, listMessagesRequest(owner, projectID))
	if len(messages) != 2 || messages[0]["authorKind"] != "agent" || messages[0]["agentKey"] != store.ResearchAgentKey ||
		messages[0]["authorName"] != store.ResearchAgentName || messages[0]["body"].(string) == "" {
		t.Fatalf("research agents should post submissions to discussion: %v", messages)
	}
	runs := runMaps(t, listRunsRequest(owner, projectID, 20))
	if len(runs) != 2 {
		t.Fatalf("expected 2 research runs, got %d", len(runs))
	}
	for _, run := range runs {
		if run["agentKey"] != store.ResearchAgentKey || run["agentName"] != store.ResearchAgentName || run["status"] != "succeeded" ||
			run["taskId"] == nil || run["triggeredByName"] != "系统调度" || run["triggeredByUserId"] != nil {
			t.Fatalf("unexpected task run DTO: %v", run)
		}
		if run["output"].(map[string]any)["simulated"] != true {
			t.Fatalf("mock task run output should be simulated: %v", run["output"])
		}
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 0 {
		t.Fatalf("pending agent revisions must not enter knowledge: %v", hits)
	}
	if logs := auditLogs(t, owner, projectID, 20); !auditHasAction(logs, "task.dispatched") {
		t.Fatalf("auto dispatch should write audit: %v", logs)
	}

	// 只批准任务 1：任务 3 仍被任务 2 的 pending 修订阻塞，不会提前派发。
	doc1 := docForTask(t, docs, taskID(t, afterFirstTick["搜集行业现状素材"]))
	rev1 := documentRevisions(t, doc1)[0]
	requireStatus(t, reviewRevisionRequest(owner, projectID, int64(doc1["id"].(float64)), int64(rev1["id"].(float64)), "approved", "素材可用。", owner.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after first approval: %v", err)
	}
	afterOne := tasksByTitle(t, fetchTasks(t, owner, projectID))
	requireTaskStatus(t, afterOne["搜集行业现状素材"], "done")
	requireTaskStatus(t, afterOne["撰写调研报告草稿"], "todo")
	if afterOne["撰写调研报告草稿"]["isBlocked"] != true {
		t.Fatalf("writing task must stay blocked until both research tasks are done: %v", afterOne["撰写调研报告草稿"])
	}

	// 批准任务 2：任务 3 自动解锁并被写作 Agent 领取，生成第 3 份 pending 文档。
	doc2 := docForTask(t, docs, taskID(t, afterFirstTick["搜集技术趋势与风险素材"]))
	rev2 := documentRevisions(t, doc2)[0]
	requireStatus(t, reviewRevisionRequest(member, projectID, int64(doc2["id"].(float64)), int64(rev2["id"].(float64)), "approved", "", member.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after unlock: %v", err)
	}
	afterSecond := tasksByTitle(t, fetchTasks(t, owner, projectID))
	requireTaskStatus(t, afterSecond["撰写调研报告草稿"], "in_review")
	doc3 := docForTask(t, listDocumentsForTest(t, owner, projectID), taskID(t, afterSecond["撰写调研报告草稿"]))
	rev3 := documentRevisions(t, doc3)[0]
	if rev3["authorKind"] != "agent" || rev3["authorAgentKey"] != store.WritingAgentKey || rev3["authorName"] != store.WritingAgentName {
		t.Fatalf("writing revision author mismatch: %v", rev3)
	}
	if !strings.Contains(rev3["content"].(string), "参考已批准材料") ||
		(!strings.Contains(rev3["content"].(string), "搜集行业现状素材") && !strings.Contains(rev3["content"].(string), "搜集技术趋势与风险素材")) {
		t.Fatalf("writing agent should have received approved knowledge as input: %v", rev3["content"])
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 2 {
		t.Fatalf("knowledge should contain exactly the two approved research revisions, got %v", hits)
	}
	if afterSecond["校对并生成终稿"]["isBlocked"] != true {
		t.Fatalf("final review task must remain blocked while draft is pending: %v", afterSecond["校对并生成终稿"])
	}

	// 退回 Agent 的修订：任务回到 in_progress，并自动排入一个重试运行；worker 处理后是同一文档的 v2。
	doc3ID := int64(doc3["id"].(float64))
	rev3ID := int64(rev3["id"].(float64))
	requireStatus(t, reviewRevisionRequest(owner, projectID, doc3ID, rev3ID, "rejected", "请压缩篇幅并回应风险挑战。", owner.csrf), http.StatusOK)
	rejectedTask := tasksByTitle(t, fetchTasks(t, owner, projectID))["撰写调研报告草稿"]
	requireTaskStatus(t, rejectedTask, "in_progress")
	if rejectedTask["lastReviewComment"] != "请压缩篇幅并回应风险挑战。" {
		t.Fatalf("rejection comment not shown on task: %v", rejectedTask)
	}
	retryRunsBefore := runMaps(t, listRunsRequest(owner, projectID, 20))
	queuedRetry := 0
	for _, run := range retryRunsBefore {
		if run["taskId"] != nil && int64(run["taskId"].(float64)) == taskID(t, rejectedTask) && run["status"] == "queued" {
			queuedRetry++
		}
	}
	if queuedRetry != 1 {
		t.Fatalf("rejecting an agent revision should enqueue exactly one retry run, got %d: %v", queuedRetry, retryRunsBefore)
	}
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after rejection: %v", err)
	}
	retriedTask := tasksByTitle(t, fetchTasks(t, owner, projectID))["撰写调研报告草稿"]
	requireTaskStatus(t, retriedTask, "in_review")
	doc3 = docForTask(t, listDocumentsForTest(t, owner, projectID), taskID(t, retriedTask))
	revs3 := documentRevisions(t, doc3)
	if len(revs3) != 2 || revs3[0]["revisionNo"] != float64(2) || revs3[0]["status"] != "pending" ||
		revs3[1]["status"] != "changes_requested" || revs3[0]["authorAgentKey"] != store.WritingAgentKey {
		t.Fatalf("retry should create revision v2 on same document: %v", revs3)
	}
	if !strings.Contains(revs3[0]["content"].(string), "压缩篇幅并回应风险挑战") || !strings.Contains(revs3[0]["content"].(string), "v2") {
		t.Fatalf("retry revision should respond to review feedback: %v", revs3[0]["content"])
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 2 {
		t.Fatalf("pending retry v2 must not replace or add to knowledge yet: %v", hits)
	}

	// 批准重试 v2：任务 3 done，任务 4 自动解锁并执行写作校对 Agent。
	requireStatus(t, reviewRevisionRequest(owner, projectID, doc3ID, int64(revs3[0]["id"].(float64)), "approved", "结构清楚，通过。", owner.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick for final task: %v", err)
	}
	afterThird := tasksByTitle(t, fetchTasks(t, owner, projectID))
	requireTaskStatus(t, afterThird["撰写调研报告草稿"], "done")
	requireTaskStatus(t, afterThird["校对并生成终稿"], "in_review")
	doc4 := docForTask(t, listDocumentsForTest(t, owner, projectID), taskID(t, afterThird["校对并生成终稿"]))
	rev4 := documentRevisions(t, doc4)[0]
	if rev4["authorAgentKey"] != store.WritingAgentKey || rev4["status"] != "pending" ||
		!strings.Contains(rev4["content"].(string), "终稿") {
		t.Fatalf("final proofreading task should get a pending final revision: %v", rev4)
	}
	requireStatus(t, reviewRevisionRequest(member, projectID, int64(doc4["id"].(float64)), int64(rev4["id"].(float64)), "approved", "终稿通过。", member.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after all done: %v", err)
	}
	finalTasks := fetchTasks(t, owner, projectID)
	for _, task := range finalTasks {
		requireTaskStatus(t, task, "done")
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 4 {
		t.Fatalf("expected 4 approved knowledge entries at the end, got %d: %v", len(hits), hits)
	}
	if got := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "人工智能行业调研报告", 20)); len(got) != 4 {
		t.Fatalf("title search should hit all approved revisions, got %d", len(got))
	}
	allLogs := auditLogs(t, owner, projectID, 50)
	for _, action := range []string{"task.dispatched", "revision.submitted", "revision.approved", "revision.rejected"} {
		if !auditHasAction(allLogs, action) {
			t.Fatalf("audit logs missing %s", action)
		}
	}
}

func TestAgentTaskCanceledBeforeDispatchDoesNotRun(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	owner.register("agent_cancel_owner", "agent_cancel_owner@example.com", "取消测试负责人", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "Agent 取消任务测试")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("目标", "交付物", "重点", "", nil), owner.csrf), http.StatusOK)
	items := []map[string]any{agentPlanItemPayload("will_cancel", "会被取消的调研任务", store.ResearchAgentKey, nil)}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	taskValue := fetchTasks(t, owner, projectID)[0]
	requireStatus(t, taskActionRequest(owner, taskID(t, taskValue), "cancel", owner.csrf, nil), http.StatusOK)
	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("worker.Tick: %v", err)
	}
	if got := fetchTasks(t, owner, projectID)[0]; got["status"] != "cancelled" || got["documentId"] != nil {
		t.Fatalf("cancelled task must not be dispatched: %v", got)
	}
	if runs := runMaps(t, listRunsRequest(owner, projectID, 10)); len(runs) != 0 {
		t.Fatalf("cancelled task must not create an agent run: %v", runs)
	}
}
