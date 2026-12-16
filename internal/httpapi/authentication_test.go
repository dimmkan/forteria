package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"forteria.dev/forteria/internal/auth"
)

func TestSafeLocalNext(t *testing.T) {
	for _, value := range []string{"/groups", "/projects/new?visibility=private"} {
		if got := safeLocalNext(value); got != value {
			t.Fatalf("safe next changed: %q", got)
		}
	}
	for _, value := range []string{"https://example.com", "//example.com", "/\\example.com", "javascript:alert(1)", ""} {
		if got := safeLocalNext(value); got != "/" {
			t.Fatalf("unsafe next accepted: %q => %q", value, got)
		}
	}
}

func TestPATRoutePolicyDefaultDeny(t *testing.T) {
	authenticator := NewAuthenticator(nil, nil)
	denied := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v4/user"},
		{http.MethodGet, "/api/v4/namespaces"},
		{http.MethodGet, "/api/v4/groups"},
		{http.MethodPost, "/api/v4/groups"},
		{http.MethodPut, "/api/v4/groups/1"},
		{http.MethodDelete, "/api/v4/groups/1"},
		{http.MethodGet, "/api/v4/groups/1/members"},
		{http.MethodPost, "/api/v4/groups/1/members"},
		{http.MethodPut, "/api/v4/groups/1/members/2"},
		{http.MethodDelete, "/api/v4/groups/1/members/2"},
		{http.MethodPost, "/api/v4/projects"},
		{http.MethodGet, "/api/v4/projects"},
		{http.MethodGet, "/api/v4/projects/1"},
		{http.MethodPut, "/api/v4/projects/1"},
		{http.MethodDelete, "/api/v4/projects/1"},
		{http.MethodGet, "/api/v4/projects/1/members"},
		{http.MethodPost, "/api/v4/projects/1/members"},
		{http.MethodPut, "/api/v4/projects/1/members/2"},
		{http.MethodDelete, "/api/v4/projects/1/members/2"},
		{http.MethodGet, "/api/v4/future-general-route"},
		{http.MethodPost, "/api/v4/projects/1/repository/branches"},
		{http.MethodGet, "/api/v4/projects/1/repository/unknown"},
		{http.MethodGet, "/auth/csrf"},
	}
	for _, scope := range []string{auth.ScopeReadRepository, auth.ScopeWriteRepository} {
		actor := &auth.Actor{TokenID: 1, Scopes: map[string]bool{scope: true}}
		for _, test := range denied {
			t.Run(scope+"/"+test.method+test.path, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(test.method, test.path, nil)
				if authenticator.AuthorizeRoute(recorder, request, actor) {
					t.Fatal("repository-only PAT route was allowed")
				}
				if recorder.Code != http.StatusForbidden || recorder.Body.String() != "{\"message\":\"insufficient_scope\"}\n" {
					t.Fatalf("unexpected response: %d %s", recorder.Code, recorder.Body.String())
				}
			})
		}
	}
}

func TestPATRoutePolicyRepositoryRead(t *testing.T) {
	authenticator := NewAuthenticator(nil, nil)
	paths := []string{
		"/api/v4/projects/1/repository/branches",
		"/api/v4/projects/1/repository/tags",
		"/api/v4/projects/1/repository/tree",
		"/api/v4/projects/1/repository/commits",
		"/api/v4/projects/1/repository/commits/0123456789abcdef",
		"/api/v4/projects/1/repository/files/docs/README.md/raw",
		"/api/v4/projects/1/repository/files/docs/README.md/metadata",
		"/api/v4/projects/1/repository/files/literal%252Fname.txt/raw",
	}
	for _, scope := range []string{auth.ScopeReadRepository, auth.ScopeWriteRepository} {
		actor := &auth.Actor{TokenID: 1, Scopes: map[string]bool{scope: true}}
		for _, path := range paths {
			if !authenticator.AuthorizeRoute(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil), actor) {
				t.Fatalf("%s did not allow %s", scope, path)
			}
		}
	}
	if authenticator.AuthorizeRoute(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, paths[0], nil), &auth.Actor{TokenID: 1, Scopes: map[string]bool{}}) {
		t.Fatal("PAT without repository scope was allowed")
	}
	if !authenticator.AuthorizeRoute(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v4/groups", nil), &auth.Actor{Browser: true}) {
		t.Fatal("browser session was rejected before role authorization")
	}
	if !authenticator.AuthorizeRoute(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v4/groups", nil), nil) {
		t.Fatal("anonymous request was rejected before route authentication")
	}
}
