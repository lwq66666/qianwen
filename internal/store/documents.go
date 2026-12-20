package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrDocumentNotFound      = errors.New("store: document not found")
	ErrRevisionNotFound      = errors.New("store: document revision not found")
	ErrDocumentExists        = errors.New("store: task already has a document")
	ErrDocumentState         = errors.New("store: document or revision state does not allow this action")
	ErrRevisionPending       = errors.New("store: document already has a pending revision")
	ErrRevisionNotPending    = errors.New("store: document revision is not pending")
	ErrTaskHasDocument       = errors.New("store: task has a document; use document revision review")
	ErrReviewCommentRequired = errors.New("store: review rejection requires a comment")
)

type Document struct {
	ID              int64
	ProjectID       int64
	TaskID          int64
	Title           string
	CreatedByUserID *int64
	CreatedByName   string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Revisions       []DocumentRevision
}

type DocumentRevision struct {
	ID               int64
	DocumentID       int64
	ProjectID        int64
	RevisionNo       int
	Content          string
	Status           string
	AuthorKind       string
	AuthorUserID     *int64
	AuthorAgentKey   *string
	AuthorName       string
	CreatedAt        time.Time
	ReviewedByUserID *int64
	ReviewedByName   string
	ReviewedAt       *time.Time
	ReviewComment    string
}

type KnowledgeHit struct {
	DocumentID     int64
	RevisionID     int64
	TaskID         int64
	Title          string
	RevisionNo     int
	Content        string
	AuthorName     string
	ReviewedByName string
	ReviewedAt     *time.Time
}

const documentRevisionColumns = `
	r.id, r.document_id, r.project_id, r.revision_no, r.content, r.status, r.author_kind,
	r.author_user_id, r.author_agent_key, r.author_name, r.created_at,
	r.reviewed_by_user_id, COALESCE(r.reviewed_by_name, ''), r.reviewed_at, r.review_comment`

func scanDocumentRevision(row scanner) (*DocumentRevision, error) {
	var revision DocumentRevision
	var authorID, reviewerID sql.NullInt64
	var agentKey sql.NullString
	var reviewedAt sql.NullTime
	err := row.Scan(
		&revision.ID, &revision.DocumentID, &revision.ProjectID, &revision.RevisionNo, &revision.Content,
		&revision.Status, &revision.AuthorKind, &authorID, &agentKey, &revision.AuthorName, &revision.CreatedAt,
		&reviewerID, &revision.ReviewedByName, &reviewedAt, &revision.ReviewComment,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRevisionNotFound
	}
	if err != nil {
		return nil, err
	}
	revision.AuthorUserID = int64Pointer(authorID)
	revision.ReviewedByUserID = int64Pointer(reviewerID)
	if agentKey.Valid {
		key := agentKey.String
		revision.AuthorAgentKey = &key
	}
	revision.ReviewedAt = timePointer(reviewedAt)
	return &revision, nil
}

func (s *Store) ListDocuments(ctx context.Context, projectID int64) ([]Document, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, project_id, task_id, title, created_by_user_id, created_by_name, created_at, updated_at
		FROM documents WHERE project_id = ? ORDER BY updated_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	documents := make([]Document, 0)
	indexByID := make(map[int64]int)
	for rows.Next() {
		var doc Document
		var creator sql.NullInt64
		if err := rows.Scan(&doc.ID, &doc.ProjectID, &doc.TaskID, &doc.Title, &creator, &doc.CreatedByName, &doc.CreatedAt, &doc.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		doc.CreatedByUserID = int64Pointer(creator)
		doc.Revisions = make([]DocumentRevision, 0)
		indexByID[doc.ID] = len(documents)
		documents = append(documents, doc)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	revRows, err := s.db.QueryContext(ctx, `
		SELECT `+documentRevisionColumns+`
		FROM document_revisions r
		JOIN documents d ON d.id = r.document_id
		WHERE d.project_id = ?
		ORDER BY r.document_id ASC, r.revision_no DESC, r.id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer revRows.Close()
	for revRows.Next() {
		revision, err := scanDocumentRevision(revRows)
		if err != nil {
			return nil, err
		}
		if index, ok := indexByID[revision.DocumentID]; ok {
			documents[index].Revisions = append(documents[index].Revisions, *revision)
		}
	}
	if err := revRows.Err(); err != nil {
		return nil, err
	}
	return documents, nil
}

func (s *Store) GetDocument(ctx context.Context, projectID, documentID int64) (*Document, error) {
	documents, err := s.ListDocuments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for i := range documents {
		if documents[i].ID == documentID {
			return &documents[i], nil
		}
	}
	return nil, ErrDocumentNotFound
}

func projectMemberDisplayName(ctx context.Context, q queryer, projectID, userID int64) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `
		SELECT u.display_name
		FROM project_members pm
		JOIN users u ON u.id = pm.user_id
		WHERE pm.project_id = ? AND pm.user_id = ? AND u.status = 'active'`, projectID, userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

func canHumanSubmitTask(task *Task, actorUserID int64) bool {
	if task.AssigneeAgentKey != nil {
		return false
	}
	return task.AssigneeUserID == nil || *task.AssigneeUserID == actorUserID
}

func insertRevisionTx(ctx context.Context, tx *sql.Tx, documentID, projectID int64, revisionNo int, content, authorKind string,
	authorUserID *int64, authorAgentKey *string, authorName string, now time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO document_revisions
			(document_id, project_id, revision_no, content, status, author_kind, author_user_id,
			 author_agent_key, author_name, created_at)
		VALUES (?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?)`,
		documentID, projectID, revisionNo, content, authorKind, authorUserID, authorAgentKey, authorName, now)
	if err != nil {
		return 0, normalizeError(err)
	}
	return res.LastInsertId()
}

func insertRevisionSubmittedAudit(ctx context.Context, tx *sql.Tx, projectID int64, actorUserID *int64, actorName,
	taskTitle string, revisionNo int, revisionID int64, now time.Time) error {
	return insertAuditActor(ctx, tx, projectID, actorUserID, actorName, "revision.submitted", "document_revision",
		revisionID, fmt.Sprintf("提交了任务「%s」的修订 v%d，等待审核", taskTitle, revisionNo), nil, now)
}

// CreateDocumentWithRevision 为一个 in_progress 任务创建文档并提交 v1 待审核修订。
func (s *Store) CreateDocumentWithRevision(ctx context.Context, projectID, taskID, actorUserID int64, title, content string, now time.Time) (*Document, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	actorName, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID)
	if err != nil {
		return nil, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? AND t.project_id = ? FOR UPDATE`, taskID, projectID))
	if err != nil {
		return nil, err
	}
	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM documents WHERE task_id = ? LIMIT 1`, taskID).Scan(&existingID)
	if err == nil {
		return nil, ErrDocumentExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if task.Status != "in_progress" {
		return nil, ErrDocumentState
	}
	if !canHumanSubmitTask(task, actorUserID) {
		return nil, ErrNotTaskAssignee
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO documents (project_id, task_id, title, created_by_user_id, created_by_name, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, projectID, taskID, title, actorUserID, actorName, now, now)
	if err != nil {
		return nil, normalizeError(err)
	}
	documentID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	revisionID, err := insertRevisionTx(ctx, tx, documentID, projectID, 1, content, "human", &actorUserID, nil, actorName, now)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET status = 'in_review', submitted_at = ?, last_review_comment = NULL, updated_at = ?
		WHERE id = ?`, now, now, taskID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := insertRevisionSubmittedAudit(ctx, tx, projectID, &actorUserID, actorName, task.Title, 1, revisionID, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

// AddDocumentRevision 在被驳回（changes_requested）后提交新的待审核修订。
func (s *Store) AddDocumentRevision(ctx context.Context, projectID, documentID, actorUserID int64, content string, now time.Time) (*Document, error) {
	now = now.UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	actorName, err := projectMemberDisplayName(ctx, tx, projectID, actorUserID)
	if err != nil {
		return nil, err
	}
	var taskID int64
	if err := tx.QueryRowContext(ctx, `SELECT task_id FROM documents WHERE id = ? AND project_id = ? FOR UPDATE`, documentID, projectID).Scan(&taskID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrDocumentNotFound
		}
		return nil, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		return nil, err
	}
	if task.Status != "in_progress" || !canHumanSubmitTask(task, actorUserID) {
		if task.Status == "in_progress" {
			return nil, ErrNotTaskAssignee
		}
		return nil, ErrDocumentState
	}
	var latestNo int
	var latestStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT revision_no, status FROM document_revisions WHERE document_id = ? ORDER BY revision_no DESC LIMIT 1 FOR UPDATE`,
		documentID).Scan(&latestNo, &latestStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocumentState
	}
	if err != nil {
		return nil, err
	}
	if latestStatus == "pending" {
		return nil, ErrRevisionPending
	}
	if latestStatus != "changes_requested" {
		return nil, ErrDocumentState
	}
	revisionNo := latestNo + 1
	revisionID, err := insertRevisionTx(ctx, tx, documentID, projectID, revisionNo, content, "human", &actorUserID, nil, actorName, now)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE documents SET updated_at = ? WHERE id = ?`, now, documentID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tasks SET status = 'in_review', submitted_at = ?, last_review_comment = NULL, updated_at = ?
		WHERE id = ?`, now, now, taskID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := insertRevisionSubmittedAudit(ctx, tx, projectID, &actorUserID, actorName, task.Title, revisionNo, revisionID, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

// ReviewDocumentRevision 由人类审核者批准或退回一个 pending 修订；批准/退回与任务状态、审计同事务。
func (s *Store) ReviewDocumentRevision(ctx context.Context, projectID, documentID, revisionID, reviewerUserID int64,
	decision, comment string, now time.Time) (*Document, error) {
	now = now.UTC()
	comment = trimTaskComment(comment)
	if decision != "approved" && decision != "rejected" {
		return nil, ErrDocumentState
	}
	if decision == "rejected" && comment == "" {
		return nil, ErrReviewCommentRequired
	}
	if len([]rune(comment)) > 500 {
		return nil, ErrReviewCommentRequired
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockProjectForPlan(ctx, tx, projectID); err != nil {
		return nil, err
	}
	reviewerName, err := projectMemberDisplayName(ctx, tx, projectID, reviewerUserID)
	if err != nil {
		return nil, err
	}
	var taskID int64
	var documentTitle string
	if err := tx.QueryRowContext(ctx, `SELECT task_id, title FROM documents WHERE id = ? AND project_id = ? FOR UPDATE`, documentID, projectID).Scan(&taskID, &documentTitle); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrDocumentNotFound
		}
		return nil, err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM tasks t WHERE t.id = ? FOR UPDATE`, taskID))
	if err != nil {
		return nil, err
	}
	revision, err := scanDocumentRevision(tx.QueryRowContext(ctx, `
		SELECT `+documentRevisionColumns+` FROM document_revisions r
		WHERE r.id = ? AND r.document_id = ? FOR UPDATE`, revisionID, documentID))
	if err != nil {
		return nil, err
	}
	if revision.Status != "pending" {
		return nil, ErrRevisionNotPending
	}
	if task.Status != "in_review" {
		return nil, ErrDocumentState
	}

	var auditAction, summary string
	if decision == "approved" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE document_revisions SET status = 'superseded'
			WHERE document_id = ? AND status = 'approved' AND id <> ?`, documentID, revisionID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE document_revisions
			SET status = 'approved', reviewed_by_user_id = ?, reviewed_by_name = ?, reviewed_at = ?, review_comment = ?
			WHERE id = ? AND status = 'pending'`, reviewerUserID, reviewerName, now, comment, revisionID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = 'done', completed_at = ?, reviewed_by = ?, reviewed_at = ?, last_review_comment = NULL, updated_at = ?
			WHERE id = ?`, now, reviewerUserID, now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "revision.approved"
		summary = fmt.Sprintf("批准了《%s》修订 v%d，任务「%s」完成", documentTitle, revision.RevisionNo, task.Title)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO reviews (project_id, revision_id, reviewer_user_id, reviewer_name, decision, comment, created_at)
			VALUES (?, ?, ?, ?, 'approved', ?, ?)`, projectID, revisionID, reviewerUserID, reviewerName, comment, now); err != nil {
			return nil, normalizeError(err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE document_revisions
			SET status = 'changes_requested', reviewed_by_user_id = ?, reviewed_by_name = ?, reviewed_at = ?, review_comment = ?
			WHERE id = ? AND status = 'pending'`, reviewerUserID, reviewerName, now, comment, revisionID); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE tasks
			SET status = 'in_progress', submitted_at = NULL, last_review_comment = ?, reviewed_by = ?, reviewed_at = ?, updated_at = ?
			WHERE id = ?`, comment, reviewerUserID, now, now, taskID); err != nil {
			return nil, err
		}
		auditAction = "revision.rejected"
		summary = fmt.Sprintf("退回了《%s》修订 v%d，等待修改", documentTitle, revision.RevisionNo)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO reviews (project_id, revision_id, reviewer_user_id, reviewer_name, decision, comment, created_at)
			VALUES (?, ?, ?, ?, 'rejected', ?, ?)`, projectID, revisionID, reviewerUserID, reviewerName, comment, now); err != nil {
			return nil, normalizeError(err)
		}
		detailsBytes, _ := json.Marshal(map[string]string{"comment": comment})
		if err := insertAudit(ctx, tx, projectID, reviewerUserID, auditAction, "document_revision", revisionID,
			summary, string(detailsBytes), now); err != nil {
			return nil, err
		}
		// 如果任务是内置 Agent 负责的，退回即自动排入一次重新运行；人类负责的任务等待人类修改。
		if err := enqueueTaskAgentRetryTx(ctx, tx, task, now); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return s.GetDocument(ctx, projectID, documentID)
	}

	if _, err := tx.ExecContext(ctx, `UPDATE projects SET updated_at = ? WHERE id = ?`, now, projectID); err != nil {
		return nil, err
	}
	if err := insertAudit(ctx, tx, projectID, reviewerUserID, auditAction, "document_revision", revisionID, summary, nil, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return replacer.Replace(value)
}

// SearchKnowledge 只查询 approved 修订；被新批准版本取代的旧版本已标记为 superseded，不会命中。
func (s *Store) SearchKnowledge(ctx context.Context, projectID int64, query string, limit int) ([]KnowledgeHit, error) {
	query = strings.TrimSpace(query)
	args := []any{projectID}
	filter := ""
	if query != "" {
		pattern := "%" + escapeLike(query) + "%"
		filter = ` AND (d.title LIKE ? ESCAPE '!' OR r.content LIKE ? ESCAPE '!')`
		args = append(args, pattern, pattern)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.document_id, d.task_id, d.title, r.revision_no, r.content,
		       r.author_name, COALESCE(r.reviewed_by_name, ''), r.reviewed_at
		FROM document_revisions r
		JOIN documents d ON d.id = r.document_id
		WHERE r.project_id = ? AND r.status = 'approved'`+filter+`
		ORDER BY COALESCE(r.reviewed_at, r.created_at) DESC, r.id DESC
		LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := make([]KnowledgeHit, 0)
	for rows.Next() {
		var hit KnowledgeHit
		var reviewedAt sql.NullTime
		if err := rows.Scan(&hit.RevisionID, &hit.DocumentID, &hit.TaskID, &hit.Title, &hit.RevisionNo,
			&hit.Content, &hit.AuthorName, &hit.ReviewedByName, &reviewedAt); err != nil {
			return nil, err
		}
		hit.ReviewedAt = timePointer(reviewedAt)
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return hits, nil
}
