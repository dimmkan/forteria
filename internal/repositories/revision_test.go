package repositories

import "testing"

func TestParseRevisionAllowlist(t *testing.T) {
	for _, test := range []struct {
		name    string
		value   string
		refType string
		want    revisionSelector
	}{
		{name: "omitted"},
		{name: "short branch", value: "main", want: revisionSelector{name: "main"}},
		{name: "slash branch", value: "feature/nested", refType: "branch", want: revisionSelector{kind: "heads", name: "feature/nested"}},
		{name: "qualified branch", value: "refs/heads/feature/nested", want: revisionSelector{kind: "heads", name: "feature/nested"}},
		{name: "qualified tag", value: "refs/tags/release/v1", refType: "tag", want: revisionSelector{kind: "tags", name: "release/v1"}},
		{name: "unicode branch", value: "ветка/тест", want: revisionSelector{name: "ветка/тест"}},
		{name: "hex branch candidate", value: "01234567", want: revisionSelector{name: "01234567"}},
		{name: "full commit", value: "0123456789abcdef0123456789ABCDEF01234567", want: revisionSelector{kind: "commit", name: "0123456789abcdef0123456789ABCDEF01234567"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseRevision(test.value, test.refType)
			if err != nil || got != test.want {
				t.Fatalf("parseRevision(%q, %q) = %+v, %v; want %+v", test.value, test.refType, got, err, test.want)
			}
		})
	}
}

func TestParseRevisionRejectsArbitraryRevisions(t *testing.T) {
	for _, value := range []string{
		"refs/review2-hidden/secret", "refs/remotes/origin/main", "refs/pull/1/head", "refs/merge-requests/1/head",
		"refs/changes/1", "refs/notes/hidden", "refs/bisect/bad", "refs/worktree/private", "HEAD~1", "HEAD^",
		"main^{commit}", "main:README.md", "main@{1}", ":/text", "../secret", "main..other",
		"refs/heads/main\x00", "refs/heads/main\n", "refs/heads//main", "refs/heads/.hidden", "refs/heads/main.lock",
	} {
		t.Run(value, func(t *testing.T) {
			if _, err := parseRevision(value, ""); err == nil {
				t.Fatalf("arbitrary revision accepted: %q", value)
			}
		})
	}
	if _, err := parseRevision("refs/heads/main", "tag"); err == nil {
		t.Fatal("contradictory ref_type accepted")
	}
	if _, err := parseRevision("main", "unknown"); err == nil {
		t.Fatal("unknown ref_type accepted")
	}
}
