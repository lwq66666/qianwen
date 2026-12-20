package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"tongzhou.local/app/internal/agent"
	"tongzhou.local/app/internal/store"
)

func setAgentPausedRequest(client *apiClient, projectID int64, paused bool, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/agent-pause", projectID),
		map[string]any{"paused": paused}, csrf)
}

func cancelAgentRunRequest(client *apiClient, projectID, runID int64, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/agent-runs/%d/cancel", projectID, runID), nil, csrf)
}

func reassignTaskRequest(client *apiClient, projectID, taskIDValue int64, payload map[string]any, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/tasks/%d/reassign", projectID, taskIDValue), payload, csrf)
}

func retryAgentTaskRequest(client *apiClient, projectID, taskIDValue int64, csrf string) apiResponse {
	return client.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/tasks/%d/agent-retry", projectID, taskIDValue), nil, csrf)
}

func TestAgentPauseBlocksDispatchAndClaim(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	owner.register("pause_owner", "pause_owner@example.com", "暂停负责人", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "Agent 暂停测试")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成调研", "调研报告", "行业现状", "", nil), owner.csrf), http.StatusOK)
	items := []map[string]any{agentPlanItemPayload("pause_task_1", "调研行业现状", store.ResearchAgentKey, nil)}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	ctx := context.Background()

	requireError(t, setAgentPausedRequest(owner, projectID, true, ""), http.StatusForbidden, "CSRF_INVALID")
	resp := setAgentPausedRequest(owner, projectID, true, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["agentPaused"] != true {
		t.Fatalf("unexpected pause response: %s", resp.Raw)
	}
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick while paused: %v", err)
	}
	task := fetchTasks(t, owner, projectID)[0]
	requireTaskStatus(t, task, "todo")
	if task["documentId"] != nil {
		t.Fatalf("paused project must not dispatch tasks: %v", task)
	}
	if runs := runMaps(t, listRunsRequest(owner, projectID, 10)); len(runs) != 0 {
		t.Fatalf("paused project must not create task runs: %v", runs)
	}

	requireStatus(t, setAgentPausedRequest(owner, projectID, false, owner.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after resume: %v", err)
	}
	requireTaskStatus(t, fetchTasks(t, owner, projectID)[0], "in_review")
	if runs := runMaps(t, listRunsRequest(owner, projectID, 10)); len(runs) != 1 || runs[0]["status"] != "succeeded" {
		t.Fatalf("resumed project should dispatch and complete task: %v", runs)
	}

	// 暂停同样阻止认领已经 queued 的运行：用独立项目验证项目经理运行。
	otherProject := createProjectForTaskTest(t, owner, "暂停排队运行")
	requireStatus(t, putBriefRequest(owner, otherProject, briefPayload("完成调研", "", "", "", nil), owner.csrf), http.StatusOK)
	resp = postMessageRequest(owner, otherProject, "@项目经理 Agent 帮我拆解", owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	run := mapField(t, responseData(t, resp), "run")
	runID := int64(run["id"].(float64))
	requireStatus(t, setAgentPausedRequest(owner, otherProject, true, owner.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick paused queued PM run: %v", err)
	}
	runs := runMaps(t, listRunsRequest(owner, otherProject, 10))
	if len(runs) != 1 || int64(runs[0]["id"].(float64)) != runID || runs[0]["status"] != "queued" {
		t.Fatalf("queued PM run should stay queued while paused: %v", runs)
	}
	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", otherProject), nil, ""),
		http.StatusNotFound, "PLAN_NOT_FOUND")
	requireStatus(t, setAgentPausedRequest(owner, otherProject, false, owner.csrf), http.StatusOK)
	if err := worker.Tick(ctx); err != nil {
		t.Fatalf("worker.Tick after resume queued PM run: %v", err)
	}
	runs = runMaps(t, listRunsRequest(owner, otherProject, 10))
	if runs[0]["status"] != "succeeded" {
		t.Fatalf("queued PM run should process after resume: %v", runs[0])
	}
}

func TestAgentCancelQueuedThenRetry(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("retry_owner", "retry_owner@example.com", "重试负责人", "Study2026!")
	member.register("retry_member", "retry_member@example.com", "重试成员", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "Agent 重试测试")
	addMemberForTaskTest(t, owner, projectID, "retry_member")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成调研", "调研报告", "行业现状", "", nil), owner.csrf), http.StatusOK)
	items := []map[string]any{agentPlanItemPayload("retry_task_1", "调研技术趋势", store.ResearchAgentKey, nil)}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	task := fetchTasks(t, owner, projectID)[0]
	taskIDValue := taskID(t, task)

	appStore := store.New(testDB)
	if n, err := appStore.DispatchReadyAgentTasks(context.Background(), time.Now().UTC()); err != nil || n != 1 {
		t.Fatalf("DispatchReadyAgentTasks = %d, %v; want 1", n, err)
	}
	runs := runMaps(t, listRunsRequest(owner, projectID, 10))
	if len(runs) != 1 || runs[0]["status"] != "queued" || runs[0]["taskId"] == nil {
		t.Fatalf("task run should be queued: %v", runs)
	}
	runID := int64(runs[0]["id"].(float64))
	requireError(t, cancelAgentRunRequest(owner, projectID, runID, ""), http.StatusForbidden, "CSRF_INVALID")
	resp := cancelAgentRunRequest(member, projectID, runID, member.csrf)
	requireStatus(t, resp, http.StatusOK)
	cancelled := mapField(t, responseData(t, resp), "run")
	if cancelled["status"] != "cancelled" || cancelled["finishedAt"] == nil || cancelled["cancelRequestedAt"] == nil {
		t.Fatalf("queued run should be cancelled immediately: %s", resp.Raw)
	}
	if got := fetchTasks(t, owner, projectID)[0]; got["status"] != "in_progress" || got["documentId"] != nil {
		t.Fatalf("cancelled queued run should leave task in_progress without a document: %v", got)
	}
	requireStatus(t, cancelAgentRunRequest(member, projectID, runID, member.csrf), http.StatusOK)
	// 上一行已取消的运行重复取消仍是幂等的；下面验证终态的运行不会变成 failed。
	worker := agent.NewWorker(appStore, agent.MockProjectManager{})
	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("worker.Tick after cancel: %v", err)
	}
	if got := fetchTasks(t, owner, projectID)[0]; got["status"] != "in_progress" {
		t.Fatalf("cancelled task must wait for explicit retry or reassign: %v", got)
	}

	resp = retryAgentTaskRequest(owner, projectID, taskIDValue, owner.csrf)
	requireStatus(t, resp, http.StatusAccepted)
	newRunID := int64(responseData(t, resp)["runId"].(float64))
	if newRunID == runID {
		t.Fatalf("retry should create a new run")
	}
	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("worker.Tick after retry: %v", err)
	}
	if got := fetchTasks(t, owner, projectID)[0]; got["status"] != "in_review" || got["documentId"] == nil {
		t.Fatalf("retry run should submit a pending revision: %v", got)
	}
	if got := runMaps(t, listRunsRequest(owner, projectID, 10)); len(got) != 2 || got[0]["status"] != "succeeded" || got[0]["id"] != float64(newRunID) {
		t.Fatalf("unexpected runs after retry: %v", got)
	}
}

func TestAgentRunningCancelDiscardsResult(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	owner.register("running_cancel_owner", "running_cancel_owner@example.com", "运行取消负责人", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "运行中取消")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成调研", "报告", "", "", nil), owner.csrf), http.StatusOK)
	resp := postMessageRequest(owner, projectID, "@项目经理 Agent 帮我拆解", owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	run := mapField(t, responseData(t, resp), "run")
	runID := int64(run["id"].(float64))

	appStore := store.New(testDB)
	claimed, err := appStore.ClaimNextAgentRun(context.Background(), time.Now().UTC())
	if err != nil || claimed == nil || claimed.ID != runID {
		t.Fatalf("ClaimNextAgentRun = %+v, %v", claimed, err)
	}
	resp = cancelAgentRunRequest(owner, projectID, runID, owner.csrf)
	requireStatus(t, resp, http.StatusOK)
	run = mapField(t, responseData(t, resp), "run")
	if run["status"] != "running" || run["cancelRequestedAt"] == nil {
		t.Fatalf("running cancel should set cancelRequestedAt and wait: %s", resp.Raw)
	}
	requireStatus(t, cancelAgentRunRequest(owner, projectID, runID, owner.csrf), http.StatusOK)
	// 运行中的请求稍后返回，Complete 必须因为取消请求而丢弃结果。
	err = appStore.CompleteProjectManagerRun(context.Background(), claimed, []store.PlanItemInput{{
		ClientKey: "pm_1", Title: "不应保存", Description: "取消后的结果", DependsOn: []string{},
	}}, "不应出现", `{"simulated":false}`, time.Now().UTC())
	if !errors.Is(err, store.ErrAgentRunCancelled) {
		t.Fatalf("CompleteProjectManagerRun err = %v; want ErrAgentRunCancelled", err)
	}
	if err := appStore.FinishCancelledAgentRun(context.Background(), runID, "运行已取消。", time.Now().UTC()); err != nil {
		t.Fatalf("FinishCancelledAgentRun: %v", err)
	}
	runs := runMaps(t, listRunsRequest(owner, projectID, 10))
	if runs[0]["status"] != "cancelled" || runs[0]["finishedAt"] == nil {
		t.Fatalf("run should be cancelled after discarding result: %v", runs[0])
	}
	requireError(t, owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d/task-plan", projectID), nil, ""),
		http.StatusNotFound, "PLAN_NOT_FOUND")
	if hits := messageMaps(t, listMessagesRequest(owner, projectID)); len(hits) != 2 || hits[1]["authorKind"] != "agent" {
		t.Fatalf("cancel should leave one concise agent message: %v", hits)
	}
}

func TestReassignTodoTaskAndValidation(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	owner.register("reassign_owner", "reassign_owner@example.com", "改派负责人", "Study2026!")
	member.register("reassign_member", "reassign_member@example.com", "改派成员", "Study2026!")
	projectID := createProjectForTaskTest(t, owner, "改派验证项目")
	memberID := addMemberForTaskTest(t, owner, projectID, "reassign_member")
	requireStatus(t, putBriefRequest(owner, projectID, briefPayload("完成调研", "报告", "", "", nil), owner.csrf), http.StatusOK)
	items := []map[string]any{taskPlanItemPayload("reassign_1", "可改派任务", memberID, nil, nil)}
	requireStatus(t, savePlanRequest(owner, projectID, items, owner.csrf), http.StatusOK)
	requireStatus(t, confirmPlanRequest(owner, projectID, owner.csrf), http.StatusOK)
	task := fetchTasks(t, owner, projectID)[0]
	taskIDValue := taskID(t, task)
	if !containsString(taskActions(task), "reassign") {
		t.Fatalf("todo task should expose reassign action: %v", taskActions(task))
	}
	requireError(t, reassignTaskRequest(owner, projectID, taskIDValue, map[string]any{}, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, reassignTaskRequest(owner, projectID, taskIDValue, map[string]any{"assigneeUserId": memberID, "assigneeAgentKey": store.ResearchAgentKey}, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, reassignTaskRequest(owner, projectID, taskIDValue, map[string]any{"assigneeAgentKey": "unknown"}, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, reassignTaskRequest(owner, projectID, taskIDValue, map[string]any{"assigneeUserId": 999999}, owner.csrf), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	requireError(t, reassignTaskRequest(env.newClient(t), projectID, taskIDValue, map[string]any{"assigneeAgentKey": store.ResearchAgentKey}, ""), http.StatusUnauthorized, "AUTH_REQUIRED")

	resp := reassignTaskRequest(member, projectID, taskIDValue, map[string]any{"assigneeAgentKey": store.ResearchAgentKey}, member.csrf)
	requireStatus(t, resp, http.StatusOK)
	updated := responseData(t, resp)
	if updated["assigneeAgentKey"] != store.ResearchAgentKey || updated["assigneeUserId"] != nil {
		t.Fatalf("reassign did not update assignee: %s", resp.Raw)
	}
	worker := agent.NewWorker(store.New(testDB), agent.MockProjectManager{})
	if err := worker.Tick(context.Background()); err != nil {
		t.Fatalf("worker.Tick after reassign: %v", err)
	}
	after := fetchTasks(t, owner, projectID)[0]
	requireTaskStatus(t, after, "in_review")
	if after["assigneeAgentKey"] != store.ResearchAgentKey || after["documentId"] == nil {
		t.Fatalf("reassigned agent task should run and produce document: %v", after)
	}
	// 已经开始的任务不能改派。
	requireError(t, reassignTaskRequest(owner, projectID, taskIDValue, map[string]any{"assigneeUserId": memberID}, owner.csrf), http.StatusConflict, "INVALID_TASK_STATE")
}
