package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"tongzhou.local/app/internal/store"
)

func (s *Server) taskByIDForProject(r *http.Request, projectID, taskIDValue int64) (bool, error) {
	tasks, err := s.store.ListTasks(r.Context(), projectID)
	if err != nil {
		return false, err
	}
	for _, task := range tasks {
		if task.ID == taskIDValue {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) handleSetAgentPaused(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	var input struct {
		Paused *bool `json:"paused"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Paused == nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请选择暂停或恢复 Agent 自动化。",
			map[string]string{"paused": "paused 必须为 true 或 false"})
		return
	}
	session := sessionFromContext(r.Context())
	if err := s.store.SetAgentPaused(r.Context(), projectID, session.User.ID, *input.Paused, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return
		}
		fail(w, "set agent pause", err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"agentPaused": *input.Paused})
}

func (s *Server) handleCancelAgentRun(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	runID, ok := parsePositiveID(r.PathValue("runId"))
	if !ok {
		writeError(w, http.StatusNotFound, "AGENT_RUN_NOT_FOUND", "这次 Agent 运行不存在。", nil)
		return
	}
	session := sessionFromContext(r.Context())
	run, err := s.store.CancelAgentRun(r.Context(), projectID, runID, session.User.ID, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "AGENT_RUN_NOT_FOUND", "这次 Agent 运行不存在。", nil)
		case errors.Is(err, store.ErrAgentRunTerminal):
			writeError(w, http.StatusConflict, "INVALID_AGENT_RUN_STATE", "这次运行已经结束，不能取消。", nil)
		default:
			fail(w, "cancel agent run", err)
		}
		return
	}
	writeData(w, http.StatusOK, map[string]any{"run": makeAgentRunDTO(*run)})
}

func (s *Server) handleReassignTask(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	taskIDValue, ok := parsePositiveID(r.PathValue("taskId"))
	if !ok {
		writeTaskNotFound(w)
		return
	}
	exists, err := s.taskByIDForProject(r, projectID, taskIDValue)
	if err != nil {
		fail(w, "lookup task for reassign", err)
		return
	}
	if !exists {
		writeTaskNotFound(w)
		return
	}
	var input struct {
		AssigneeUserID   *int64  `json:"assigneeUserId"`
		AssigneeAgentKey *string `json:"assigneeAgentKey"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if (input.AssigneeUserID == nil) == (input.AssigneeAgentKey == nil) {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请选择一位项目成员或一个内置 Agent 作为新负责人。",
			map[string]string{"assignee": "assigneeUserId 与 assigneeAgentKey 必须且只能提供一个"})
		return
	}
	if input.AssigneeAgentKey != nil {
		key := strings.TrimSpace(*input.AssigneeAgentKey)
		if !store.IsTaskAgentKey(key) {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请选择内置的调研 Agent 或写作校对 Agent。",
				map[string]string{"assigneeAgentKey": "不支持的 Agent"})
			return
		}
		input.AssigneeAgentKey = &key
	}
	if input.AssigneeUserID != nil {
		members, err := s.store.ListMembers(r.Context(), projectID)
		if err != nil {
			fail(w, "list members for reassign", err)
			return
		}
		found := false
		for _, member := range members {
			if member.UserID == *input.AssigneeUserID {
				found = true
				break
			}
		}
		if !found {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "新负责人必须是当前项目成员。",
				map[string]string{"assigneeUserId": "请选择当前项目成员"})
			return
		}
	}
	session := sessionFromContext(r.Context())
	updated, err := s.store.ReassignTask(r.Context(), taskIDValue, session.User.ID, input.AssigneeUserID, input.AssigneeAgentKey, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeTaskNotFound(w)
		case errors.Is(err, store.ErrInvalidTaskTransition):
			writeError(w, http.StatusConflict, "INVALID_TASK_STATE", "只有还没开始的任务可以改派；已开始的任务请取消后重建。", nil)
		case errors.Is(err, store.ErrAgentBusy):
			writeError(w, http.StatusConflict, "AGENT_BUSY", "这项任务正在被 Agent 处理，请先取消运行或等它结束。", nil)
		default:
			fail(w, "reassign task", err)
		}
		return
	}
	tasks, err := s.store.ListTasks(r.Context(), projectID)
	if err != nil {
		fail(w, "list tasks after reassign", err)
		return
	}
	for index, task := range tasks {
		if task.ID == updated.ID {
			writeData(w, http.StatusOK, makeTaskDTO(task, index+1, session.User.ID))
			return
		}
	}
	fail(w, "find reassigned task", errors.New("task missing after reassign"))
}

func (s *Server) handleRetryAgentTask(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	taskIDValue, ok := parsePositiveID(r.PathValue("taskId"))
	if !ok {
		writeTaskNotFound(w)
		return
	}
	exists, err := s.taskByIDForProject(r, projectID, taskIDValue)
	if err != nil {
		fail(w, "lookup task for agent retry", err)
		return
	}
	if !exists {
		writeTaskNotFound(w)
		return
	}
	session := sessionFromContext(r.Context())
	runID, err := s.store.RetryAgentTask(r.Context(), taskIDValue, session.User.ID, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeTaskNotFound(w)
		case errors.Is(err, store.ErrInvalidTaskTransition):
			writeError(w, http.StatusConflict, "INVALID_TASK_STATE", "只有已派发但当前没有活跃运行的 Agent 任务可以重试。", nil)
		case errors.Is(err, store.ErrAgentBusy):
			writeError(w, http.StatusConflict, "AGENT_BUSY", "这项任务已有活跃的 Agent 运行，请稍候。", nil)
		case errors.Is(err, store.ErrRevisionPending):
			writeError(w, http.StatusConflict, "REVISION_PENDING", "这项任务当前有待审核的修订，不能重复派发。", nil)
		case errors.Is(err, store.ErrDocumentState):
			writeError(w, http.StatusConflict, "INVALID_DOCUMENT_STATE", "这项任务的文档已经定稿或状态不允许重新派发。", nil)
		case errors.Is(err, store.ErrBriefRequired):
			writeError(w, http.StatusConflict, "BRIEF_REQUIRED", "项目还没有项目简报，补全后才能让 Agent 重试。", nil)
		default:
			fail(w, "retry agent task", err)
		}
		return
	}
	writeData(w, http.StatusAccepted, map[string]any{"taskId": taskIDValue, "runId": runID})
}
