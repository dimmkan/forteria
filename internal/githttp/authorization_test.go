package githttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseRequest(t *testing.T) {
	tests := []struct {
		name   string
		method string
		target string
		action string
		valid  bool
	}{
		{name: "upload refs", method: http.MethodGet, target: "/alice/demo.git/info/refs?service=git-upload-pack", action: "git-upload-pack", valid: true},
		{name: "nested group refs", method: http.MethodGet, target: "/Root/Sub.Group/nested/demo.git/info/refs?service=git-upload-pack", action: "git-upload-pack", valid: true},
		{name: "nested group receive", method: http.MethodPost, target: "/root/sub/nested/demo.git/git-receive-pack", action: "git-receive-pack", valid: true},
		{name: "receive refs", method: http.MethodGet, target: "/alice/demo.git/info/refs?service=git-receive-pack", action: "git-receive-pack", valid: true},
		{name: "upload", method: http.MethodPost, target: "/alice/demo.git/git-upload-pack", action: "git-upload-pack", valid: true},
		{name: "encoded slash", method: http.MethodPost, target: "/alice%2Fother/demo.git/git-upload-pack", valid: false},
		{name: "traversal", method: http.MethodPost, target: "/alice/../demo.git/git-upload-pack", valid: false},
		{name: "physical path", method: http.MethodPost, target: "/@forteria/abcdef.git/git-upload-pack", valid: false},
		{name: "wrong service", method: http.MethodGet, target: "/alice/demo.git/info/refs?service=other", valid: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(test.method, test.target, nil)
			_, _, action, valid := parseRequest(r)
			if valid != test.valid || action != test.action {
				t.Fatalf("got action %q, valid %v", action, valid)
			}
		})
	}
}
