package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/projects"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type lifecycleIntegrationEnvironment struct {
	db      *sql.DB
	gitaly  *gitaly.Client
	store   *projects.Store
	counter atomic.Int64
}

var lifecycleIntegrationSchema struct {
	once sync.Once
	err  error
}

func newLifecycleIntegrationEnvironment(t *testing.T) *lifecycleIntegrationEnvironment {
	t.Helper()
	dsn := os.Getenv("FORTERIA_TEST_DATABASE_URL")
	socket := os.Getenv("FORTERIA_TEST_GITALY_SOCKET")
	tokenFile := os.Getenv("FORTERIA_TEST_GITALY_TOKEN_FILE")
	if dsn == "" || socket == "" || tokenFile == "" {
		t.Skip("set FORTERIA_TEST_DATABASE_URL, FORTERIA_TEST_GITALY_SOCKET and FORTERIA_TEST_GITALY_TOKEN_FILE for real-service lifecycle tests")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	lifecycleIntegrationSchema.once.Do(func() {
		var migrated bool
		if err := db.QueryRowContext(ctx, `SELECT to_regclass('public.repositories') IS NOT NULL`).Scan(&migrated); err != nil {
			lifecycleIntegrationSchema.err = err
			return
		}
		if migrated {
			return
		}
		for _, name := range []string{"000001_create_schema_migrations.up.sql", "000002_git_vertical_slice.up.sql", "000003_auth_groups.up.sql", "000004_pre_auth_sessions.up.sql"} {
			contents, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
			if err != nil {
				lifecycleIntegrationSchema.err = err
				return
			}
			if _, err := db.ExecContext(ctx, string(contents)); err != nil {
				lifecycleIntegrationSchema.err = err
				return
			}
		}
	})
	if lifecycleIntegrationSchema.err != nil {
		t.Fatal(lifecycleIntegrationSchema.err)
	}
	client, err := gitaly.Dial(socket, tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return &lifecycleIntegrationEnvironment{db: db, gitaly: client, store: projects.NewStore(db)}
}

func (e *lifecycleIntegrationEnvironment) lifecycle() *Lifecycle {
	return NewLifecycle(e.db, e.gitaly, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func (e *lifecycleIntegrationEnvironment) createProject(t *testing.T) projects.Project {
	t.Helper()
	username := fmt.Sprintf("lifecycle-%d-%d", time.Now().UnixNano(), e.counter.Add(1))
	user, err := e.store.CreateUser(context.Background(), username)
	if err != nil {
		t.Fatal(err)
	}
	project, err := e.store.CreateProject(context.Background(), user.ID, "repository", "Repository", "private")
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func (e *lifecycleIntegrationEnvironment) repositoryExists(t *testing.T, project projects.Project) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	response, err := e.gitaly.Repositories().RepositoryExists(ctx, &gitalypb.RepositoryExistsRequest{
		Repository: e.gitaly.Repository(project.StorageName, project.RelativePath, fmt.Sprintf("project-%d", project.ID), ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	return response.GetExists()
}

func (e *lifecycleIntegrationEnvironment) currentProject(t *testing.T, id int64) projects.Project {
	t.Helper()
	project, err := e.store.FindByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func operationForProject(project projects.Project) operation {
	return operation{
		projectID:    project.ID,
		id:           project.OperationID,
		kind:         project.OperationKind,
		storage:      project.StorageName,
		relativePath: project.RelativePath,
	}
}

func runConcurrentOperations(t *testing.T, firstArrived <-chan struct{}, first, second func() error) []error {
	t.Helper()
	errorsCh := make(chan error, 2)
	go func() { errorsCh <- first() }()
	select {
	case <-firstArrived:
	case <-time.After(5 * time.Second):
		t.Fatal("first lifecycle operation did not reach mutation barrier")
	}
	go func() { errorsCh <- second() }()
	return []error{<-errorsCh, <-errorsCh}
}

func TestLifecycleIntegrationConcurrentCreate(t *testing.T) {
	environment := newLifecycleIntegrationEnvironment(t)
	project := environment.createProject(t)
	arrived := make(chan struct{})
	release := make(chan struct{})
	var arrivals atomic.Int32
	var mutations atomic.Int32
	hook := func(operation) {
		mutations.Add(1)
		switch arrivals.Add(1) {
		case 1:
			close(arrived)
		case 2:
			close(release)
		}
		select {
		case <-release:
		case <-time.After(200 * time.Millisecond):
		}
	}
	first := environment.lifecycle()
	second := environment.lifecycle()
	first.hooks = &lifecycleHooks{beforeMutation: hook}
	second.hooks = &lifecycleHooks{beforeMutation: hook}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errs := runConcurrentOperations(t, arrived, func() error { return first.Create(ctx, project.ID) }, func() error { return second.Create(ctx, project.ID) })
	for _, err := range errs {
		if err != nil {
			t.Fatalf("concurrent create returned an error: %v", err)
		}
	}
	current := environment.currentProject(t, project.ID)
	if current.RepositoryState != "ready" {
		t.Fatalf("state = %q, want ready", current.RepositoryState)
	}
	if current.RelativePath != project.RelativePath {
		t.Fatalf("relative path changed from %q to %q", project.RelativePath, current.RelativePath)
	}
	if !environment.repositoryExists(t, current) {
		t.Fatal("Gitaly repository does not exist after concurrent create")
	}
	if got := mutations.Load(); got != 1 {
		t.Fatalf("CreateRepository calls = %d, want 1", got)
	}
}

func TestLifecycleIntegrationConcurrentDelete(t *testing.T) {
	environment := newLifecycleIntegrationEnvironment(t)
	project := environment.createProject(t)
	if err := environment.lifecycle().Create(context.Background(), project.ID); err != nil {
		t.Fatal(err)
	}
	project = environment.currentProject(t, project.ID)
	arrived := make(chan struct{})
	release := make(chan struct{})
	var arrivals atomic.Int32
	var mutations atomic.Int32
	hook := func(operation) {
		mutations.Add(1)
		switch arrivals.Add(1) {
		case 1:
			close(arrived)
		case 2:
			close(release)
		}
		select {
		case <-release:
		case <-time.After(200 * time.Millisecond):
		}
	}
	first := environment.lifecycle()
	second := environment.lifecycle()
	first.hooks = &lifecycleHooks{beforeMutation: hook}
	second.hooks = &lifecycleHooks{beforeMutation: hook}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errs := runConcurrentOperations(t, arrived, func() error { return first.Delete(ctx, project.ID) }, func() error { return second.Delete(ctx, project.ID) })
	for _, err := range errs {
		if err != nil {
			t.Fatalf("concurrent delete returned an error: %v", err)
		}
	}
	current := environment.currentProject(t, project.ID)
	if current.RepositoryState != "deleted" {
		t.Fatalf("state = %q, want deleted", current.RepositoryState)
	}
	if current.RelativePath != project.RelativePath {
		t.Fatalf("tombstone path changed from %q to %q", project.RelativePath, current.RelativePath)
	}
	if environment.repositoryExists(t, current) {
		t.Fatal("Gitaly repository still exists after concurrent delete")
	}
	if got := mutations.Load(); got != 1 {
		t.Fatalf("RemoveRepository calls = %d, want 1", got)
	}
}

func TestLifecycleIntegrationConcurrentFinish(t *testing.T) {
	for _, test := range []struct {
		name   string
		state  string
		kind   string
		target string
	}{
		{name: "create", state: "creating", kind: "create", target: "ready"},
		{name: "delete", state: "deleting", kind: "delete", target: "deleted"},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newLifecycleIntegrationEnvironment(t)
			project := environment.createProject(t)
			if _, err := environment.db.ExecContext(context.Background(), `
				UPDATE repositories SET state = $2, operation_kind = $3 WHERE project_id = $1`,
				project.ID, test.state, test.kind); err != nil {
				t.Fatal(err)
			}
			project = environment.currentProject(t, project.ID)
			op := operationForProject(project)
			lifecycle := environment.lifecycle()
			start := make(chan struct{})
			errs := make(chan error, 2)
			for range 2 {
				go func() {
					<-start
					errs <- lifecycle.finish(context.Background(), op, test.target)
				}()
			}
			close(start)
			for range 2 {
				if err := <-errs; err != nil {
					t.Fatalf("concurrent finish returned an error: %v", err)
				}
			}
			current := environment.currentProject(t, project.ID)
			if current.RepositoryState != test.target || current.RelativePath != project.RelativePath {
				t.Fatalf("unexpected terminal state: %+v", current)
			}
		})
	}
}

func TestLifecycleIntegrationIdempotencyAndConflicts(t *testing.T) {
	environment := newLifecycleIntegrationEnvironment(t)
	project := environment.createProject(t)
	lifecycle := environment.lifecycle()
	if err := lifecycle.Create(context.Background(), project.ID); err != nil {
		t.Fatal(err)
	}
	ready := environment.currentProject(t, project.ID)
	if err := lifecycle.Create(context.Background(), project.ID); err != nil {
		t.Fatalf("repeated create: %v", err)
	}
	repeated := environment.currentProject(t, project.ID)
	if repeated.RelativePath != ready.RelativePath || repeated.OperationID != ready.OperationID || repeated.RepositoryState != "ready" {
		t.Fatalf("repeated create changed operation or identity: before=%+v after=%+v", ready, repeated)
	}
	if err := lifecycle.finish(context.Background(), operationForProject(ready), "ready"); err != nil {
		t.Fatalf("same-operation terminal read-back: %v", err)
	}
	stale := operationForProject(ready)
	stale.id = "00000000000000000000000000000000"
	if err := lifecycle.finish(context.Background(), stale, "ready"); !errors.Is(err, ErrLifecycleConflict) {
		t.Fatalf("conflicting operation ID error = %v, want ErrLifecycleConflict", err)
	}
	if current := environment.currentProject(t, project.ID); current.OperationID != ready.OperationID || current.RepositoryState != "ready" {
		t.Fatalf("stale operation overwrote terminal state: %+v", current)
	}

	pending := environment.createProject(t)
	pendingOperation := operationForProject(pending)
	if err := lifecycle.finish(context.Background(), pendingOperation, "deleted"); !errors.Is(err, ErrLifecycleConflict) {
		t.Fatalf("incompatible transition error = %v, want ErrLifecycleConflict", err)
	}
	if current := environment.currentProject(t, pending.ID); current.RepositoryState != "creating" {
		t.Fatalf("incompatible transition changed state to %q", current.RepositoryState)
	}

	if err := lifecycle.Delete(context.Background(), project.ID); err != nil {
		t.Fatal(err)
	}
	deleted := environment.currentProject(t, project.ID)
	if err := lifecycle.Delete(context.Background(), project.ID); err != nil {
		t.Fatalf("repeated delete: %v", err)
	}
	if current := environment.currentProject(t, project.ID); current.RepositoryState != "deleted" || current.RelativePath != ready.RelativePath {
		t.Fatalf("repeated delete damaged tombstone: %+v", current)
	}
	if environment.repositoryExists(t, deleted) {
		t.Fatal("repository exists after delete")
	}
	staleDelete := operationForProject(deleted)
	staleDelete.id = "11111111111111111111111111111111"
	if err := lifecycle.finish(context.Background(), staleDelete, "deleted"); !errors.Is(err, ErrLifecycleConflict) {
		t.Fatalf("conflicting delete operation ID error = %v, want ErrLifecycleConflict", err)
	}
}

func TestLifecycleIntegrationRecoveryAndBoundedWait(t *testing.T) {
	environment := newLifecycleIntegrationEnvironment(t)
	project := environment.createProject(t)
	blocker, err := environment.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	if _, err := blocker.ExecContext(context.Background(), `SELECT pg_advisory_lock($1)`, project.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	err = environment.lifecycle().Create(ctx, project.ID)
	cancel()
	if !errors.Is(err, ErrLifecycleTimeout) {
		t.Fatalf("locked create error = %v, want ErrLifecycleTimeout", err)
	}
	if current := environment.currentProject(t, project.ID); current.RepositoryState != "creating" {
		t.Fatalf("timeout left state %q, want recoverable creating", current.RepositoryState)
	}
	if _, err := blocker.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, project.ID); err != nil {
		t.Fatal(err)
	}
	if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
		t.Fatalf("recovery after lock timeout: %v", err)
	}
	if current := environment.currentProject(t, project.ID); current.RepositoryState != "ready" {
		t.Fatalf("recovery state = %q, want ready", current.RepositoryState)
	}
	newOperationID, err := projects.NewOperationID()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.ExecContext(context.Background(), `
		UPDATE repositories SET state = 'deleting', operation_kind = 'delete', operation_id = $2
		WHERE project_id = $1`, project.ID, newOperationID); err != nil {
		t.Fatal(err)
	}
	if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
		t.Fatalf("delete recovery: %v", err)
	}
	current := environment.currentProject(t, project.ID)
	if current.RepositoryState != "deleted" || current.RelativePath != project.RelativePath {
		t.Fatalf("delete recovery damaged tombstone: %+v", current)
	}
	if environment.repositoryExists(t, current) {
		t.Fatal("repository exists after delete recovery")
	}
}

func lifecycleAdvisoryLockPIDs(ctx context.Context, conn *sql.Conn, projectID int64) ([]int64, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT pid FROM pg_locks
		WHERE locktype = 'advisory'
		  AND ((classid::bigint << 32) | (objid::bigint & 4294967295)) = $1`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pids []int64
	for rows.Next() {
		var pid int64
		if err := rows.Scan(&pid); err != nil {
			return nil, err
		}
		pids = append(pids, pid)
	}
	return pids, rows.Err()
}

func waitForFile(ctx context.Context, path string) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func waitForGitalyCancellation(path string, offset int64, method string) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		contents, err := os.ReadFile(path)
		if err == nil && int64(len(contents)) >= offset {
			for _, line := range strings.Split(string(contents[offset:]), "\n") {
				if strings.Contains(line, `"grpc.method":"`+method+`"`) &&
					strings.Contains(line, `"grpc.code":"Canceled"`) {
					return nil
				}
			}
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("no server-side cancellation record for %s in Gitaly log", method)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLifecycleIntegrationInFlightRPCCancellation(t *testing.T) {
	controlDir := os.Getenv("FORTERIA_TEST_GITALY_CONTROL_DIR")
	logPath := os.Getenv("FORTERIA_TEST_GITALY_LOG")
	for _, test := range []struct {
		name        string
		method      string
		pending     string
		terminal    string
		invoke      func(*Lifecycle, context.Context, int64) error
		finalize    func(*testing.T, *lifecycleIntegrationEnvironment, *Lifecycle, projects.Project)
		repoPresent bool
	}{
		{
			name: "create", method: "CreateRepository", pending: "creating", terminal: "ready", repoPresent: true,
			invoke: func(lifecycle *Lifecycle, ctx context.Context, id int64) error { return lifecycle.Create(ctx, id) },
			finalize: func(t *testing.T, environment *lifecycleIntegrationEnvironment, lifecycle *Lifecycle, project projects.Project) {
				if err := lifecycle.Delete(context.Background(), project.ID); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "delete", method: "RemoveRepository", pending: "deleting", terminal: "deleted", repoPresent: false,
			invoke: func(lifecycle *Lifecycle, ctx context.Context, id int64) error { return lifecycle.Delete(ctx, id) },
			finalize: func(t *testing.T, environment *lifecycleIntegrationEnvironment, lifecycle *Lifecycle, project projects.Project) {
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newLifecycleIntegrationEnvironment(t)
			if controlDir == "" || logPath == "" {
				t.Fatal("set FORTERIA_TEST_GITALY_CONTROL_DIR and FORTERIA_TEST_GITALY_LOG for in-flight RPC cancellation tests")
			}
			project := environment.createProject(t)
			if test.name == "delete" {
				if err := environment.lifecycle().Create(context.Background(), project.ID); err != nil {
					t.Fatal(err)
				}
				project = environment.currentProject(t, project.ID)
			}
			blockPath := filepath.Join(controlDir, "block")
			startedPath := filepath.Join(controlDir, "started")
			if err := os.Remove(startedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if err := os.WriteFile(blockPath, []byte(project.RelativePath), 0o644); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(blockPath)
			defer os.Remove(startedPath)
			logInfo, err := os.Stat(logPath)
			if err != nil {
				t.Fatal(err)
			}
			logOffset := logInfo.Size()
			observer, err := environment.db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer observer.Close()
			lifecycle := environment.lifecycle()
			rpcStarted := make(chan struct{})
			mutationDone := make(chan struct{})
			lifecycle.hooks = &lifecycleHooks{aroundMutation: func(ctx context.Context, _ operation, mutation func() error) error {
				result := make(chan error, 1)
				go func() { result <- mutation() }()
				if err := waitForFile(ctx, startedPath); err != nil {
					return errors.Join(err, <-result)
				}
				close(rpcStarted)
				err := <-result
				close(mutationDone)
				return err
			}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			operationResult := make(chan error, 1)
			go func() { operationResult <- test.invoke(lifecycle, ctx, project.ID) }()
			select {
			case <-rpcStarted:
			case err := <-operationResult:
				t.Fatalf("operation ended before server-side RPC barrier: %v", err)
			case <-time.After(10 * time.Second):
				t.Fatal("operation did not reach server-side RPC barrier")
			}
			started, err := os.ReadFile(startedPath)
			if err != nil || string(started) != test.method+" "+project.RelativePath {
				t.Fatalf("unexpected in-flight RPC marker: %q, err=%v", started, err)
			}
			lockPIDs, err := lifecycleAdvisoryLockPIDs(context.Background(), observer, project.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(lockPIDs) != 1 {
				t.Fatalf("advisory lock PIDs during RPC = %v, want exactly one", lockPIDs)
			}
			lockPID := lockPIDs[0]
			interrupted := environment.currentProject(t, project.ID)
			if interrupted.RepositoryState != test.pending || interrupted.RelativePath != project.RelativePath {
				t.Fatalf("unexpected state before cancellation: %+v", interrupted)
			}
			cancel()
			var operationErr error
			select {
			case operationErr = <-operationResult:
			case <-time.After(5 * time.Second):
				if err := os.Remove(blockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Log(err)
				}
				<-operationResult
				t.Fatal("operation did not finish cleanup after RPC cancellation")
			}
			if status.Code(operationErr) != codes.Canceled && !errors.Is(operationErr, context.Canceled) {
				t.Fatalf("operation error = %v, want context cancellation", operationErr)
			}
			select {
			case <-mutationDone:
			default:
				t.Fatal("mutation goroutine is still running after lifecycle cleanup")
			}
			if err := os.Remove(blockPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if err := waitForGitalyCancellation(logPath, logOffset, test.method); err != nil {
				t.Fatal(err)
			}
			lockPIDs, err = lifecycleAdvisoryLockPIDs(context.Background(), observer, project.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(lockPIDs) != 0 {
				t.Fatalf("advisory locks remain after cancellation and before reconcile: %v", lockPIDs)
			}
			var backendCount int
			if err := observer.QueryRowContext(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE pid = $1`, lockPID).Scan(&backendCount); err != nil {
				t.Fatal(err)
			}
			if backendCount != 0 {
				var backendAdvisoryLocks int
				if err := observer.QueryRowContext(context.Background(), `
					SELECT count(*) FROM pg_locks WHERE pid = $1 AND locktype = 'advisory'`, lockPID).Scan(&backendAdvisoryLocks); err != nil {
					t.Fatal(err)
				}
				if backendAdvisoryLocks != 0 {
					t.Fatalf("dedicated backend %d returned to pool with %d advisory locks", lockPID, backendAdvisoryLocks)
				}
				t.Logf("dedicated backend %d remains pooled with no advisory locks", lockPID)
			}
			current := environment.currentProject(t, project.ID)
			if current.RepositoryState != test.pending || current.OperationID != interrupted.OperationID ||
				current.OperationKind != test.name || current.RelativePath != project.RelativePath {
				t.Fatalf("operation is not recoverable after cancellation: %+v", current)
			}
			if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
				t.Fatalf("manual reconcile after cancellation: %v", err)
			}
			current = environment.currentProject(t, project.ID)
			if current.RepositoryState != test.terminal || current.OperationID != interrupted.OperationID ||
				current.RelativePath != project.RelativePath || current.StorageName != project.StorageName {
				t.Fatalf("reconcile did not preserve identity and reach %s: %+v", test.terminal, current)
			}
			if got := environment.repositoryExists(t, current); got != test.repoPresent {
				t.Fatalf("repository exists after reconcile = %v, want %v", got, test.repoPresent)
			}
			lockPIDs, err = lifecycleAdvisoryLockPIDs(context.Background(), observer, project.ID)
			if err != nil || len(lockPIDs) != 0 {
				t.Fatalf("advisory locks remain after reconcile: %v, err=%v", lockPIDs, err)
			}
			if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
				t.Fatalf("repeated reconcile after cancellation: %v", err)
			}
			if repeated := environment.currentProject(t, project.ID); repeated.RepositoryState != current.RepositoryState ||
				repeated.OperationID != current.OperationID || repeated.RelativePath != current.RelativePath {
				t.Fatalf("repeated reconcile changed terminal metadata: before=%+v after=%+v", current, repeated)
			}
			test.finalize(t, environment, environment.lifecycle(), current)
			current = environment.currentProject(t, project.ID)
			if current.RepositoryState != "deleted" || current.RelativePath != project.RelativePath || current.StorageName != project.StorageName {
				t.Fatalf("invalid tombstone after cancellation recovery: %+v", current)
			}
			if environment.repositoryExists(t, current) {
				t.Fatal("repository exists after final delete")
			}
			if err := environment.lifecycle().Create(context.Background(), project.ID); err != nil {
				t.Fatal(err)
			}
			if tombstone := environment.currentProject(t, project.ID); tombstone.RepositoryState != "deleted" || tombstone.RelativePath != project.RelativePath {
				t.Fatalf("create reused tombstone identity: %+v", tombstone)
			}
			if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
				t.Fatalf("terminal recovery reconciliation: %v", err)
			}
			lockPIDs, err = lifecycleAdvisoryLockPIDs(context.Background(), observer, project.ID)
			if err != nil || len(lockPIDs) != 0 {
				t.Fatalf("advisory locks remain after terminal recovery: %v, err=%v", lockPIDs, err)
			}
		})
	}
}

func TestLifecycleIntegrationConcurrentStress(t *testing.T) {
	environment := newLifecycleIntegrationEnvironment(t)
	const iterations = 20
	for iteration := 1; iteration <= iterations; iteration++ {
		t.Run(fmt.Sprintf("iteration-%02d", iteration), func(t *testing.T) {
			project := environment.createProject(t)
			originalPath := project.RelativePath
			for _, phase := range []struct {
				kind     string
				terminal string
				invoke   func(*Lifecycle, context.Context, int64) error
				exists   bool
			}{
				{
					kind: "create", terminal: "ready", exists: true,
					invoke: func(lifecycle *Lifecycle, ctx context.Context, id int64) error { return lifecycle.Create(ctx, id) },
				},
				{
					kind: "delete", terminal: "deleted", exists: false,
					invoke: func(lifecycle *Lifecycle, ctx context.Context, id int64) error { return lifecycle.Delete(ctx, id) },
				},
			} {
				arrived := make(chan struct{})
				var arrivals atomic.Int32
				var mutations atomic.Int32
				hook := func(operation) {
					mutations.Add(1)
					if arrivals.Add(1) == 1 {
						close(arrived)
					}
					time.Sleep(100 * time.Millisecond)
				}
				first := environment.lifecycle()
				second := environment.lifecycle()
				first.hooks = &lifecycleHooks{beforeMutation: hook}
				second.hooks = &lifecycleHooks{beforeMutation: hook}
				results := make(chan error, 2)
				go func() { results <- phase.invoke(first, context.Background(), project.ID) }()
				select {
				case <-arrived:
				case <-time.After(5 * time.Second):
					t.Fatalf("%s did not reach mutation barrier", phase.kind)
				}
				go func() { results <- phase.invoke(second, context.Background(), project.ID) }()
				stopReconcile := make(chan struct{})
				reconcileDone := make(chan struct{})
				reconcileErrors := make(chan error, 1)
				go func() {
					defer close(reconcileDone)
					ticker := time.NewTicker(2 * time.Millisecond)
					defer ticker.Stop()
					for {
						select {
						case <-stopReconcile:
							return
						case <-ticker.C:
							if err := environment.lifecycle().Reconcile(context.Background()); err != nil {
								select {
								case reconcileErrors <- err:
								default:
								}
							}
						}
					}
				}()
				for range 2 {
					if err := <-results; err != nil {
						t.Fatalf("concurrent %s: %v", phase.kind, err)
					}
				}
				close(stopReconcile)
				<-reconcileDone
				select {
				case err := <-reconcileErrors:
					t.Fatalf("periodic reconcile during %s: %v", phase.kind, err)
				default:
				}
				if got := mutations.Load(); got != 1 {
					t.Fatalf("%s mutating RPC calls = %d, want 1", phase.kind, got)
				}
				current := environment.currentProject(t, project.ID)
				if current.RepositoryState != phase.terminal || current.RelativePath != originalPath || current.StorageName != project.StorageName {
					t.Fatalf("unexpected %s terminal state: %+v", phase.kind, current)
				}
				if got := environment.repositoryExists(t, current); got != phase.exists {
					t.Fatalf("repository exists after %s = %v, want %v", phase.kind, got, phase.exists)
				}
			}
		})
	}
}
