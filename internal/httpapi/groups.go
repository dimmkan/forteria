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
)

func (h *BrowserHandler) serveGroups(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if r.URL.Path == "/api/v4/groups" {
		switch r.Method {
		case http.MethodGet:
			h.listGroups(w, r, actor)
		case http.MethodPost:
			h.createGroup(w, r, actor)
		default:
			writeAPIError(w, http.StatusMethodNotAllowed, "405 Method Not Allowed")
		}
		return
	}
	escapedRemainder := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/groups/")
	if escapedRemainder != "" && !strings.Contains(escapedRemainder, "/") {
		identifier, err := url.PathUnescape(escapedRemainder)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			h.getGroup(w, r, actor, identifier)
		case http.MethodPut:
			h.updateGroup(w, r, actor, identifier)
		case http.MethodDelete:
			h.deleteGroup(w, r, actor, identifier)
		default:
			writeAPIError(w, http.StatusNotFound, "404 Not Found")
		}
		return
	}
	remainder := strings.TrimPrefix(r.URL.Path, "/api/v4/groups/")
	parts := strings.Split(strings.Trim(remainder, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
		return
	}
	switch {
	case len(parts) == 2 && parts[1] == "children" && r.Method == http.MethodGet:
		h.listGroupChildren(w, r, actor, id)
	case len(parts) == 2 && parts[1] == "subgroups" && r.Method == http.MethodGet:
		h.listSubgroups(w, r, actor, id)
	case len(parts) == 2 && parts[1] == "projects" && r.Method == http.MethodGet:
		h.listGroupProjects(w, r, actor, id)
	case len(parts) == 2 && parts[1] == "members" && r.Method == http.MethodGet:
		h.listGroupMembers(w, r, actor, id)
	case len(parts) == 2 && parts[1] == "members" && r.Method == http.MethodPost:
		h.addGroupMember(w, r, actor, id)
	case len(parts) == 3 && parts[1] == "members" && r.Method == http.MethodPut:
		h.updateGroupMember(w, r, actor, id, parts[2])
	case len(parts) == 3 && parts[1] == "members" && r.Method == http.MethodDelete:
		h.removeGroupMember(w, r, actor, id, parts[2])
	default:
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
	}
}

func (h *BrowserHandler) listGroups(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	allAvailable := false
	if value := r.URL.Query().Get("all_available"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "400 Invalid all_available")
			return
		}
		allAvailable = parsed
	}
	var userID int64
	if actor != nil {
		userID = actor.UserID
	} else {
		allAvailable = true
	}
	result, err := h.groups.List(r.Context(), userID, allAvailable, nil)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Groups Unavailable")
		return
	}
	result, err = h.authorizeGroupDTOs(r.Context(), actor, result)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *BrowserHandler) createGroup(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if !requireActor(w, actor) {
		return
	}
	var request struct {
		Name       string `json:"name"`
		Path       string `json:"path"`
		Visibility string `json:"visibility"`
		ParentID   *int64 `json:"parent_id"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	if request.Visibility == "" {
		request.Visibility = "private"
	}
	if request.ParentID != nil {
		if _, ok := h.authorizedGroup(w, r, actor, *request.ParentID, true); !ok {
			return
		}
	}
	group, err := h.groups.Create(r.Context(), actor.UserID, request.ParentID, request.Name, request.Path, request.Visibility)
	if err != nil {
		writeGroupError(w, err)
		return
	}
	result, err := h.authorizeGroupDTOs(r.Context(), actor, []groups.Group{group})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusCreated, result[0])
}

func (h *BrowserHandler) getGroup(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	group, ok := h.authorizedGroupIdentifier(w, r, actor, identifier, false)
	if !ok {
		return
	}
	role, err := h.permissions.EffectiveGroupRole(r.Context(), actorID(actor), group.ID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	details, err := h.groups.Details(r.Context(), actorID(actor), group.ID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Group Details Unavailable")
		return
	}
	group.AccessLevel = role
	group.Ancestors = details.Ancestors
	group.SubgroupCount = details.SubgroupCount
	group.ProjectCount = details.ProjectCount
	group.CanCreateSubgroup = role >= 50
	group.CanCreateProject = role >= 30
	group.CanLeaveGroup = details.DirectMember
	result, err := h.authorizeGroupDTOs(r.Context(), actor, []groups.Group{group})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result[0])
}

func (h *BrowserHandler) updateGroup(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	group, ok := h.authorizedGroupIdentifier(w, r, actor, identifier, true)
	if !ok {
		return
	}
	var request struct {
		Name       *string `json:"name"`
		Path       *string `json:"path"`
		Visibility *string `json:"visibility"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	group, err := h.groups.Update(r.Context(), group.ID, request.Name, request.Path, request.Visibility)
	if err != nil {
		writeGroupError(w, err)
		return
	}
	group.AccessLevel = 50
	result, err := h.authorizeGroupDTOs(r.Context(), actor, []groups.Group{group})
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result[0])
}

func (h *BrowserHandler) deleteGroup(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string) {
	group, ok := h.authorizedGroupIdentifier(w, r, actor, identifier, true)
	if !ok {
		return
	}
	if err := h.groups.Delete(r.Context(), group.ID); err != nil {
		writeGroupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BrowserHandler) listGroupChildren(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) {
	if _, ok := h.authorizedGroup(w, r, actor, id, false); !ok {
		return
	}
	page, err := parsePage(r)
	search := r.URL.Query().Get("search")
	sort := r.URL.Query().Get("sort")
	if err != nil || len(search) > 256 || (sort != "" && sort != "name_asc" && sort != "name_desc") {
		writeAPIError(w, http.StatusBadRequest, "400 Bad Request")
		return
	}
	if sort == "" {
		sort = "name_asc"
	}
	result, err := h.groups.ListChildren(r.Context(), actorID(actor), id, search, sort, page.Number, page.PerPage)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Group Children Unavailable")
		return
	}
	result.Children, err = h.authorizeChildDTOs(r.Context(), actor, result.Children)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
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
	writeAPIJSON(w, http.StatusOK, result.Children)
}

func (h *BrowserHandler) listSubgroups(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) {
	if _, ok := h.authorizedGroup(w, r, actor, id, false); !ok {
		return
	}
	result, err := h.groups.List(r.Context(), actorID(actor), true, &id)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Groups Unavailable")
		return
	}
	result, err = h.authorizeGroupDTOs(r.Context(), actor, result)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Permissions Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *BrowserHandler) listGroupProjects(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) {
	if _, ok := h.authorizedGroup(w, r, actor, id, false); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.accessibleGroupProjects(w, r, actor, id))
}

func (h *BrowserHandler) accessibleGroupProjects(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) []groups.Project {
	projects, err := h.groups.ListProjects(r.Context(), id)
	if err != nil {
		return []groups.Project{}
	}
	result := make([]groups.Project, 0, len(projects))
	for _, item := range projects {
		project, err := h.projects.FindByID(r.Context(), item.ID)
		if err != nil || h.permissions.AuthorizeRead(r.Context(), actor, project) != nil {
			continue
		}
		item.WebURL = "/" + project.NamespacePath + "/" + project.Path
		result = append(result, item)
	}
	return result
}

func (h *BrowserHandler) listGroupMembers(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) {
	if !requireActor(w, actor) {
		return
	}
	if _, ok := h.authorizedGroup(w, r, actor, id, false); !ok {
		return
	}
	members, err := h.groups.ListMembers(r.Context(), id)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Members Unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, members)
}

func (h *BrowserHandler) addGroupMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64) {
	if _, ok := h.authorizedGroup(w, r, actor, id, true); !ok {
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
	member, err := h.groups.AddMember(r.Context(), id, request.UserID, request.Username, request.AccessLevel, actor.UserID)
	if err != nil {
		writeGroupError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusCreated, member)
}

func (h *BrowserHandler) updateGroupMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64, rawUserID string) {
	if _, ok := h.authorizedGroup(w, r, actor, id, true); !ok {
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
	member, err := h.groups.UpdateMember(r.Context(), id, userID, request.AccessLevel)
	if err != nil {
		writeGroupError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusOK, member)
}

func (h *BrowserHandler) removeGroupMember(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64, rawUserID string) {
	if !requireActor(w, actor) {
		return
	}
	userID, err := strconv.ParseInt(rawUserID, 10, 64)
	if err != nil || userID <= 0 {
		writeAPIError(w, http.StatusNotFound, "404 Member Not Found")
		return
	}
	if _, ok := h.authorizedGroup(w, r, actor, id, actor.UserID != userID); !ok {
		return
	}
	if err := h.groups.RemoveMember(r.Context(), id, userID); err != nil {
		writeGroupError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BrowserHandler) authorizedGroupIdentifier(w http.ResponseWriter, r *http.Request, actor *auth.Actor, identifier string, owner bool) (groups.Group, bool) {
	id, err := strconv.ParseInt(identifier, 10, 64)
	if err == nil && id > 0 {
		return h.authorizedGroup(w, r, actor, id, owner)
	}
	group, err := h.groups.FindByPath(r.Context(), identifier)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
		return groups.Group{}, false
	}
	return h.authorizedGroup(w, r, actor, group.ID, owner)
}

func (h *BrowserHandler) authorizedGroup(w http.ResponseWriter, r *http.Request, actor *auth.Actor, id int64, owner bool) (groups.Group, bool) {
	group, err := h.groups.FindByID(r.Context(), id)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
		return groups.Group{}, false
	}
	err = h.permissions.AuthorizeGroupRead(r.Context(), actor, group)
	if err == nil && owner {
		err = h.permissions.AuthorizeGroupOwner(r.Context(), actor, id)
	}
	if err != nil {
		switch {
		case errors.Is(err, permissions.ErrUnauthenticated):
			writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
		case errors.Is(err, permissions.ErrForbidden):
			writeAPIError(w, http.StatusForbidden, "403 Forbidden")
		default:
			writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
		}
		return groups.Group{}, false
	}
	return group, true
}

func actorID(actor *auth.Actor) int64 {
	if actor == nil {
		return 0
	}
	return actor.UserID
}

func writeGroupError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, groups.ErrConflict):
		writeAPIError(w, http.StatusConflict, "409 Group path or membership already exists")
	case errors.Is(err, groups.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, "400 Invalid group attributes")
	case errors.Is(err, groups.ErrNotEmpty):
		writeAPIError(w, http.StatusConflict, "409 Group is not empty")
	case errors.Is(err, groups.ErrLastOwner):
		writeAPIError(w, http.StatusConflict, "409 Last owner cannot be removed or demoted")
	case errors.Is(err, groups.ErrMemberNotFound):
		writeAPIError(w, http.StatusNotFound, "404 Member Not Found")
	case errors.Is(err, groups.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, "404 Group Not Found")
	default:
		writeAPIError(w, http.StatusServiceUnavailable, "503 Group Operation Unavailable")
	}
}
