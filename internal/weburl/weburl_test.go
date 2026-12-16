package weburl

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		want  string
	}{
		{name: "https", value: "https://git.example.com", want: "https://git.example.com"},
		{name: "explicit port and trailing slash", value: "http://127.0.0.1:18080/", want: "http://127.0.0.1:18080"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := Normalize(test.value)
			if err != nil || got != test.want {
				t.Fatalf("Normalize(%q) = %q, %v; want %q", test.value, got, err, test.want)
			}
		})
	}
	for _, value := range []string{
		"", "example.com", "ftp://example.com", "https:///missing", "https://user:password@example.com",
		"https://example.com/?x=1", "https://example.com/#fragment", "https://example.com/subpath", "https://example.com/subpath/",
	} {
		t.Run("reject "+value, func(t *testing.T) {
			if _, err := Normalize(value); err == nil || !strings.Contains(err.Error(), "FORTERIA_EXTERNAL_URL") {
				t.Fatalf("Normalize(%q) accepted: %v", value, err)
			}
		})
	}
}

func TestProjectURLs(t *testing.T) {
	builder := NewBuilder("https://git.example.com")
	fullPath := "group/проект/100% #?"
	if got, want := builder.Project(fullPath, false), "https://git.example.com/group/%D0%BF%D1%80%D0%BE%D0%B5%D0%BA%D1%82/100%25%20%23%3F"; got != want {
		t.Fatalf("web URL = %q, want %q", got, want)
	}
	if got, want := builder.Project(fullPath, true), "https://git.example.com/group/%D0%BF%D1%80%D0%BE%D0%B5%D0%BA%D1%82/100%25%20%23%3F.git"; got != want {
		t.Fatalf("clone URL = %q, want %q", got, want)
	}
}
