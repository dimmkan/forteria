package httpapi

import (
	"net/http"
	"strings"

	"forteria.dev/forteria/internal/githttp"
)

func NewRouter(health, browser, repository, internal, gitAuthorization http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v4/internal/"):
			internal.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/v4/projects/") && strings.Contains(r.URL.Path, "/repository/"):
			repository.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/auth/") || strings.HasPrefix(r.URL.Path, "/api/v4/"):
			browser.ServeHTTP(w, r)
		case githttp.IsGitHTTPPath(r.URL.Path):
			gitAuthorization.ServeHTTP(w, r)
		default:
			health.ServeHTTP(w, r)
		}
	})
}
