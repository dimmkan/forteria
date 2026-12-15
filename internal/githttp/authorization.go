package githttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/internalapi"
	"forteria.dev/forteria/internal/namespaces"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
)

const WorkhorseContentType = "application/vnd.gitlab-workhorse+json"

type AuthorizationHandler struct {
	projects    *projects.Store
	tokens      *auth.TokenService
	permissions *permissions.Service
	gitaly      *gitaly.Client
	verifier    *internalapi.Verifier
}

func NewAuthorizationHandler(store *projects.Store, tokens *auth.TokenService, permissionService *permissions.Service, client *gitaly.Client, verifier *internalapi.Verifier) *AuthorizationHandler {
	return &AuthorizationHandler{projects: store, tokens: tokens, permissions: permissionService, gitaly: client, verifier: verifier}
}

func (h *AuthorizationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.verifier.VerifyWorkhorse(r.Header.Get("Gitlab-Workhorse-Api-Request")) {
		writeError(w, http.StatusNotFound)
		return
	}
	namespace, projectPath, action, ok := parseRequest(r)
	if !ok {
		writeError(w, http.StatusNotFound)
		return
	}
	actor, statusCode := h.authenticate(r)
	if statusCode != 0 {
		writeError(w, statusCode)
		return
	}
	project, err := h.projects.FindByPath(r.Context(), namespace, projectPath)
	if errors.Is(err, projects.ErrNotFound) {
		if actor == nil {
			writeError(w, http.StatusUnauthorized)
		} else {
			writeError(w, http.StatusNotFound)
		}
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable)
		return
	}
	if action == "git-receive-pack" {
		err = h.permissions.AuthorizeWrite(r.Context(), actor, project)
	} else {
		err = h.permissions.AuthorizeRead(r.Context(), actor, project)
	}
	if err != nil {
		switch {
		case errors.Is(err, permissions.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized)
		case errors.Is(err, permissions.ErrForbidden):
			writeError(w, http.StatusForbidden)
		case errors.Is(err, permissions.ErrNotFound):
			writeError(w, http.StatusNotFound)
		default:
			writeError(w, http.StatusServiceUnavailable)
		}
		return
	}
	glID := ""
	glUsername := ""
	if actor != nil {
		glID = fmt.Sprintf("user-%d", actor.UserID)
		glUsername = actor.Username
	}
	glRepository := fmt.Sprintf("project-%d", project.ID)
	metadata := map[string]string{}
	if actor != nil {
		metadata["user_id"] = glID
		metadata["username"] = glUsername
	}
	response := struct {
		GLID             string `json:"GL_ID"`
		GLUsername       string `json:"GL_USERNAME"`
		GLRepository     string `json:"GL_REPOSITORY"`
		ProjectID        int64
		RootNamespaceID  int64
		GitConfigOptions []string
		GitalyServer     gitalyServer
		Repository       *gitalypb.Repository
		ShowAllRefs      bool
		NeedAudit        bool
	}{
		GLID:             glID,
		GLUsername:       glUsername,
		GLRepository:     glRepository,
		ProjectID:        project.ID,
		RootNamespaceID:  project.RootNamespaceID,
		GitConfigOptions: []string{},
		GitalyServer: gitalyServer{
			Address:      h.gitaly.Address(),
			Token:        h.gitaly.Token(),
			CallMetadata: metadata,
		},
		Repository:  h.gitaly.Repository(project.StorageName, project.RelativePath, glRepository, namespace+"/"+project.Path),
		ShowAllRefs: true,
		NeedAudit:   false,
	}
	w.Header().Set("Content-Type", WorkhorseContentType)
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(response)
}

type gitalyServer struct {
	Address      string            `json:"address"`
	Token        string            `json:"token"`
	CallMetadata map[string]string `json:"call_metadata"`
}

func (h *AuthorizationHandler) authenticate(r *http.Request) (*auth.Actor, int) {
	for _, key := range []string{"private_token", "access_token", "token"} {
		if r.URL.Query().Has(key) {
			return nil, http.StatusUnauthorized
		}
	}
	if r.Header.Get("Authorization") == "" {
		return nil, 0
	}
	username, secret, ok := r.BasicAuth()
	if !ok {
		return nil, http.StatusUnauthorized
	}
	actor, err := h.tokens.Authenticate(r.Context(), username, secret)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return nil, http.StatusUnauthorized
	}
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	return actor, 0
}

func parseRequest(r *http.Request) (string, string, string, bool) {
	escaped := strings.ToLower(r.URL.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(escaped, "%00") || strings.Contains(r.URL.Path, "\\") {
		return "", "", "", false
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	var action string
	var repositoryParts []string
	switch {
	case r.Method == http.MethodGet && len(parts) >= 4 && parts[len(parts)-2] == "info" && parts[len(parts)-1] == "refs":
		action = r.URL.Query().Get("service")
		repositoryParts = parts[:len(parts)-2]
		if len(r.URL.Query()["service"]) != 1 {
			return "", "", "", false
		}
	case r.Method == http.MethodPost && len(parts) >= 3 && (parts[len(parts)-1] == "git-upload-pack" || parts[len(parts)-1] == "git-receive-pack"):
		action = parts[len(parts)-1]
		repositoryParts = parts[:len(parts)-1]
	default:
		return "", "", "", false
	}
	if len(repositoryParts) < 2 || (action != "git-upload-pack" && action != "git-receive-pack") {
		return "", "", "", false
	}
	for _, part := range repositoryParts {
		if part == "." || part == ".." {
			return "", "", "", false
		}
	}
	projectPart := repositoryParts[len(repositoryParts)-1]
	if !strings.HasSuffix(projectPart, ".git") {
		return "", "", "", false
	}
	projectPath := strings.TrimSuffix(projectPart, ".git")
	if !namespaces.ValidPath(projectPath, false) {
		return "", "", "", false
	}
	for _, part := range repositoryParts[:len(repositoryParts)-1] {
		if !namespaces.ValidPath(part, false) {
			return "", "", "", false
		}
	}
	return strings.Join(repositoryParts[:len(repositoryParts)-1], "/"), projectPath, action, true
}

func writeError(w http.ResponseWriter, code int) {
	if code == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Basic realm="Forteria", charset="UTF-8"`)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, http.StatusText(code), code)
}

func IsGitHTTPPath(path string) bool {
	return strings.HasSuffix(path, "/info/refs") || strings.HasSuffix(path, "/git-upload-pack") || strings.HasSuffix(path, "/git-receive-pack")
}
