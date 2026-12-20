package httpapi

import (
	"encoding/json"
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
	maxBriefRunes        = 500
	maxMessageRunes      = 2000
	defaultAgentRunLimit = 10
	maxAgentRunLimit     = 50
)

var pmMentionRE = regexp.MustCompile(`(?i)@项目经理\s*Agent`)

type briefInput struct {
	Goal         string  `json:"goal"`
	Deliverables string  `json:"deliverables"`
	FocusAreas   string  `json:"focusAreas"`
	Constraints  string  `json:"constraints"`
	DueDate      *string `json:"dueDate"`
}

type briefDTO struct {
	ID            int64     `json:"id"`
	ProjectID     int64     `json:"projectId"`
	Version       int       `json:"version"`
	Goal          string    `json:"goal"`
	Deliverables  string    `json:"deliverables"`
	FocusAreas    string    `json:"focusAreas"`
	Constraints   string    `json:"constraints"`
	DueDate       *string   `json:"dueDate"`
	CreatedBy     int64     `json:"createdBy"`
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
}

type messageDTO struct {
	ID           int64     `json:"id"`
	ProjectID    int64     `json:"projectId"`
	AuthorKind   string    `json:"authorKind"`
	AuthorUserID *int64    `json:"authorUserId"`
	AuthorName   string    `json:"authorName"`
	AgentKey     *string   `json:"agentKey"`
	AgentRunID   *int64    `json:"agentRunId"`
	Body         string    `json:"body"`
	CreatedAt    time.Time `json:"createdAt"`
}

type agentRunDTO struct {
	ID                int64           `json:"id"`
	ProjectID         int64           `json:"projectId"`
	TaskID            *int64          `json:"taskId"`
	AgentKey          string          `json:"agentKey"`
	AgentName         string          `json:"agentName"`
	Status            string          `json:"status"`
	TriggeredByUserID *int64          `json:"triggeredByUserId"`
	TriggeredByName   string          `json:"triggeredByName"`
	TriggerMessageID  *int64          `json:"triggerMessageId"`
	BriefRevisionID   *int64          `json:"briefRevisionId"`
	ErrorMessage      string          `json:"errorMessage,omitempty"`
	CancelRequestedAt *time.Time      `json:"cancelRequestedAt"`
	Output            json.RawMessage `json:"output,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	StartedAt         *time.Time      `json:"startedAt"`
	FinishedAt        *time.Time      `json:"finishedAt"`
}

func makeBriefDTO(brief store.ProjectBrief) briefDTO {
	return briefDTO{
		ID: brief.ID, ProjectID: brief.ProjectID, Version: brief.Version, Goal: brief.Goal,
		Deliverables: brief.Deliverables, FocusAreas: brief.FocusAreas, Constraints: brief.Constraints,
		DueDate: brief.DueDate, CreatedBy: brief.CreatedBy, CreatedByName: brief.CreatedByName,
		CreatedAt: brief.CreatedAt,
	}
}

func makeMessageDTO(message store.Message) messageDTO {
	return messageDTO{
		ID: message.ID, ProjectID: message.ProjectID, AuthorKind: message.AuthorKind,
		AuthorUserID: message.AuthorUserID, AuthorName: message.AuthorName,
		AgentKey: message.AgentKey, AgentRunID: message.AgentRunID,
		Body: message.Body, CreatedAt: message.CreatedAt,
	}
}

func agentNameFor(key string) string {
	return store.AgentDisplayName(key)
}

func makeAgentRunDTO(run store.AgentRun) agentRunDTO {
	dto := agentRunDTO{
		ID: run.ID, ProjectID: run.ProjectID, TaskID: run.TaskID, AgentKey: run.AgentKey, AgentName: agentNameFor(run.AgentKey),
		Status: run.Status, TriggeredByUserID: run.TriggeredByUserID, TriggeredByName: run.TriggeredByName,
		TriggerMessageID: run.TriggerMessageID, BriefRevisionID: run.BriefRevisionID,
		CancelRequestedAt: run.CancelRequestedAt,
		CreatedAt:         run.CreatedAt, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
	}
	if run.ErrorMessage != nil {
		dto.ErrorMessage = *run.ErrorMessage
	}
	if run.OutputJSON != nil && json.Valid([]byte(*run.OutputJSON)) {
		dto.Output = json.RawMessage(*run.OutputJSON)
	}
	return dto
}

func normalizeBriefInput(input briefInput) (store.BriefInput, map[string]string) {
	fields := make(map[string]string)
	goal := strings.TrimSpace(input.Goal)
	deliverables := strings.TrimSpace(input.Deliverables)
	focusAreas := strings.TrimSpace(input.FocusAreas)
	constraints := strings.TrimSpace(input.Constraints)
	if utf8.RuneCountInString(goal) < 1 || utf8.RuneCountInString(goal) > maxBriefRunes {
		fields["goal"] = "项目目标需要填写 1–500 个字符。"
	}
	if utf8.RuneCountInString(deliverables) > maxBriefRunes {
		fields["deliverables"] = "交付物说明最多 500 个字符。"
	}
	if utf8.RuneCountInString(focusAreas) > maxBriefRunes {
		fields["focusAreas"] = "重点范围说明最多 500 个字符。"
	}
	if utf8.RuneCountInString(constraints) > maxBriefRunes {
		fields["constraints"] = "约束条件说明最多 500 个字符。"
	}
	var dueDate *string
	if input.DueDate != nil {
		trimmed := strings.TrimSpace(*input.DueDate)
		if trimmed != "" {
			if _, err := time.Parse("2006-01-02", trimmed); err != nil {
				fields["dueDate"] = "截止日期格式应为 YYYY-MM-DD。"
			} else {
				dueDate = &trimmed
			}
		}
	}
	return store.BriefInput{
		Goal: goal, Deliverables: deliverables, FocusAreas: focusAreas, Constraints: constraints, DueDate: dueDate,
	}, fields
}

func (s *Server) handleGetBrief(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	brief, err := s.store.GetLatestBrief(r.Context(), projectID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "BRIEF_NOT_FOUND", "这个项目还没有项目简报。", nil)
			return
		}
		fail(w, "get project brief", err)
		return
	}
	writeData(w, http.StatusOK, makeBriefDTO(*brief))
}

func (s *Server) handleSaveBrief(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	var input briefInput
	if !decodeJSON(w, r, &input) {
		return
	}
	normalized, fields := normalizeBriefInput(input)
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查项目简报。", fields)
		return
	}
	session := sessionFromContext(r.Context())
	brief, err := s.store.SaveBriefRevision(r.Context(), projectID, session.User.ID, normalized, s.now())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return
		}
		fail(w, "save project brief", err)
		return
	}
	writeData(w, http.StatusOK, makeBriefDTO(*brief))
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	messages, err := s.store.ListMessages(r.Context(), projectID)
	if err != nil {
		fail(w, "list messages", err)
		return
	}
	items := make([]messageDTO, 0, len(messages))
	for _, message := range messages {
		items = append(items, makeMessageDTO(message))
	}
	writeData(w, http.StatusOK, map[string]any{"messages": items})
}

func (s *Server) handlePostMessage(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	var input struct {
		Body string `json:"body"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	body := strings.TrimSpace(input.Body)
	if n := utf8.RuneCountInString(body); n < 1 || n > maxMessageRunes {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "消息需要填写 1–2000 个字符。",
			map[string]string{"body": "消息需要填写 1–2000 个字符。"})
		return
	}
	session := sessionFromContext(r.Context())
	mentionsPM := pmMentionRE.MatchString(body)
	message, run, err := s.store.CreateHumanMessage(r.Context(), projectID, session.User.ID, body, mentionsPM, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrAgentBusy):
			writeError(w, http.StatusConflict, "AGENT_BUSY", "项目经理 Agent 正在处理上一条请求，请等它完成后再试。", nil)
		case errors.Is(err, store.ErrBriefRequired):
			writeError(w, http.StatusConflict, "BRIEF_REQUIRED", "还没有项目简报。请先填写目标、交付物与重点范围，再 @项目经理 Agent。", nil)
		case errors.Is(err, store.ErrPlanExists):
			writeError(w, http.StatusConflict, "PLAN_ALREADY_EXISTS", "项目已有任务方案，项目经理 Agent 不会覆盖现有内容；请在【任务方案】中查看或新建项目。", nil)
		case errors.Is(err, store.ErrNotFound):
			writeProjectNotFound(w)
		default:
			fail(w, "create message", err)
		}
		return
	}
	data := map[string]any{"message": makeMessageDTO(*message), "run": nil}
	if run != nil {
		data["run"] = makeAgentRunDTO(*run)
	}
	writeData(w, http.StatusCreated, data)
}

func (s *Server) handleListAgentRuns(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	limit := defaultAgentRunLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxAgentRunLimit {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "limit 需为 1–50 的整数。",
				map[string]string{"limit": "limit 需为 1–50 的整数"})
			return
		}
		limit = parsed
	}
	runs, err := s.store.ListAgentRuns(r.Context(), projectID, limit)
	if err != nil {
		fail(w, "list agent runs", err)
		return
	}
	items := make([]agentRunDTO, 0, len(runs))
	for _, run := range runs {
		items = append(items, makeAgentRunDTO(run))
	}
	writeData(w, http.StatusOK, map[string]any{"runs": items})
}
