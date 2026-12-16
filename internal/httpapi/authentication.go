package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"forteria.dev/forteria/internal/auth"
)

type Authenticator struct {
	tokens   *auth.TokenService
	sessions *auth.SessionService
}

func NewAuthenticator(tokens *auth.TokenService, sessions *auth.SessionService) *Authenticator {
	return &Authenticator{tokens: tokens, sessions: sessions}
}

func (a *Authenticator) Authenticate(r *http.Request) (*auth.Actor, int) {
	for _, key := range []string{"private_token", "access_token", "token", "session", "session_token"} {
		if r.URL.Query().Has(key) {
			return nil, http.StatusBadRequest
		}
	}
	if secret := r.Header.Get("PRIVATE-TOKEN"); secret != "" {
		actor, err := a.tokens.AuthenticateToken(r.Context(), secret)
		if errors.Is(err, auth.ErrInvalidCredentials) {
			return nil, http.StatusUnauthorized
		}
		if err != nil {
			return nil, http.StatusServiceUnavailable
		}
		return actor, 0
	}
	cookie, err := r.Cookie(auth.SessionCookieName)
	if errors.Is(err, http.ErrNoCookie) {
		return nil, 0
	}
	if err != nil {
		return nil, http.StatusUnauthorized
	}
	actor, _, err := a.sessions.Authenticate(r.Context(), cookie.Value)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return nil, 0
	}
	if err != nil {
		return nil, http.StatusServiceUnavailable
	}
	return actor, 0
}

func (a *Authenticator) AuthorizeRoute(w http.ResponseWriter, r *http.Request, actor *auth.Actor) bool {
	if actor == nil || actor.Browser {
		return true
	}
	if r.Method == http.MethodGet && repositoryPATReadRoute(r.URL.Path) && actor.CanReadRepository() {
		return true
	}
	writeAPIError(w, http.StatusForbidden, "insufficient_scope")
	return false
}

func repositoryPATReadRoute(requestPath string) bool {
	_, route, ok := repositoryRoute(requestPath)
	if !ok {
		return false
	}
	switch route {
	case "branches", "tags", "tree", "commits":
		return true
	}
	if strings.HasPrefix(route, "commits/") && validSinglePathPart(strings.TrimPrefix(route, "commits/")) {
		return true
	}
	if strings.HasPrefix(route, "files/") && strings.HasSuffix(route, "/raw") {
		filePath := strings.TrimSuffix(strings.TrimPrefix(route, "files/"), "/raw")
		return validDecodedRepositoryPath(filePath, false)
	}
	if strings.HasPrefix(route, "files/") && strings.HasSuffix(route, "/metadata") {
		filePath := strings.TrimSuffix(strings.TrimPrefix(route, "files/"), "/metadata")
		return validDecodedRepositoryPath(filePath, false)
	}
	return false
}

func (a *Authenticator) VerifyCSRF(r *http.Request, actor *auth.Actor) bool {
	if actor == nil || !actor.Browser || !isMutating(r.Method) {
		return true
	}
	token := r.Header.Get("X-CSRF-Token")
	return a.sessions.VerifyCSRF(r.Context(), actor.SessionID, token) == nil
}

func isMutating(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeAPIError(w, http.StatusBadRequest, "400 Invalid JSON request")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeAPIError(w, http.StatusBadRequest, "400 Invalid JSON request")
		return false
	}
	return true
}

func safeLocalNext(value string) string {
	if value == "" || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.Contains(value, "\\") || strings.ContainsAny(value, "\r\n") {
		return "/"
	}
	return value
}
