package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	resp := httptest.NewRecorder()
	NewHealthHandler().ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d", resp.Code)
	}
}

func TestReady(t *testing.T) {
	check := func(context.Context) error { return nil }
	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	resp := httptest.NewRecorder()
	NewHealthHandler(Dependency{Name: "database", Check: check}).ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
}

func TestNotReady(t *testing.T) {
	checks := []Dependency{
		{Name: "database", Check: func(context.Context) error { return errors.New("down") }},
		{Name: "gitaly", Check: func(context.Context) error { return nil }},
	}
	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	resp := httptest.NewRecorder()
	NewHealthHandler(checks...).ServeHTTP(resp, req)
	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", resp.Code)
	}
	var body struct {
		Status       string            `json:"status"`
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "not_ready" || body.Dependencies["database"] != "unavailable" || body.Dependencies["gitaly"] != "ok" {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestChecksRunConcurrently(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	check := func(context.Context) error {
		started <- struct{}{}
		<-release
		return nil
	}
	done := make(chan struct{})
	go func() {
		NewHealthHandler(
			Dependency{Name: "one", Check: check},
			Dependency{Name: "two", Check: check},
		).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health/ready", nil))
		close(done)
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("checks did not run concurrently")
		}
	}
	close(release)
	<-done
}
