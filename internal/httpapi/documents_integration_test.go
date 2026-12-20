package httpapi_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func listDocumentsRequest(client *apiClient, projectID int64) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/documents", projectID), nil, "")
}

func createDocumentRequest(client *apiClient, projectID, taskID int64, title, content, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/documents", projectID),
		map[string]any{"taskId": taskID, "title": title, "content": content}, csrf)
}

func addRevisionRequest(client *apiClient, projectID, documentID int64, content, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/documents/%d/revisions", projectID, documentID),
		map[string]any{"content": content}, csrf)
}

func reviewRevisionRequest(client *apiClient, projectID, documentID, revisionID int64, decision, comment, csrf string) apiResponse {
	action := decision
	if action == "approved" {
		action = "approve"
	} else if action == "rejected" {
		action = "reject"
	}
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/documents/%d/revisions/%d/%s", projectID, documentID, revisionID, action),
		map[string]any{"comment": comment}, csrf)
}

func searchKnowledgeRequest(client *apiClient, projectID int64, query string, limit int) apiResponse {
	return client.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/knowledge?q=%s&limit=%d", projectID, url.QueryEscape(query), limit), nil, "")
}

func documentFromResponse(t *testing.T, resp apiResponse) map[string]any {
	t.Helper()
	data := responseData(t, resp)
	return data
}

func documentRevisions(t *testing.T, doc map[string]any) []map[string]any {
	t.Helper()
	raw, _ := doc["revisions"].([]any)
	result := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		result = append(result, item.(map[string]any))
	}
	return result
}

func knowledgeHits(t *testing.T, resp apiResponse) []map[string]any {
	t.Helper()
	requireStatus(t, resp, http.StatusOK)
	raw := listField(t, responseData(t, resp), "hits")
	hits := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		hits = append(hits, item.(map[string]any))
	}
	return hits
}

func TestDocumentRevisionReviewAndKnowledgeGate(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("doc_owner", "doc_owner@example.com", "文档负责人", "Study2026!")
	member.register("doc_member", "doc_member@example.com", "文档撰写人", "Study2026!")
	outsider.register("doc_outsider", "doc_outsider@example.com", "文档局外人", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "文档审核项目")
	memberID := addMemberForTaskTest(t, owner, projectID, "doc_member")

	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成一份调研报告", "报告终稿", "行业现状", "引用需可追溯", nil), owner.csrf), http.StatusOK)
	items := []map[string]any{
		taskPlanItemPayload("doc_task_1", "撰写调研报告草稿", memberID, nil, nil),
	}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	resp := confirmPlanRequest(owner, projectID, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	task := fetchTasks(t, owner, projectID)[0]
	taskIDValue := taskID(t, task)
	requireTaskStatus(t, task, "todo")

	// 初始空文档列表、权限与鉴权。
	requireStatus(t, listDocumentsRequest(owner, projectID), http.StatusOK)
	if got := listField(t, responseData(t, listDocumentsRequest(owner, projectID)), "documents"); len(got) != 0 {
		t.Fatalf("new project should have no documents: %v", got)
	}
	requireError(t, listDocumentsRequest(outsider, projectID), http.StatusNotFound, "PROJECT_NOT_FOUND")
	requireError(t, listDocumentsRequest(env.newClient(t), projectID), http.StatusUnauthorized, "AUTH_REQUIRED")
	requireError(t, createDocumentRequest(owner, projectID, taskIDValue, "草稿", "正文", ""), http.StatusForbidden, "CSRF_INVALID")

	// 任务还没开始，不能提交修订；负责人开始后进行中任务才可创建文档。
	requireError(t, createDocumentRequest(member, projectID, taskIDValue, "草稿", "正文", member.csrf), http.StatusConflict, "INVALID_DOCUMENT_STATE")
	requireStatus(t, taskActionRequest(member, taskIDValue, "start", member.csrf, nil), http.StatusOK)
	requireError(t, createDocumentRequest(owner, projectID, taskIDValue, "草稿", "正文", owner.csrf), http.StatusForbidden, "NOT_TASK_ASSIGNEE")
	requireError(t, createDocumentRequest(member, projectID, taskIDValue, "", "正文", member.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, createDocumentRequest(member, projectID, taskIDValue, "草稿", "   ", member.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, createDocumentRequest(member, projectID, taskIDValue, "草稿", strings.Repeat("长", 8001), member.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, createDocumentRequest(member, projectID, 999999, "草稿", "正文", member.csrf), http.StatusNotFound, "TASK_NOT_FOUND")
	requireError(t, createDocumentRequest(outsider, projectID, taskIDValue, "草稿", "正文", outsider.csrf), http.StatusNotFound, "PROJECT_NOT_FOUND")

	// v1 pending，任务进入 in_review；有文档后旧的直接 approve/reject 被禁止。
	resp = createDocumentRequest(member, projectID, taskIDValue, "调研报告草稿", "旧版本：不应进入知识库的草稿内容。", member.csrf)
	requireStatus(t, resp, http.StatusCreated)
	doc := documentFromResponse(t, resp)
	documentID := int64(doc["id"].(float64))
	if doc["title"] != "调研报告草稿" || doc["taskId"] != float64(taskIDValue) || doc["createdByName"] != "文档撰写人" {
		t.Fatalf("unexpected document DTO: %s", resp.Raw)
	}
	revisions := documentRevisions(t, doc)
	if len(revisions) != 1 || revisions[0]["revisionNo"] != float64(1) || revisions[0]["status"] != "pending" ||
		revisions[0]["authorKind"] != "human" || revisions[0]["authorName"] != "文档撰写人" {
		t.Fatalf("unexpected initial revision: %s", resp.Raw)
	}
	firstRevisionID := int64(revisions[0]["id"].(float64))

	task = fetchTasks(t, owner, projectID)[0]
	requireTaskStatus(t, task, "in_review")
	if task["documentId"] == nil || int64(task["documentId"].(float64)) != documentID ||
		task["latestRevisionId"] == nil || int64(task["latestRevisionId"].(float64)) != firstRevisionID ||
		task["latestRevisionStatus"] != "pending" || task["latestRevisionNo"] != float64(1) {
		t.Fatalf("task DTO should expose document/revision metadata: %v", task)
	}
	if containsString(taskActions(task), "approve") || containsString(taskActions(task), "reject") || !containsString(taskActions(task), "review") {
		t.Fatalf("document task should use review action, not direct approve/reject: %v", taskActions(task))
	}
	requireError(t, taskActionRequest(owner, taskIDValue, "approve", owner.csrf, nil), http.StatusConflict, "TASK_HAS_DOCUMENT")
	requireError(t, taskActionRequest(owner, taskIDValue, "reject", owner.csrf, map[string]any{"comment": "绕过"}), http.StatusConflict, "TASK_HAS_DOCUMENT")
	requireError(t, taskActionRequest(owner, taskIDValue, "submit", owner.csrf, nil), http.StatusConflict, "TASK_HAS_DOCUMENT")
	requireError(t, createDocumentRequest(member, projectID, taskIDValue, "另一份", "正文", member.csrf), http.StatusConflict, "DOCUMENT_EXISTS")

	// 审核前知识库必须为空（即使 query 为空）。
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 0 {
		t.Fatalf("pending revision leaked into knowledge: %v", hits)
	}
	requireError(t, searchKnowledgeRequest(owner, projectID, strings.Repeat("长", 101), 20), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, searchKnowledgeRequest(owner, projectID, "", 0), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, searchKnowledgeRequest(outsider, projectID, "", 20), http.StatusNotFound, "PROJECT_NOT_FOUND")

	// 退回必须带意见；退回后任务 in_progress、修订 changes_requested，可重新提交 v2。
	requireError(t, reviewRevisionRequest(owner, projectID, documentID, firstRevisionID, "reject", "   ", owner.csrf),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	resp = reviewRevisionRequest(owner, projectID, documentID, firstRevisionID, "reject", "请补充数据来源和关键案例。", owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	doc = documentFromResponse(t, resp)
	revisions = documentRevisions(t, doc)
	if revisions[0]["status"] != "changes_requested" || revisions[0]["reviewComment"] != "请补充数据来源和关键案例。" ||
		revisions[0]["reviewedByName"] != "文档负责人" || revisions[0]["reviewedAt"] == nil {
		t.Fatalf("rejection did not update revision: %s", resp.Raw)
	}
	task = fetchTasks(t, member, projectID)[0]
	requireTaskStatus(t, task, "in_progress")
	if task["lastReviewComment"] != "请补充数据来源和关键案例。" || task["submittedAt"] != nil {
		t.Fatalf("rejection should flow back to task: %v", task)
	}
	if !containsString(taskActions(task), "revise") || containsString(taskActions(task), "submit") {
		t.Fatalf("member should get revise action on doc task: %v", taskActions(task))
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 0 {
		t.Fatalf("rejected revision leaked into knowledge: %v", hits)
	}
	requireError(t, reviewRevisionRequest(owner, projectID, documentID, firstRevisionID, "approve", "", owner.csrf),
		http.StatusConflict, "INVALID_REVISION_STATE")

	// 只有被驳回后的修订可以 AddRevision；新修订为 v2 pending。
	resp = addRevisionRequest(member, projectID, documentID, "修改版本：补充数据来源。", member.csrf)
	requireStatus(t, resp, http.StatusCreated)
	doc = documentFromResponse(t, resp)
	revisions = documentRevisions(t, doc)
	if len(revisions) != 2 || revisions[0]["revisionNo"] != float64(2) || revisions[0]["status"] != "pending" ||
		revisions[1]["status"] != "changes_requested" {
		t.Fatalf("unexpected revisions after resubmit: %s", resp.Raw)
	}
	secondRevisionID := int64(revisions[0]["id"].(float64))
	requireTaskStatus(t, fetchTasks(t, owner, projectID)[0], "in_review")
	requireError(t, addRevisionRequest(member, projectID, documentID, "再提交一次", member.csrf), http.StatusConflict, "INVALID_DOCUMENT_STATE")
	requireError(t, addRevisionRequest(member, projectID, documentID, "  ", member.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 0 {
		t.Fatalf("new pending revision leaked into knowledge: %v", hits)
	}

	// 批准 v2：任务 done，v2 出现在知识库；未被批准的旧内容与旧修订不得进入。
	resp = reviewRevisionRequest(member, projectID, documentID, secondRevisionID, "approve", "结构清楚，同意定稿。", member.csrf)
	requireStatus(t, resp, http.StatusOK)
	doc = documentFromResponse(t, resp)
	revisions = documentRevisions(t, doc)
	if revisions[0]["status"] != "approved" || revisions[0]["reviewedByName"] != "文档撰写人" ||
		revisions[0]["reviewedAt"] == nil || revisions[0]["reviewComment"] != "结构清楚，同意定稿。" {
		t.Fatalf("approval did not update revision: %s", resp.Raw)
	}
	task = fetchTasks(t, owner, projectID)[0]
	requireTaskStatus(t, task, "done")
	if task["completedAt"] == nil || task["lastReviewComment"] != nil || len(taskActions(task)) != 0 {
		t.Fatalf("approval should complete task and clear feedback: %v", task)
	}
	hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20))
	if len(hits) != 1 {
		t.Fatalf("expected exactly one approved knowledge hit, got %v", hits)
	}
	if int64(hits[0]["revisionId"].(float64)) != secondRevisionID || hits[0]["revisionNo"] != float64(2) ||
		hits[0]["approvedByName"] != "文档撰写人" || hits[0]["title"] != "调研报告草稿" ||
		!strings.Contains(hits[0]["snippet"].(string), "修改版本") {
		t.Fatalf("unexpected knowledge hit: %v", hits[0])
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "不应进入知识库", 20)); len(hits) != 0 {
		t.Fatalf("old changes_requested content must not be searchable: %v", hits)
	}
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "数据来源", 20)); len(hits) != 1 {
		t.Fatalf("approved content should be searchable: %v", hits)
	}
	requireError(t, addRevisionRequest(member, projectID, documentID, "定稿后追加", member.csrf), http.StatusConflict, "INVALID_DOCUMENT_STATE")

	// 审计记录应包含提交/退回/批准；审核与提交均在同一个项目动态中。
	logs := auditLogs(t, owner, projectID, 20)
	for _, action := range []string{"revision.submitted", "revision.rejected", "revision.approved"} {
		if !auditHasAction(logs, action) {
			t.Fatalf("audit logs missing %s: %v", action, logs)
		}
	}
}

func TestDocumentCancelBlocksReviewAndResubmit(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("cancel_owner", "cancel_owner@example.com", "取消负责人", "Study2026!")
	member.register("cancel_member", "cancel_member@example.com", "取消成员", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "文档取消失败路径")
	memberID := addMemberForTaskTest(t, owner, projectID, "cancel_member")

	items := []map[string]any{taskPlanItemPayload("cancel_task_1", "会被取消的文档任务", memberID, nil, nil)}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	task := fetchTasks(t, owner, projectID)[0]
	taskIDValue := taskID(t, task)
	requireStatus(t, taskActionRequest(member, taskIDValue, "start", member.csrf, nil), http.StatusOK)
	resp := createDocumentRequest(member, projectID, taskIDValue, "待取消文档", "这份修订不会被批准。", member.csrf)
	requireStatus(t, resp, http.StatusCreated)
	doc := documentFromResponse(t, resp)
	documentID := int64(doc["id"].(float64))
	revision := documentRevisions(t, doc)[0]
	revisionID := int64(revision["id"].(float64))

	// 取消 in_review 任务：pending 修订被标记为 changes_requested，任务终态不可再审。
	requireStatus(t, taskActionRequest(owner, taskIDValue, "cancel", owner.csrf, nil), http.StatusOK)
	requireStatus(t, listDocumentsRequest(owner, projectID), http.StatusOK)
	resp = listDocumentsRequest(owner, projectID)
	doc = documentFromResponse(t, resp)["documents"].([]any)[0].(map[string]any)
	revision = documentRevisions(t, doc)[0]
	if revision["status"] != "changes_requested" || !strings.Contains(revision["reviewComment"].(string), "任务已取消") {
		t.Fatalf("cancelled task's pending revision should be closed: %v", revision)
	}
	requireError(t, reviewRevisionRequest(owner, projectID, documentID, revisionID, "approve", "", owner.csrf),
		http.StatusConflict, "INVALID_REVISION_STATE")
	requireError(t, addRevisionRequest(member, projectID, documentID, "取消后尝试重提", member.csrf),
		http.StatusConflict, "INVALID_DOCUMENT_STATE")
	if hits := knowledgeHits(t, searchKnowledgeRequest(owner, projectID, "", 20)); len(hits) != 0 {
		t.Fatalf("cancelled revision must not enter knowledge: %v", hits)
	}
	requireTaskStatus(t, fetchTasks(t, owner, projectID)[0], "cancelled")
}
