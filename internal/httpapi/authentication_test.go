package httpapi

import "testing"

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
