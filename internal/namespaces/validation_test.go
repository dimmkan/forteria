package namespaces

import "testing"

func TestPathsFollowBaselineSubset(t *testing.T) {
	for _, value := range []string{"Alice", "group.name", "group_name", "a-b", "aa"} {
		if !ValidPath(value, true) {
			t.Fatalf("valid namespace path rejected: %q", value)
		}
	}
	for _, value := range []string{"группа", "a", "-bad", "bad-", "bad.", "bad.git", "bad.atom", "a/b", ""} {
		if ValidPath(value, true) {
			t.Fatalf("invalid namespace path accepted: %q", value)
		}
	}
	if !ValidPath("a", false) {
		t.Fatal("single-character project path must remain supported")
	}
}

func TestVisibility(t *testing.T) {
	if !VisibilityAllowed("private", "public") || VisibilityAllowed("public", "private") || VisibilityAllowed("public", "internal") {
		t.Fatal("visibility inheritance is incorrect")
	}
}
