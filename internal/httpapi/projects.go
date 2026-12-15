package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
)

func (h *BrowserHandler) serveProjects(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if r.URL.Path == "/api/v4/projects" && r.Method == http.MethodPost {
		h.createProject(w, r, actor)
		return
	}
	remainder := strings.TrimPrefix(r.URL.Path, "/api/v4/projects/")
	parts := strings.Split(strings.Trim(remainder, "/"), "/")
	if len(parts) < 2 || parts[1] != "members" {
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
		return
	}
	projectID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || projectID <= 0 {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	switch {
	case len(parts) == 2 && r.Method == http.MethodGet:
		h.listProjectMembers(w, r, actor, projectID)
	case len(parts) == 2 && r.Method == http.MethodPost:
		h.addProjectMember(w, r, actor, projectID)
	case len(parts) == 3 && r.Method == http.MethodPut:
		h.updateProjectMember(w, r, actor, projectID, parts[2])
	case len(parts) == 3 && r.Method == http.MethodDelete:
		h.removeProjectMember(w, r, actor, projectID, parts[2])
	default:
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
	}
}

func (h *BrowserHandler) createProject(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if !requireActor(w, actor) {
		return
	}
	var request struct {
		NamespaceID int64  `json:"namespace_id"`
		Name        string `json:"name"`
		Path        string `json:"path"`
		Visibility  string `json:"visibility"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.NamespaceID == 0 {
		user, err := h.users.CurrentUser(r.Context(), actor.UserID)
		if err != nil {
			writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
			return
		}
		request.NamespaceID = user.NamespaceID
	}
	if request.Visibility == "" {
		request.Visibility = "private"
	}
	if err := h.permissions.AuthorizeCreateProject(r.Context(), actor, request.NamespaceID); err != nil {
		writePermissionError(w, err, "Project")
		return
	}
	project, err := h.projects.CreateProjectInNamespace(r.Context(), actor.UserID, request.NamespaceID, request.Path, request.Name, request.Visibility)
	if err != nil {
		switch {
		case errors.Is(err, projects.ErrInvalidInput):
			writeAPIError(w, http.StatusBadRequest, "400 Invalid project attributes")
		default:
			writeAPIError(w, http.StatusServiceUnavailable, "503 Project Creation Unavailable")
		}
		return
	}
	if err := h.lifecycle.Create(r.Context(), project.ID); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Repository creation is pending or failed")
		return
	}
	project, err = h.projects.FindByID(r.Context(), project.ID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusCreated, project)
}

func (h *BrowserHandler) listProjectMembers(w http.ResponseWriter, r *http.Request, actor *auth.Actor, projectID int64) {
	if _, ok := h.authorizedProjectMetadata(w, r, actor, projectID); !ok {
		return
	}
	members, err := h.projects.ListMembers(r.Context(), projectID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Members Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, members)
}

func (h *BrowserHandler) addProjectMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, projectID int64) {
	project, ok := h.authorizedProjectMetadata(w, r, actor, projectID)
	if !ok {
		return
	}
	var request struct {
		UserID      int64  `json:"user_id"`
		Username    string `json:"username"`
		AccessLevel int    `json:"access_level"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if !h.canManageProjectRole(w, r, actor, project, request.AccessLevel) {
		return
	}
	member, err := h.projects.AddMember(r.Context(), projectID, request.UserID, request.Username, request.AccessLevel)
	if err != nil {
		writeProjectMemberError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusCreated, member)
}

func (h *BrowserHandler) updateProjectMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, projectID int64, rawUserID string) {
	project, ok := h.authorizedProjectMetadata(w, r, actor, projectID)
	if !ok {
		return
	}
	userID, err := strconv.ParseInt(rawUserID, 10, 64)
	if err != nil || userID <= 0 {
		writeAPIError(w, http.StatusNotFound, "404 Member Not Found")
		return
	}
	var request struct {
		AccessLevel int `json:"access_level"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if !h.canManageProjectRole(w, r, actor, project, request.AccessLevel) {
		return
	}
	member, err := h.projects.UpdateMember(r.Context(), projectID, userID, request.AccessLevel)
	if err != nil {
		writeProjectMemberError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, member)
}

func (h *BrowserHandler) removeProjectMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, projectID int64, rawUserID string) {
	project, ok := h.authorizedProjectMetadata(w, r, actor, projectID)
	if !ok {
		return
	}
	userID, err := strconv.ParseInt(rawUserID, 10, 64)
	if err != nil || userID <= 0 {
		writeAPIError(w, http.StatusNotFound, "404 Member Not Found")
		return
	}
	members, err := h.projects.ListMembers(r.Context(), projectID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Members Unavailable")
		return
	}
	targetRole := 0
	for _, member := range members {
		if member.UserID == userID {
			targetRole = member.AccessLevel
		}
	}
	if !h.canManageProjectRole(w, r, actor, project, targetRole) {
		return
	}
	if err := h.projects.RemoveMember(r.Context(), projectID, userID); err != nil {
		writeProjectMemberError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BrowserHandler) authorizedProjectMetadata(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) (projects.Project, bool) {
	if !requireActor(w, actor) {
		return projects.Project{}, false
	}
	project, err := h.projects.FindByID(r.Context(), id)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return projects.Project{}, false
	}
	if err := h.permissions.AuthorizeProjectMetadata(r.Context(), actor, project); err != nil {
		writePermissionError(w, err, "Project")
		return projects.Project{}, false
	}
	return project, true
}

func (h *BrowserHandler) canManageProjectRole(w http.ResponseWriter, r *http.Request, actor *auth.Actor, project projects.Project, targetRole int) bool {
	role, err := h.permissions.EffectiveProjectRole(r.Context(), actor.UserID, project.ID)
	required := 40
	if targetRole == 50 {
		required = 50
	}
	if err != nil || role < required {
		writeAPIError(w, http.StatusForbidden, "403 Forbidden")
		return false
	}
	return true
}

func writePermissionError(w http.ResponseWriter, err error, resource string) {
	switch {
	case errors.Is(err, permissions.ErrUnauthenticated):
		writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
	case errors.Is(err, permissions.ErrForbidden):
		writeAPIError(w, http.StatusForbidden, "403 Forbidden")
	default:
		writeAPIError(w, http.StatusNotFound, "404 "+resource+" Not Found")
	}
}

func writeProjectMemberError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, projects.ErrConflict):
		writeAPIError(w, http.StatusConflict, "409 Membership already exists")
	case errors.Is(err, projects.ErrLastOwner):
		writeAPIError(w, http.StatusConflict, "409 Personal project owner cannot be removed or demoted")
	case errors.Is(err, projects.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, "400 Invalid membership")
	case errors.Is(err, groups.ErrMemberNotFound):
		writeAPIError(w, http.StatusNotFound, "404 Member Not Found")
	default:
		writeAPIError(w, http.StatusServiceUnavailable, "503 Membership Operation Unavailable")
	}
}
