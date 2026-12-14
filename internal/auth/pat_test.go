package auth

import "testing"

func TestRepositoryScopes(t *testing.T) {
	read := &Actor{Scopes: map[string]bool{ScopeReadRepository: true}}
	if !read.CanReadRepository() || read.CanWriteRepository() {
		t.Fatal("read scope has incorrect capabilities")
	}
	write := &Actor{Scopes: map[string]bool{ScopeWriteRepository: true}}
	if !write.CanReadRepository() || !write.CanWriteRepository() {
		t.Fatal("write scope must include read")
	}
	if (*Actor)(nil).CanReadRepository() {
		t.Fatal("anonymous actor has repository scope")
	}
}

func TestNormalizeScopes(t *testing.T) {
	scopes, err := normalizeScopes([]string{ScopeWriteRepository, ScopeReadRepository, ScopeWriteRepository})
	if err != nil || len(scopes) != 2 || scopes[0] != ScopeReadRepository || scopes[1] != ScopeWriteRepository {
		t.Fatalf("unexpected normalized scopes: %v, %v", scopes, err)
	}
	if _, err := normalizeScopes([]string{"api"}); err == nil {
		t.Fatal("unsupported scope accepted")
	}
}
