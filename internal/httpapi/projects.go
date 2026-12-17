package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
)

func (h *BrowserHandler) serveProjects(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if r.URL.Path == "/api/v4/projects" {
		switch r.Method {
		case http.MethodGet:
			h.listProjects(w, r, actor)
		case http.MethodPost:
			h.createProject(w, r, actor)
		default:
			writeAPIError(w, http.StatusMethodNotAllowed, "405 Method Not Allowed")
		}
		return
	}
	escapedRemainder := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/")
	if escapedRemainder != "" && !strings.Contains(escapedRemainder, "/") {
		identifier, err := url.PathUnescape(escapedRemainder)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			h.getProject(w, r, actor, identifier)
		case http.MethodPut:
			h.updateProject(w, r, actor, identifier)
		case http.MethodDelete:
			h.deleteProject(w, r, actor, identifier)
		default:
			writeAPIError(w, http.StatusNotFound, "404 Not Found")
		}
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
		Description string `json:"description"`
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
	project, err := h.projects.CreateProjectInNamespaceWithDescription(r.Context(), actor.UserID, request.NamespaceID, request.Path, request.Name, request.Description, request.Visibility)
	if err != nil {
		switch {
		case errors.Is(err, projects.ErrInvalidInput):
			writeAPIError(w, http.StatusBadRequest, "400 Invalid project attributes")
		case errors.Is(err, projects.ErrConflict):
			writeAPIError(w, http.StatusConflict, "409 Project path or name already exists")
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
	result, err := h.authorizeProjectDTOs(r.Context(), actor, []projects.Project{h.projectDTO(r, actor, project)})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Metadata Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusCreated, result[0])
}

func (h *BrowserHandler) listProjects(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	page, err := parsePage(r)
	if err != nil || page.Number*page.PerPage > 50000 || len(r.URL.Query().Get("search")) > 256 {
		writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
		return
	}
	visibility := r.URL.Query().Get("visibility")
	if visibility != "" && visibility != "public" && visibility != "internal" && visibility != "private" {
		writeAPIError(w, http.StatusBadRequest, "400 Invalid visibility")
		return
	}
	result, err := h.projects.ListAccessible(r.Context(), projects.ListOptions{
		UserID: actorID(actor), Search: r.URL.Query().Get("search"), Visibility: visibility,
		Page: page.Number, PerPage: page.PerPage,
	})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Projects Unavailable")
		return
	}
	totalPages := (result.Total + page.PerPage - 1) / page.PerPage
	w.Header().Set("X-Total", strconv.Itoa(result.Total))
	w.Header().Set("X-Total-Pages", strconv.Itoa(totalPages))
	w.Header().Set("X-Page", strconv.Itoa(page.Number))
	w.Header().Set("X-Per-Page", strconv.Itoa(page.PerPage))
	if page.Number < totalPages {
		w.Header().Set("X-Next-Page", strconv.Itoa(page.Number+1))
	}
	if page.Number > 1 && result.Total > 0 {
		w.Header().Set("X-Prev-Page", strconv.Itoa(page.Number-1))
	}
	projectIDs := make([]int64, 0, len(result.Projects))
	for _, project := range result.Projects {
		projectIDs = append(projectIDs, project.ID)
	}
	roles, err := h.permissions.EffectiveProjectRoles(r.Context(), actorID(actor), projectIDs)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	for index := range result.Projects {
		result.Projects[index] = h.projectDTOWithRole(r, actor, result.Projects[index], roles[result.Projects[index].ID])
	}
	result.Projects, err = h.authorizeProjectDTOs(r.Context(), actor, result.Projects)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Metadata Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result.Projects)
}

func (h *BrowserHandler) getProject(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	project, ok := h.visibleProject(w, r, actor, identifier)
	if !ok {
		return
	}
	if project.RepositoryState == "deleted" {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	project = h.projectDTO(r, actor, project)
	result, err := h.authorizeProjectDTOs(r.Context(), actor, []projects.Project{project})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Details Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result[0])
}

func (h *BrowserHandler) updateProject(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	project, ok := h.visibleProject(w, r, actor, identifier)
	if !ok || !h.requireProjectRole(w, r, actor, project.ID, 40) {
		return
	}
	var request struct {
		Name        *string `json:"name"`
		Path        *string `json:"path"`
		Description *string `json:"description"`
		Visibility  *string `json:"visibility"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Name == nil && request.Path == nil && request.Description == nil && request.Visibility == nil {
		writeAPIError(w, http.StatusBadRequest, "400 No project attributes supplied")
		return
	}
	if request.Visibility != nil && *request.Visibility != project.Visibility && !h.requireProjectRole(w, r, actor, project.ID, 50) {
		return
	}
	updated, err := h.projects.Update(r.Context(), project.ID, request.Name, request.Path, request.Description, request.Visibility)
	if err != nil {
		writeProjectSettingsError(w, err)
		return
	}
	updated = h.projectDTO(r, actor, updated)
	result, err := h.authorizeProjectDTOs(r.Context(), actor, []projects.Project{updated})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Details Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result[0])
}

func (h *BrowserHandler) deleteProject(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	project, ok := h.visibleProject(w, r, actor, identifier)
	if !ok || !h.requireProjectRole(w, r, actor, project.ID, 50) {
		return
	}
	if err := h.lifecycle.Delete(r.Context(), project.ID); err != nil {
		writeAPIJSON(w, http.StatusServiceUnavailable, map[string]string{
			"message": "Repository deletion is pending or failed", "repository_state": "deleting",
		})
		return
	}
	writeAPIJSON(w, http.StatusAccepted, map[string]string{"message": "Project deletion completed", "repository_state": "deleted"})
}

func (h *BrowserHandler) visibleProject(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) (projects.Project, bool) {
	project, err := h.findProject(r, identifier)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		return projects.Project{}, false
	}
	if err := h.permissions.AuthorizeProjectMetadata(r.Context(), actor, project); err != nil {
		if actor == nil && project.Visibility != "public" {
			writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
		} else {
			writePermissionError(w, err, "Project")
		}
		return projects.Project{}, false
	}
	return project, true
}

func (h *BrowserHandler) findProject(r *http.Request, identifier string) (projects.Project, error) {
	id, err := strconv.ParseInt(identifier, 10, 64)
	if err == nil && id > 0 {
		return h.projects.FindByID(r.Context(), id)
	}
	return h.projects.FindByFullPath(r.Context(), identifier)
}

func (h *BrowserHandler) requireProjectRole(w http.ResponseWriter, r *http.Request, actor *auth.Actor, projectID int64, required int) bool {
	if !requireActor(w, actor) {
		return false
	}
	role, err := h.permissions.EffectiveProjectRole(r.Context(), actor.UserID, projectID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return false
	}
	if role < required {
		writeAPIError(w, http.StatusForbidden, "403 Forbidden")
		return false
	}
	return true
}

func (h *BrowserHandler) projectDTO(r *http.Request, actor *auth.Actor, project projects.Project) projects.Project {
	role := 0
	if actor != nil {
		if effectiveRole, err := h.permissions.EffectiveProjectRole(r.Context(), actor.UserID, project.ID); err == nil {
			role = effectiveRole
		}
	}
	return h.projectDTOWithRole(r, actor, project, role)
}

func (h *BrowserHandler) projectDTOWithRole(r *http.Request, actor *auth.Actor, project projects.Project, role int) projects.Project {
	project.WebURL = h.externalURL.Project(project.PathWithNamespace, false)
	project.HTTPURLToRepo = h.externalURL.Project(project.PathWithNamespace, true)
	if actor != nil {
		project.AccessLevel = role
	}
	if project.RepositoryState == "ready" {
		if defaultBranch, err := h.reader.DefaultBranch(r.Context(), project); err == nil {
			project.DefaultBranch = defaultBranch
		}
	}
	return project
}

func writeProjectSettingsError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, projects.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, "400 Invalid project attributes or visibility constraint")
	case errors.Is(err, projects.ErrConflict):
		writeAPIError(w, http.StatusConflict, "409 Project path or name already exists")
	case errors.Is(err, projects.ErrInvalidState):
		writeAPIError(w, http.StatusConflict, "409 Project lifecycle state does not allow update")
	case errors.Is(err, projects.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, "404 Project Not Found")
	default:
		writeAPIError(w, http.StatusServiceUnavailable, "503 Project Update Unavailable")
	}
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
