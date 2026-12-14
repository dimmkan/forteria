package internalapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
)

type Handler struct {
	projects    *projects.Store
	permissions *permissions.Service
	verifier    *Verifier
}

func NewHandler(store *projects.Store, permissionService *permissions.Service, verifier *Verifier) *Handler {
	return &Handler{projects: store, permissions: permissionService, verifier: verifier}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !h.verifier.VerifyShell(r.Header.Get("Gitlab-Shell-Api-Request")) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not found"})
		return
	}
	defer r.Body.Close()
	switch r.URL.Path {
	case "/api/v4/internal/allowed":
		h.allowed(w, r)
	case "/api/v4/internal/pre_receive":
		h.preReceive(w, r)
	case "/api/v4/internal/post_receive":
		h.postReceive(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not found"})
	}
}

func (h *Handler) allowed(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Action        string   `json:"action"`
		GLRepository  string   `json:"gl_repository"`
		Project       string   `json:"project"`
		Changes       string   `json:"changes"`
		Protocol      string   `json:"protocol"`
		RelativePath  string   `json:"relative_path"`
		UserID        string   `json:"user_id"`
		Username      string   `json:"username"`
		KeyID         string   `json:"key_id"`
		Env           string   `json:"env"`
		PushOptions   []string `json:"push_options"`
		ClientContext []byte   `json:"gitaly_client_context_bin"`
	}
	if !decodeBody(w, r, &request) {
		return
	}
	userID, err := strconv.ParseInt(request.UserID, 10, 64)
	if err != nil || userID <= 0 || request.Action != "git-receive-pack" || request.Protocol != "http" || request.RelativePath == "" {
		writeJSON(w, http.StatusOK, map[string]any{"status": false, "message": "Access denied"})
		return
	}
	project, err := h.projects.FindByRelativePath(r.Context(), request.RelativePath)
	if err == nil && request.GLRepository == fmt.Sprintf("project-%d", project.ID) {
		err = h.permissions.AuthorizeInternalWrite(r.Context(), userID, project)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": false, "message": "Access denied"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":             true,
		"gl_repository":      request.GLRepository,
		"gl_project_id":      project.ID,
		"gl_id":              "user-" + request.UserID,
		"git_config_options": []string{},
	})
}

func (h *Handler) preReceive(w http.ResponseWriter, r *http.Request) {
	var request struct {
		GLRepository string `json:"gl_repository"`
	}
	if !decodeBody(w, r, &request) {
		return
	}
	if !h.validRepository(r, request.GLRepository) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"reference_counter_increased": true})
}

func (h *Handler) postReceive(w http.ResponseWriter, r *http.Request) {
	var request struct {
		GLRepository  string   `json:"gl_repository"`
		Identifier    string   `json:"identifier"`
		Changes       string   `json:"changes"`
		PushOptions   []string `json:"push_options"`
		ClientContext []byte   `json:"gitaly_client_context_bin"`
	}
	if !decodeBody(w, r, &request) {
		return
	}
	if !h.validRepository(r, request.GLRepository) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reference_counter_decreased": true,
		"messages":                    []any{},
	})
}

func (h *Handler) validRepository(r *http.Request, glRepository string) bool {
	var id int64
	if _, err := fmt.Sscanf(glRepository, "project-%d", &id); err != nil || id <= 0 {
		return false
	}
	project, err := h.projects.FindByID(r.Context(), id)
	return err == nil && project.RepositoryState == "ready" && glRepository == fmt.Sprintf("project-%d", project.ID)
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Invalid request"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func IsNotFound(err error) bool {
	return errors.Is(err, projects.ErrNotFound) || errors.Is(err, permissions.ErrNotFound)
}
