package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
)

type CheckFunc func(context.Context) error

type Dependency struct {
	Name  string
	Check CheckFunc
}

type HealthHandler struct {
	dependencies []Dependency
}

func NewHealthHandler(dependencies ...Dependency) http.Handler {
	return &HealthHandler{dependencies: dependencies}
}

func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/health/live":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case "/health/ready":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		h.ready(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	}
}

func (h *HealthHandler) ready(w http.ResponseWriter, r *http.Request) {
	statuses := make(map[string]string, len(h.dependencies))
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, dependency := range h.dependencies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := "ok"
			if err := dependency.Check(r.Context()); err != nil {
				status = "unavailable"
			}
			mu.Lock()
			statuses[dependency.Name] = status
			mu.Unlock()
		}()
	}
	wg.Wait()
	code := http.StatusOK
	status := "ready"
	for _, dependencyStatus := range statuses {
		if dependencyStatus != "ok" {
			code = http.StatusServiceUnavailable
			status = "not_ready"
			break
		}
	}
	writeJSON(w, code, map[string]any{"status": status, "dependencies": statuses})
}

func methodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", http.MethodGet)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
