package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestRepositoryRoute(t *testing.T) {
	requestPath := httptest.NewRequest("GET", "/api/v4/projects/42/repository/files/docs%2FREADME.md/raw", nil).URL.Path
	id, route, ok := repositoryRoute(requestPath)
	if !ok || id != 42 || route != "files/docs/README.md/raw" {
		t.Fatalf("unexpected route: %d %q %v", id, route, ok)
	}
	if _, _, ok := repositoryRoute("/api/v4/projects/not-a-number/repository/tree"); ok {
		t.Fatal("invalid project id accepted")
	}
}

func TestDecodedRepositoryPathValidation(t *testing.T) {
	for _, value := range []string{"README.md", "docs/100%.txt", "literal%2Fname.txt", "unicode/файл #?.txt"} {
		if !validDecodedRepositoryPath(value, false) {
			t.Fatalf("valid decoded path rejected: %q", value)
		}
	}
	for _, value := range []string{"../secret", "docs/../../secret", "/absolute", "docs/", "docs\\secret"} {
		if validDecodedRepositoryPath(value, false) {
			t.Fatalf("unsafe decoded path accepted: %q", value)
		}
	}
}

func TestRepositoryPathValidation(t *testing.T) {
	for _, value := range []string{"README.md", "docs/README.md", "space directory/file.txt"} {
		if !validRepositoryPath(value, false) {
			t.Fatalf("valid path rejected: %q", value)
		}
	}
	for _, value := range []string{"../secret", "docs/../../secret", "/absolute", "docs/", "%2e%2e/secret", "docs%2F..%2Fsecret"} {
		if validRepositoryPath(value, false) {
			t.Fatalf("unsafe path accepted: %q", value)
		}
	}
}
