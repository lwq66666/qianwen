package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tongzhou.local/app/internal/store"
)

const (
	maxDocumentTitleRunes   = 160
	maxDocumentContentRunes = 8000
	maxKnowledgeQueryRunes  = 100
	defaultKnowledgeLimit   = 20
	maxKnowledgeLimit       = 50
)

type documentRevisionDTO struct {
	ID               int64      `json:"id"`
	DocumentID       int64      `json:"documentId"`
	RevisionNo       int        `json:"revisionNo"`
	Content          string     `json:"content"`
	Status           string     `json:"status"`
	AuthorKind       string     `json:"authorKind"`
	AuthorUserID     *int64     `json:"authorUserId"`
	AuthorAgentKey   *string    `json:"authorAgentKey"`
	AuthorName       string     `json:"authorName"`
	CreatedAt        time.Time  `json:"createdAt"`
	ReviewedByUserID *int64     `json:"reviewedByUserId"`
	ReviewedByName   string     `json:"reviewedByName"`
	ReviewedAt       *time.Time `json:"reviewedAt"`
	ReviewComment    string     `json:"reviewComment"`
}

type documentDTO struct {
	ID              int64                 `json:"id"`
	ProjectID       int64                 `json:"projectId"`
	TaskID          int64                 `json:"taskId"`
	Title           string                `json:"title"`
	CreatedByUserID *int64                `json:"createdByUserId"`
	CreatedByName   string                `json:"createdByName"`
	CreatedAt       time.Time             `json:"createdAt"`
	UpdatedAt       time.Time             `json:"updatedAt"`
	Revisions       []documentRevisionDTO `json:"revisions"`
}

type knowledgeHitDTO struct {
	DocumentID     int64      `json:"documentId"`
	RevisionID     int64      `json:"revisionId"`
	TaskID         int64      `json:"taskId"`
	Title          string     `json:"title"`
	RevisionNo     int        `json:"revisionNo"`
	AuthorName     string     `json:"authorName"`
	ApprovedByName string     `json:"approvedByName"`
	ApprovedAt     *time.Time `json:"approvedAt"`
	Snippet        string     `json:"snippet"`
}

func makeDocumentDTO(document store.Document) documentDTO {
	revisions := make([]documentRevisionDTO, 0, len(document.Revisions))
	for _, revision := range document.Revisions {
		revisions = append(revisions, documentRevisionDTO{
			ID: revision.ID, DocumentID: revision.DocumentID, RevisionNo: revision.RevisionNo,
			Content: revision.Content, Status: revision.Status, AuthorKind: revision.AuthorKind,
			AuthorUserID: revision.AuthorUserID, AuthorAgentKey: revision.AuthorAgentKey,
			AuthorName: revision.AuthorName, CreatedAt: revision.CreatedAt,
			ReviewedByUserID: revision.ReviewedByUserID, ReviewedByName: revision.ReviewedByName,
			ReviewedAt: revision.ReviewedAt, ReviewComment: revision.ReviewComment,
		})
	}
	return documentDTO{
		ID: document.ID, ProjectID: document.ProjectID, TaskID: document.TaskID, Title: document.Title,
		CreatedByUserID: document.CreatedByUserID, CreatedByName: document.CreatedByName,
		CreatedAt: document.CreatedAt, UpdatedAt: document.UpdatedAt, Revisions: revisions,
	}
}

func makeDocumentDTOs(documents []store.Document) []documentDTO {
	result := make([]documentDTO, 0, len(documents))
	for _, document := range documents {
		result = append(result, makeDocumentDTO(document))
	}
	return result
}

func validateDocumentContent(raw string) (string, string) {
	content := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(content)
	if n < 1 || n > maxDocumentContentRunes {
		return "", "修订正文需要填写 1–8000 个字符。"
	}
	return content, ""
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	documents, err := s.store.ListDocuments(r.Context(), projectID)
	if err != nil {
		fail(w, "list documents", err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"documents": makeDocumentDTOs(documents)})
}

func (s *Server) handleCreateDocument(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	var input struct {
		TaskID  int64  `json:"taskId"`
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	title := strings.Join(strings.Fields(input.Title), " ")
	fields := make(map[string]string)
	if utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > maxDocumentTitleRunes {
		fields["title"] = "文档标题需要填写 1–160 个字符。"
	}
	content, contentErr := validateDocumentContent(input.Content)
	if contentErr != "" {
		fields["content"] = contentErr
	}
	if input.TaskID <= 0 {
		fields["taskId"] = "请选择要提交修订的任务。"
	}
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查修订内容。", fields)
		return
	}
	session := sessionFromContext(r.Context())
	document, err := s.store.CreateDocumentWithRevision(r.Context(), projectID, input.TaskID, session.User.ID, title, content, s.now())
	if err != nil {
		s.writeDocumentError(w, err, "create document")
		return
	}
	writeData(w, http.StatusCreated, makeDocumentDTO(*document))
}

func (s *Server) handleAddDocumentRevision(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	documentID, ok := parsePositiveID(r.PathValue("docId"))
	if !ok {
		writeError(w, http.StatusNotFound, "DOCUMENT_NOT_FOUND", "这份文档不存在。", nil)
		return
	}
	var input struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	content, contentErr := validateDocumentContent(input.Content)
	if contentErr != "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查修订内容。",
			map[string]string{"content": contentErr})
		return
	}
	session := sessionFromContext(r.Context())
	document, err := s.store.AddDocumentRevision(r.Context(), projectID, documentID, session.User.ID, content, s.now())
	if err != nil {
		s.writeDocumentError(w, err, "add document revision")
		return
	}
	writeData(w, http.StatusCreated, makeDocumentDTO(*document))
}

func decodeOptionalReviewComment(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.ContentLength == 0 {
		return "", true
	}
	var input struct {
		Comment string `json:"comment"`
	}
	if !decodeJSON(w, r, &input) {
		return "", false
	}
	comment := strings.TrimSpace(input.Comment)
	if utf8.RuneCountInString(comment) > 500 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "审核意见最多 500 个字符。",
			map[string]string{"comment": "审核意见最多 500 个字符"})
		return "", false
	}
	return comment, true
}

func (s *Server) handleApproveDocumentRevision(w http.ResponseWriter, r *http.Request) {
	s.handleDocumentReview(w, r, "approved")
}

func (s *Server) handleRejectDocumentRevision(w http.ResponseWriter, r *http.Request) {
	s.handleDocumentReview(w, r, "rejected")
}

func (s *Server) handleDocumentReview(w http.ResponseWriter, r *http.Request, decision string) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	documentID, ok := parsePositiveID(r.PathValue("docId"))
	if !ok {
		writeError(w, http.StatusNotFound, "DOCUMENT_NOT_FOUND", "这份文档不存在。", nil)
		return
	}
	revisionID, ok := parsePositiveID(r.PathValue("revisionId"))
	if !ok {
		writeError(w, http.StatusNotFound, "REVISION_NOT_FOUND", "这个修订版本不存在。", nil)
		return
	}
	comment, ok := decodeOptionalReviewComment(w, r)
	if !ok {
		return
	}
	if decision == "rejected" && comment == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请填写 1–500 个字符的退回意见。",
			map[string]string{"comment": "请填写 1–500 个字符的退回意见"})
		return
	}
	session := sessionFromContext(r.Context())
	document, err := s.store.ReviewDocumentRevision(r.Context(), projectID, documentID, revisionID, session.User.ID, decision, comment, s.now())
	if err != nil {
		s.writeDocumentError(w, err, "review document revision")
		return
	}
	writeData(w, http.StatusOK, makeDocumentDTO(*document))
}

func (s *Server) writeDocumentError(w http.ResponseWriter, err error, context string) {
	switch {
	case errors.Is(err, store.ErrDocumentNotFound):
		writeError(w, http.StatusNotFound, "DOCUMENT_NOT_FOUND", "这份文档不存在。", nil)
	case errors.Is(err, store.ErrRevisionNotFound):
		writeError(w, http.StatusNotFound, "REVISION_NOT_FOUND", "这个修订版本不存在。", nil)
	case errors.Is(err, store.ErrNotFound):
		writeTaskNotFound(w)
	case errors.Is(err, store.ErrTaskHasDocument):
		writeError(w, http.StatusConflict, "TASK_HAS_DOCUMENT", "这项任务有修订文档，请到【文档】提交修订或审核。", nil)
	case errors.Is(err, store.ErrDocumentExists):
		writeError(w, http.StatusConflict, "DOCUMENT_EXISTS", "这项任务已经有文档，请到【文档】修改或提交新修订。", nil)
	case errors.Is(err, store.ErrRevisionPending):
		writeError(w, http.StatusConflict, "REVISION_PENDING", "当前修订正在等待审核，不能重复提交。", nil)
	case errors.Is(err, store.ErrRevisionNotPending):
		writeError(w, http.StatusConflict, "INVALID_REVISION_STATE", "这个修订已经审核过，请刷新页面后再试。", nil)
	case errors.Is(err, store.ErrReviewCommentRequired):
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请填写 1–500 个字符的退回意见。",
			map[string]string{"comment": "请填写 1–500 个字符的退回意见"})
	case errors.Is(err, store.ErrDocumentState):
		writeError(w, http.StatusConflict, "INVALID_DOCUMENT_STATE", "当前任务或修订状态不允许这个操作，请刷新页面后再试。", nil)
	case errors.Is(err, store.ErrNotTaskAssignee):
		writeError(w, http.StatusForbidden, "NOT_TASK_ASSIGNEE", "只有这项任务的负责人可以提交修订。", nil)
	default:
		fail(w, context, err)
	}
}

func (s *Server) handleKnowledgeSearch(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parseProjectIDForTask(w, r)
	if !ok {
		return
	}
	if _, ok := s.loadProjectForMember(w, r, projectID); !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > maxKnowledgeQueryRunes {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "搜索词最多 100 个字符。",
			map[string]string{"q": "搜索词最多 100 个字符"})
		return
	}
	limit := defaultKnowledgeLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxKnowledgeLimit {
			writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "limit 需为 1–50 的整数。",
				map[string]string{"limit": "limit 需为 1–50 的整数"})
			return
		}
		limit = parsed
	}
	hits, err := s.store.SearchKnowledge(r.Context(), projectID, query, limit)
	if err != nil {
		fail(w, "search knowledge", err)
		return
	}
	result := make([]knowledgeHitDTO, 0, len(hits))
	for _, hit := range hits {
		result = append(result, knowledgeHitDTO{
			DocumentID: hit.DocumentID, RevisionID: hit.RevisionID, TaskID: hit.TaskID,
			Title: hit.Title, RevisionNo: hit.RevisionNo, AuthorName: hit.AuthorName,
			ApprovedByName: hit.ReviewedByName, ApprovedAt: hit.ReviewedAt,
			Snippet: knowledgeSnippet(hit.Content, query),
		})
	}
	writeData(w, http.StatusOK, map[string]any{"hits": result})
}

// knowledgeSnippet 只返回搜到的短摘录；完整正文仍由文档/修订接口按成员权限读取。
func knowledgeSnippet(content, query string) string {
	text := strings.Join(strings.Fields(content), " ")
	runes := []rune(text)
	const maxRunes = 180
	start := 0
	if query != "" {
		if idx := strings.Index(strings.ToLower(text), strings.ToLower(query)); idx >= 0 {
			prefix := []rune(text[:idx])
			start = len(prefix) - 45
			if start < 0 {
				start = 0
			}
		}
	}
	end := start + maxRunes
	if end >= len(runes) {
		return string(runes[start:])
	}
	snippet := string(runes[start:end]) + "…"
	if start > 0 {
		snippet = "…" + snippet
	}
	return snippet
}
