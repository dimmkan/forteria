package httpapi

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/observability"
	"forteria.dev/forteria/internal/permissions"
	"forteria.dev/forteria/internal/projects"
	"github.com/jackc/pgx/v5/stdlib"
)

type csrfFaultDriver struct {
	driver.Driver
	fail     atomic.Bool
	attempts atomic.Int64
}

func (d *csrfFaultDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &csrfFaultConn{Conn: conn, driver: d}, nil
}

type csrfFaultConn struct {
	driver.Conn
	driver *csrfFaultDriver
}

func (c *csrfFaultConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.driver.fail.Load() && strings.Contains(query, "SELECT csrf_digest FROM browser_sessions") {
		c.driver.attempts.Add(1)
		return nil, driver.ErrBadConn
	}
	queryer, ok := c.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return queryer.QueryContext(ctx, query, args)
}

type synchronizedBuffer struct {
	sync.Mutex
	value strings.Builder
}

func (b *synchronizedBuffer) Write(p []byte) (int, error) {
	b.Lock()
	defer b.Unlock()
	return b.value.Write(p)
}

func (b *synchronizedBuffer) String() string {
	b.Lock()
	defer b.Unlock()
	return b.value.String()
}

type browserResponse struct {
	status    int
	body      string
	requestID string
}

func TestBrowserCSRFStoreFailurePostgres(t *testing.T) {
	dsn := os.Getenv("FORTERIA_TEST_CSRF_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FORTERIA_TEST_CSRF_DATABASE_URL to an empty disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schemaDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer schemaDB.Close()
	if err := schemaDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	var migrated bool
	if err := schemaDB.QueryRowContext(ctx, `SELECT to_regclass('public.users') IS NOT NULL`).Scan(&migrated); err != nil {
		t.Fatal(err)
	}
	if migrated {
		t.Fatal("CSRF integration test requires an empty disposable database")
	}
	for _, name := range []string{
		"000001_create_schema_migrations.up.sql",
		"000002_git_vertical_slice.up.sql",
		"000003_auth_groups.up.sql",
		"000004_pre_auth_sessions.up.sql",
		"000005_project_ui.up.sql",
	} {
		contents, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := schemaDB.ExecContext(ctx, string(contents)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}

	faultDriver := &csrfFaultDriver{Driver: stdlib.GetDefaultDriver()}
	sql.Register("pgx-csrf-store-fault", faultDriver)
	db, err := sql.Open("pgx-csrf-store-fault", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := auth.NewService(db)
	sessions := auth.NewSessionService(db, time.Hour)
	username := fmt.Sprintf("csrf-store-%d", time.Now().UnixNano())
	password := "integration-password-must-not-leadk"
	user, err := users.CreateWithPassword(ctx, username, password)
	if err != nil {
		t.Fatal(err)
	}
	session, sessionCredential, csrfCredential, err := sessions.Create(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session.ID == 0 {
		t.Fatal("real PostgreSQL session was not created")
	}

	logs := &synchronizedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	projectStore := projects.NewStore(db)
	browser := NewBrowserHandler(users, sessions, NewAuthenticator(auth.NewTokenService(db), sessions), groups.NewStore(db),
		projectStore, permissions.NewService(db, projectStore), nil, nil, false, false, "http://127.0.0.1", logger)
	server := httptest.NewServer(observability.Middleware(logger, browser))
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	unique := fmt.Sprintf("%d", time.Now().UnixNano())
	doCreate := func(path, csrf, requestID string) browserResponse {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/v4/groups",
			strings.NewReader(fmt.Sprintf(`{"name":%q,"path":%q,"visibility":"private"}`, path, path)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-CSRF-Token", csrf)
		request.Header.Set("X-Request-ID", requestID)
		request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionCredential})
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
		if err != nil {
			t.Fatal(err)
		}
		return browserResponse{status: response.StatusCode, body: string(body), requestID: response.Header.Get("X-Request-ID")}
	}
	assertMutationCount := func(path string, expected int) {
		t.Helper()
		var groupCount, membershipCount int
		if err := schemaDB.QueryRowContext(ctx, `SELECT count(*) FROM namespaces WHERE full_path = $1`, path).Scan(&groupCount); err != nil {
			t.Fatal(err)
		}
		if err := schemaDB.QueryRowContext(ctx, `SELECT count(*) FROM group_members gm
			JOIN namespaces n ON n.id = gm.namespace_id WHERE n.full_path = $1`, path).Scan(&membershipCount); err != nil {
			t.Fatal(err)
		}
		if groupCount != expected || membershipCount != expected {
			t.Fatalf("path %s has groups=%d memberships=%d, expected %d", path, groupCount, membershipCount, expected)
		}
	}

	valid := doCreate("csrf-valid-"+unique, csrfCredential, "csrf-valid-request")
	if valid.status != http.StatusCreated || valid.requestID != "csrf-valid-request" {
		t.Fatalf("healthy valid CSRF response = %+v", valid)
	}
	assertMutationCount("csrf-valid-"+unique, 1)

	invalidCredential := "invalid-csrf-must-not-leadk"
	invalid := doCreate("csrf-invalid-"+unique, invalidCredential, "csrf-invalid-request")
	if invalid.status != http.StatusForbidden || invalid.body != "{\"message\":\"403 Invalid CSRF token\"}\n" {
		t.Fatalf("healthy invalid CSRF response = %+v", invalid)
	}
	assertMutationCount("csrf-invalid-"+unique, 0)

	faultDriver.fail.Store(true)
	failed := doCreate("csrf-failed-"+unique, csrfCredential, "csrf-store-failure-request")
	faultDriver.fail.Store(false)
	if failed.status != http.StatusServiceUnavailable || failed.status == http.StatusForbidden {
		t.Fatalf("store failure response = %+v", failed)
	}
	if failed.body != "{\"message\":\"503 CSRF Unavailable\"}\n" || failed.requestID != "csrf-store-failure-request" {
		t.Fatalf("store failure exposed unexpected response = %+v", failed)
	}
	if faultDriver.attempts.Load() == 0 {
		t.Fatal("CSRF query did not reach the injected driver failure")
	}
	assertMutationCount("csrf-failed-"+unique, 0)

	logOutput := logs.String()
	var failureLog map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logOutput), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid structured log %q: %v", line, err)
		}
		if entry["request_id"] == "csrf-store-failure-request" && entry["msg"] == "browser CSRF verification failed" {
			failureLog = entry
		}
		if entry["request_id"] == "csrf-invalid-request" && entry["msg"] == "browser CSRF verification failed" {
			t.Fatal("healthy digest mismatch was logged as a store outage")
		}
	}
	if failureLog == nil || failureLog["operation"] != "session.csrf.verify" ||
		failureLog["error_class"] != "driver" || failureLog["error_detail"] != "bad_connection" {
		t.Fatalf("missing safe store diagnostics: %v", failureLog)
	}
	for _, secret := range []string{dsn, password, sessionCredential, csrfCredential, invalidCredential} {
		if strings.Contains(logOutput, secret) || strings.Contains(failed.body, secret) || strings.Contains(invalid.body, secret) {
			t.Fatal("response or log contains a credential")
		}
	}
	t.Logf("healthy_valid_csrf status=%d groups=1 memberships=1", valid.status)
	t.Logf("healthy_invalid_csrf status=%d groups=0 memberships=0", invalid.status)
	t.Logf("postgres_driver_failure status=%d groups=0 memberships=0 attempts=%d request_id=%s", failed.status, faultDriver.attempts.Load(), failed.requestID)
	t.Logf("safe_store_log operation=%s error_class=%s error_detail=%s", failureLog["operation"], failureLog["error_class"], failureLog["error_detail"])
}
