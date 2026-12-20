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

type projectDTO struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	AgentPaused bool      `json:"agentPaused"`
	Role        string    `json:"role"`
	OwnerID     int64     `json:"ownerId"`
	OwnerName   string    `json:"ownerName"`
	MemberCount int       `json:"memberCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type memberDTO struct {
	UserID      int64     `json:"userId"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joinedAt"`
}

func makeProjectDTO(p store.Project) projectDTO {
	return projectDTO{
		ID: p.ID, Name: p.Name, Description: p.Description, Status: p.Status, AgentPaused: p.AgentPaused, Role: p.Role,
		OwnerID: p.OwnerID, OwnerName: p.OwnerName, MemberCount: p.MemberCount,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func makeMemberDTO(m store.Member) memberDTO {
	return memberDTO{
		UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName,
		Role: m.Role, JoinedAt: m.JoinedAt,
	}
}

func parsePositiveID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	session := sessionFromContext(r.Context())
	projects, err := s.store.ListProjectsForUser(r.Context(), session.User.ID)
	if err != nil {
		fail(w, "list projects", err)
		return
	}
	items := make([]projectDTO, 0, len(projects))
	for _, p := range projects {
		items = append(items, makeProjectDTO(p))
	}
	writeData(w, http.StatusOK, map[string]any{"projects": items})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Description = strings.TrimSpace(in.Description)

	fields := make(map[string]string)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 60 {
		fields["name"] = "项目名称需为 1–60 个字符"
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		fields["description"] = "项目说明最多 500 个字符"
	}
	if len(fields) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请检查项目信息。", fields)
		return
	}

	session := sessionFromContext(r.Context())
	project, err := s.store.CreateProject(r.Context(), session.User.ID, in.Name, in.Description, s.now())
	if err != nil {
		fail(w, "create project", err)
		return
	}
	writeData(w, http.StatusCreated, makeProjectDTO(*project))
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeProjectNotFound(w)
		return
	}
	session := sessionFromContext(r.Context())
	project, err := s.store.ProjectByIDForUser(r.Context(), projectID, session.User.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return
		}
		fail(w, "get project", err)
		return
	}
	members, err := s.store.ListMembers(r.Context(), projectID)
	if err != nil {
		fail(w, "list project members", err)
		return
	}
	items := make([]memberDTO, 0, len(members))
	for _, m := range members {
		items = append(items, makeMemberDTO(m))
	}
	writeData(w, http.StatusOK, map[string]any{"project": makeProjectDTO(*project), "members": items})
}

func (s *Server) handleAddMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeProjectNotFound(w)
		return
	}
	var in struct {
		Account string `json:"account"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Account = strings.ToLower(strings.TrimSpace(in.Account))
	if in.Account == "" {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "请输入要邀请的同学的用户名或邮箱。",
			map[string]string{"account": "请输入用户名或邮箱"})
		return
	}
	if len(in.Account) > 254 {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "用户名或邮箱太长。",
			map[string]string{"account": "用户名或邮箱太长"})
		return
	}

	session := sessionFromContext(r.Context())
	project, err := s.store.ProjectByIDForUser(r.Context(), projectID, session.User.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return
		}
		fail(w, "load project for add member", err)
		return
	}
	if project.Role != "owner" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "只有项目负责人可以添加成员。", nil)
		return
	}

	user, err := s.store.UserByAccount(r.Context(), in.Account)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			msg := "没有找到这个用户，请确认用户名或邮箱。"
			writeError(w, http.StatusNotFound, "USER_NOT_FOUND", msg, map[string]string{"account": msg})
			return
		}
		fail(w, "find user for add member", err)
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusConflict, "USER_DISABLED", "该账号已停用，暂时不能加入项目。", nil)
		return
	}

	member, err := s.store.AddMember(r.Context(), projectID, user.ID, s.now())
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			msg := "这个用户已经是项目成员了。"
			writeError(w, http.StatusConflict, "ALREADY_MEMBER", msg, map[string]string{"account": msg})
			return
		}
		fail(w, "add project member", err)
		return
	}
	writeData(w, http.StatusCreated, makeMemberDTO(*member))
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeProjectNotFound(w)
		return
	}
	targetUserID, ok := parsePositiveID(r.PathValue("userId"))
	if !ok {
		writeError(w, http.StatusNotFound, "MEMBER_NOT_FOUND", "该成员不在项目中。", nil)
		return
	}

	session := sessionFromContext(r.Context())
	project, err := s.store.ProjectByIDForUser(r.Context(), projectID, session.User.ID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeProjectNotFound(w)
			return
		}
		fail(w, "load project for remove member", err)
		return
	}
	if project.Role != "owner" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "只有项目负责人可以移除成员。", nil)
		return
	}
	if targetUserID == project.OwnerID || targetUserID == session.User.ID {
		writeError(w, http.StatusUnprocessableEntity, "CANNOT_REMOVE_OWNER", "项目负责人不能被移出项目。", nil)
		return
	}

	if err := s.store.RemoveMember(r.Context(), projectID, targetUserID, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MEMBER_NOT_FOUND", "该成员不在项目中。", nil)
			return
		}
		fail(w, "remove project member", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeProjectNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "PROJECT_NOT_FOUND", "项目不存在，或者你还不是这个项目的成员。", nil)
}
