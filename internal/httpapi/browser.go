package httpapi

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
	"forteria.dev/forteria/internal/repositories"
)

type BrowserHandler struct {
	users         *auth.Service
	sessions      *auth.SessionService
	authenticator *Authenticator
	groups        *groups.Store
	projects      *projects.Store
	permissions   *permissions.Service
	lifecycle     *repositories.Lifecycle
	throttle      *auth.LoginThrottle
	signupEnabled bool
	secureCookies bool
}

func NewBrowserHandler(users *auth.Service, sessions *auth.SessionService, authenticator *Authenticator, groupStore *groups.Store,
	projectStore *projects.Store, permissionService *permissions.Service, lifecycle *repositories.Lifecycle,
	signupEnabled, secureCookies bool) *BrowserHandler {
	return &BrowserHandler{users: users, sessions: sessions, authenticator: authenticator, groups: groupStore,
		projects: projectStore, permissions: permissionService, lifecycle: lifecycle, throttle: auth.NewLoginThrottle(),
		signupEnabled: signupEnabled, secureCookies: secureCookies}
}

func (h *BrowserHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, status := h.authenticator.Authenticate(r)
	if status != 0 {
		writeAPIError(w, status, http.StatusText(status))
		return
	}
	if r.URL.Path != "/auth/login" && r.URL.Path != "/auth/register" && !h.authenticator.VerifyCSRF(r, actor) {
		writeAPIError(w, http.StatusForbidden, "403 Invalid CSRF token")
		return
	}
	switch {
	case r.URL.Path == "/auth/config" && r.Method == http.MethodGet:
		writeAPIJSON(w, http.StatusOK, map[string]bool{"signup_enabled": h.signupEnabled})
	case r.URL.Path == "/auth/register" && r.Method == http.MethodPost:
		h.register(w, r)
	case r.URL.Path == "/auth/login" && r.Method == http.MethodPost:
		h.login(w, r, actor)
	case r.URL.Path == "/auth/logout" && r.Method == http.MethodPost:
		h.logout(w, r, actor)
	case r.URL.Path == "/auth/csrf" && r.Method == http.MethodGet:
		h.csrf(w, r, actor)
	case r.URL.Path == "/api/v4/user" && r.Method == http.MethodGet:
		h.currentUser(w, r, actor)
	case r.URL.Path == "/api/v4/namespaces" && r.Method == http.MethodGet:
		if !requireActor(w, actor) {
			return
		}
		result, err := h.projects.ListAccessibleNamespaces(r.Context(), actor.UserID)
		if err != nil {
			writeAPIError(w, http.StatusServiceUnavailable, "503 Namespaces Unavailable")
			return
		}
		writeAPIJSON(w, http.StatusOK, result)
	case r.URL.Path == "/api/v4/groups" || strings.HasPrefix(r.URL.Path, "/api/v4/groups/"):
		h.serveGroups(w, r, actor)
	case r.URL.Path == "/api/v4/projects" || strings.HasPrefix(r.URL.Path, "/api/v4/projects/"):
		h.serveProjects(w, r, actor)
	default:
		writeAPIError(w, http.StatusNotFound, "404 Not Found")
	}
}

func (h *BrowserHandler) register(w http.ResponseWriter, r *http.Request) {
	if !h.signupEnabled {
		writeAPIError(w, http.StatusForbidden, "403 Sign-up is disabled")
		return
	}
	var request struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	user, err := h.users.Register(r.Context(), request.Username, request.Email, request.Name, request.Password)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeAPIJSON(w, http.StatusCreated, user)
}

func (h *BrowserHandler) login(w http.ResponseWriter, r *http.Request, previous *auth.Actor) {
	var request struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		Next     string `json:"next"`
	}
	if !decodeJSON(w, r, &request) {
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	throttleKey := host + "|" + strings.ToLower(strings.TrimSpace(request.Login))
	if retry, allowed := h.throttle.Allow(throttleKey); !allowed {
		w.Header().Set("Retry-After", "60")
		_ = retry
		writeAPIError(w, http.StatusTooManyRequests, "429 Too many login attempts")
		return
	}
	user, err := h.users.AuthenticatePassword(r.Context(), request.Login, request.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		h.throttle.Fail(throttleKey)
		writeAPIError(w, http.StatusUnauthorized, "401 Invalid login or password")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Authentication Unavailable")
		return
	}
	h.throttle.Reset(throttleKey)
	if previous != nil && previous.Browser {
		_ = h.sessions.Revoke(r.Context(), previous.SessionID)
	}
	session, token, csrf, err := h.sessions.Create(r.Context(), user.ID)
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Session Unavailable")
		return
	}
	h.setSessionCookie(w, token, session.ExpiresAt, int(time.Until(session.ExpiresAt).Seconds()))
	writeAPIJSON(w, http.StatusOK, struct {
		auth.User
		CSRFToken string `json:"csrf_token"`
		Next      string `json:"next"`
	}{User: user, CSRFToken: csrf, Next: safeLocalNext(request.Next)})
}

func (h *BrowserHandler) logout(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if !requireActor(w, actor) {
		return
	}
	if !actor.Browser {
		writeAPIError(w, http.StatusForbidden, "403 Browser session required")
		return
	}
	if err := h.sessions.Revoke(r.Context(), actor.SessionID); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "503 Session Unavailable")
		return
	}
	h.setSessionCookie(w, "", time.Unix(1, 0), -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *BrowserHandler) csrf(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if !requireActor(w, actor) {
		return
	}
	if !actor.Browser {
		writeAPIError(w, http.StatusForbidden, "403 Browser session required")
		return
	}
	token, err := h.sessions.NewCSRF(r.Context(), actor.SessionID)
	if err != nil {
		writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"csrf_token": token})
}

func (h *BrowserHandler) currentUser(w http.ResponseWriter, r *http.Request, actor *auth.Actor) {
	if !requireActor(w, actor) {
		return
	}
	user, err := h.users.CurrentUser(r.Context(), actor.UserID)
	if err != nil {
		writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
		return
	}
	writeAPIJSON(w, http.StatusOK, user)
}

func (h *BrowserHandler) setSessionCookie(w http.ResponseWriter, value string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Value: value, Path: "/", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, Secure: h.secureCookies, SameSite: http.SameSiteLaxMode,
	})
}

func requireActor(w http.ResponseWriter, actor *auth.Actor) bool {
	if actor != nil {
		return true
	}
	writeAPIError(w, http.StatusUnauthorized, "401 Unauthorized")
	return false
}

func writeUserError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrConflict):
		writeAPIError(w, http.StatusConflict, "409 Username, email or namespace already exists")
	case errors.Is(err, auth.ErrInvalidInput):
		writeAPIError(w, http.StatusBadRequest, "400 Invalid user attributes")
	default:
		writeAPIError(w, http.StatusServiceUnavailable, "503 Registration Unavailable")
	}
}
