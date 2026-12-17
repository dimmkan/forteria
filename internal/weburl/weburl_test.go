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
		{name: "https without port", value: "https://git.example.com", want: "https://git.example.com"},
		{name: "port 1", value: "https://git.example.com:1", want: "https://git.example.com:1"},
		{name: "port 80", value: "https://git.example.com:80", want: "https://git.example.com:80"},
		{name: "port 443", value: "https://git.example.com:443", want: "https://git.example.com:443"},
		{name: "port 65535", value: "https://git.example.com:65535", want: "https://git.example.com:65535"},
		{name: "IPv4 and trailing slash", value: "http://127.0.0.1:18080/", want: "http://127.0.0.1:18080"},
		{name: "bracketed IPv6", value: "https://[2001:db8::1]", want: "https://[2001:db8::1]"},
		{name: "bracketed IPv6 and port", value: "https://[2001:db8::1]:443/", want: "https://[2001:db8::1]:443"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := Normalize(test.value)
			if err != nil || got != test.want {
				t.Fatalf("Normalize(%q) = %q, %v; want %q", test.value, got, err, test.want)
			}
		})
	}
	for _, test := range []struct {
		name      string
		value     string
		wantError string
	}{
		{name: "empty", value: "", wantError: "FORTERIA_EXTERNAL_URL"},
		{name: "relative", value: "example.com", wantError: "FORTERIA_EXTERNAL_URL"},
		{name: "scheme", value: "ftp://example.com", wantError: "FORTERIA_EXTERNAL_URL"},
		{name: "hostname", value: "https:///missing", wantError: "FORTERIA_EXTERNAL_URL"},
		{name: "userinfo", value: "https://user:password@example.com", wantError: "must not contain userinfo"},
		{name: "query", value: "https://example.com/?x=1", wantError: "query or fragment"},
		{name: "fragment", value: "https://example.com/#fragment", wantError: "query or fragment"},
		{name: "path", value: "https://example.com/subpath", wantError: "path-based deployment"},
		{name: "trailing path slash", value: "https://example.com/subpath/", wantError: "path-based deployment"},
		{name: "zero port", value: "https://git.example.com:0", wantError: "invalid external URL port"},
		{name: "port 65536", value: "https://git.example.com:65536", wantError: "invalid external URL port"},
		{name: "port 99999", value: "https://git.example.com:99999", wantError: "invalid external URL port"},
		{name: "empty port", value: "https://git.example.com:", wantError: "invalid external URL port"},
		{name: "negative port", value: "https://git.example.com:-1", wantError: "invalid external URL port"},
		{name: "signed port", value: "https://git.example.com:+80", wantError: "invalid external URL port"},
		{name: "alpha port", value: "https://git.example.com:abc", wantError: "invalid external URL port"},
		{name: "numeric prefix port", value: "https://git.example.com:80abc", wantError: "invalid external URL port"},
		{name: "leading whitespace port", value: "https://git.example.com: 80", wantError: "invalid external URL port"},
		{name: "trailing whitespace port", value: "https://git.example.com:80 ", wantError: "invalid external URL port"},
		{name: "tab port", value: "https://git.example.com:\t80", wantError: "invalid external URL port"},
		{name: "multiple hostname colons", value: "https://git.example.com:80:90", wantError: "invalid external URL port"},
		{name: "multiple IPv4 colons", value: "https://127.0.0.1:80:90", wantError: "invalid external URL port"},
		{name: "unbracketed IPv6", value: "https://2001:db8::1", wantError: "invalid external URL port"},
		{name: "unbracketed IPv6 port", value: "https://2001:db8::1:443", wantError: "invalid external URL port"},
		{name: "unterminated IPv6", value: "https://[2001:db8::1", wantError: "FORTERIA_EXTERNAL_URL"},
		{name: "IPv6 empty port", value: "https://[2001:db8::1]:", wantError: "invalid external URL port"},
		{name: "IPv6 excessive port", value: "https://[2001:db8::1]:65536", wantError: "invalid external URL port"},
		{name: "IPv6 alpha port", value: "https://[2001:db8::1]:abc", wantError: "invalid external URL port"},
		{name: "IPv6 missing port colon", value: "https://[2001:db8::1]443", wantError: "invalid external URL port"},
		{name: "IPv6 multiple colons", value: "https://[2001:db8::1]:80:90", wantError: "invalid external URL port"},
		{name: "userinfo malformed port", value: "https://user:review-secret@example.com:99999", wantError: "invalid external URL port"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Normalize(test.value)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("Normalize(%q) error = %v; want substring %q", test.value, err, test.wantError)
			}
			if strings.Contains(err.Error(), "review-secret") || strings.Contains(err.Error(), "password") {
				t.Fatalf("error contains credentials: %v", err)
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
