package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/projects"
	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	ErrLifecycleConflict = errors.New("repository lifecycle state changed concurrently")
	ErrLifecycleTimeout  = errors.New("repository lifecycle operation wait timed out")
)

type lifecycleHooks struct {
	beforeMutation func(operation)
	aroundMutation func(context.Context, operation, func() error) error
}

type Lifecycle struct {
	db     *sql.DB
	gitaly *gitaly.Client
	logger *slog.Logger
	hooks  *lifecycleHooks
}

func NewLifecycle(db *sql.DB, client *gitaly.Client, loggers ...*slog.Logger) *Lifecycle {
	logger := slog.Default()
	if len(loggers) > 0 && loggers[0] != nil {
		logger = loggers[0]
	}
	return &Lifecycle{db: db, gitaly: client, logger: logger}
}

func (s *Lifecycle) Create(ctx context.Context, projectID int64) error {
	operationCtx, cancel := gitaly.OperationContext(ctx)
	defer cancel()
	conn, err := s.db.Conn(operationCtx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := s.lock(operationCtx, conn, projectID, "create"); err != nil {
		return err
	}
	defer s.unlock(conn, projectID, "create")
	operation, err := s.prepareCreate(operationCtx, projectID)
	if err != nil {
		return err
	}
	if operation.done {
		s.logIdempotent(operation, operation.state)
		return nil
	}
	rpcCtx, cancel := gitaly.OperationContext(operationCtx)
	defer cancel()
	repository := s.gitaly.Repository(operation.storage, operation.relativePath, "project-"+fmt.Sprint(projectID), "")
	exists, err := s.gitaly.Repositories().RepositoryExists(rpcCtx, &gitalypb.RepositoryExistsRequest{Repository: repository})
	if err == nil && !exists.GetExists() {
		if s.hooks != nil && s.hooks.beforeMutation != nil {
			s.hooks.beforeMutation(operation)
		}
		err = s.mutate(rpcCtx, operation, func() error {
			_, mutationErr := s.gitaly.Repositories().CreateRepository(rpcCtx, &gitalypb.CreateRepositoryRequest{
				Repository:    repository,
				DefaultBranch: []byte("main"),
			})
			return mutationErr
		})
	}
	if status.Code(err) == codes.AlreadyExists {
		err = nil
	}
	if err != nil {
		return s.createFailed(operationCtx, operation, err)
	}
	return s.finish(operationCtx, operation, "ready")
}

func (s *Lifecycle) Delete(ctx context.Context, projectID int64) error {
	operationCtx, cancel := gitaly.OperationContext(ctx)
	defer cancel()
	conn, err := s.db.Conn(operationCtx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := s.lock(operationCtx, conn, projectID, "delete"); err != nil {
		return err
	}
	defer s.unlock(conn, projectID, "delete")
	operation, err := s.prepareDelete(operationCtx, projectID)
	if err != nil {
		return err
	}
	if operation.done {
		s.logIdempotent(operation, operation.state)
		return nil
	}
	rpcCtx, cancel := gitaly.OperationContext(operationCtx)
	defer cancel()
	repository := s.gitaly.Repository(operation.storage, operation.relativePath, "project-"+fmt.Sprint(projectID), "")
	exists, err := s.gitaly.Repositories().RepositoryExists(rpcCtx, &gitalypb.RepositoryExistsRequest{Repository: repository})
	if err == nil && exists.GetExists() {
		if s.hooks != nil && s.hooks.beforeMutation != nil {
			s.hooks.beforeMutation(operation)
		}
		err = s.mutate(rpcCtx, operation, func() error {
			_, mutationErr := s.gitaly.Repositories().RemoveRepository(rpcCtx, &gitalypb.RemoveRepositoryRequest{Repository: repository})
			return mutationErr
		})
	}
	if status.Code(err) == codes.NotFound {
		err = nil
	}
	if err != nil {
		return err
	}
	return s.finish(operationCtx, operation, "deleted")
}

func (s *Lifecycle) mutate(ctx context.Context, op operation, mutation func() error) error {
	if s.hooks != nil && s.hooks.aroundMutation != nil {
		return s.hooks.aroundMutation(ctx, op, mutation)
	}
	return mutation()
}

func (s *Lifecycle) Reconcile(ctx context.Context) error {
	pending, err := projects.NewStore(s.db).ListPending(ctx, 50)
	if err != nil {
		return err
	}
	var result error
	for _, project := range pending {
		switch {
		case project.RepositoryState == "creating" && project.OperationKind == "create":
			err = s.Create(ctx, project.ID)
		case project.RepositoryState == "deleting" && project.OperationKind == "delete":
			err = s.Delete(ctx, project.ID)
		default:
			_, err = s.db.ExecContext(ctx, `
				UPDATE repositories SET last_error_code = 'operation_mismatch', updated_at = now()
				WHERE project_id = $1 AND state IN ('creating', 'deleting')`, project.ID)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("project %d: %w", project.ID, err))
		}
	}
	return result
}

func (s *Lifecycle) lock(ctx context.Context, conn *sql.Conn, projectID int64, kind string) error {
	var acquired bool
	err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, projectID).Scan(&acquired)
	if err == nil && acquired {
		return nil
	}
	if err == nil {
		s.logger.Info("repository lifecycle wait", "project_id", projectID, "operation_kind", kind)
		_, err = conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, projectID)
	}
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		s.logger.Warn("repository lifecycle wait timeout", "project_id", projectID, "operation_kind", kind)
		return fmt.Errorf("%w: %w", ErrLifecycleTimeout, err)
	}
	if errors.Is(err, context.Canceled) {
		s.logger.Info("repository lifecycle operation interrupted", "project_id", projectID, "operation_kind", kind)
	}
	return err
}

func (s *Lifecycle) unlock(conn *sql.Conn, projectID int64, kind string) {
	ctx, cancel := context.WithTimeout(context.Background(), projects.RepositoryTimeout())
	defer cancel()
	var unlocked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_advisory_unlock($1)`, projectID).Scan(&unlocked); err != nil || !unlocked {
		s.logger.Error("repository lifecycle lock release failed", "project_id", projectID, "operation_kind", kind, "error", err)
	}
}

func (s *Lifecycle) logIdempotent(op operation, state string) {
	s.logger.Info("repository lifecycle idempotent completion",
		"project_id", op.projectID, "operation_id", op.id, "operation_kind", op.kind, "state", state)
}

type operation struct {
	projectID    int64
	id           string
	kind         string
	storage      string
	relativePath string
	state        string
	done         bool
}

func (s *Lifecycle) prepareCreate(ctx context.Context, projectID int64) (operation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return operation{}, err
	}
	defer tx.Rollback()
	op := operation{projectID: projectID}
	var state string
	err = tx.QueryRowContext(ctx, `
		SELECT storage_name, relative_path, state, operation_id, operation_kind
		FROM repositories WHERE project_id = $1 FOR UPDATE`, projectID).Scan(
		&op.storage, &op.relativePath, &state, &op.id, &op.kind)
	if err != nil {
		return operation{}, err
	}
	if state == "ready" || state == "deleted" {
		op.state, op.done = state, true
		return op, tx.Commit()
	}
	if state == "deleting" {
		return operation{}, fmt.Errorf("%w: repository deletion is in progress", ErrLifecycleConflict)
	}
	if state == "failed" || op.kind != "create" {
		op.id, err = projects.NewOperationID()
		if err != nil {
			return operation{}, err
		}
	}
	op.kind = "create"
	if _, err := tx.ExecContext(ctx, `
		UPDATE repositories
		SET state = 'creating', operation_id = $2, operation_kind = 'create',
		    operation_started_at = now(), operation_attempts = operation_attempts + 1,
		    last_error_code = NULL, updated_at = now()
		WHERE project_id = $1`, projectID, op.id); err != nil {
		return operation{}, err
	}
	return op, tx.Commit()
}

func (s *Lifecycle) prepareDelete(ctx context.Context, projectID int64) (operation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return operation{}, err
	}
	defer tx.Rollback()
	op := operation{projectID: projectID}
	var state string
	err = tx.QueryRowContext(ctx, `
		SELECT storage_name, relative_path, state, operation_id, operation_kind
		FROM repositories WHERE project_id = $1 FOR UPDATE`, projectID).Scan(
		&op.storage, &op.relativePath, &state, &op.id, &op.kind)
	if err != nil {
		return operation{}, err
	}
	if state == "deleted" {
		op.state, op.done = state, true
		return op, tx.Commit()
	}
	if state != "deleting" || op.kind != "delete" {
		op.id, err = projects.NewOperationID()
		if err != nil {
			return operation{}, err
		}
	}
	op.kind = "delete"
	if _, err := tx.ExecContext(ctx, `
		UPDATE repositories
		SET state = 'deleting', operation_id = $2, operation_kind = 'delete',
		    operation_started_at = now(), operation_attempts = operation_attempts + 1,
		    last_error_code = NULL, updated_at = now()
		WHERE project_id = $1`, projectID, op.id); err != nil {
		return operation{}, err
	}
	return op, tx.Commit()
}

func (s *Lifecycle) createFailed(ctx context.Context, op operation, rpcErr error) error {
	code := status.Code(rpcErr)
	if code == codes.Unavailable || code == codes.DeadlineExceeded || code == codes.Canceled ||
		errors.Is(rpcErr, context.DeadlineExceeded) || errors.Is(rpcErr, context.Canceled) {
		return rpcErr
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE repositories SET state = 'failed', last_error_code = $3, updated_at = now()
		WHERE project_id = $1 AND state = 'creating' AND operation_id = $2 AND operation_kind = 'create'`,
		op.projectID, op.id, code.String())
	if err != nil {
		return errors.Join(rpcErr, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return errors.Join(rpcErr, err)
	}
	if count == 1 {
		s.logger.Error("repository lifecycle operation failed",
			"project_id", op.projectID, "operation_id", op.id, "operation_kind", op.kind, "error_code", code.String())
		return rpcErr
	}
	var currentState, currentOperationID, currentOperationKind string
	if err := s.db.QueryRowContext(ctx, `
		SELECT state, operation_id, operation_kind FROM repositories WHERE project_id = $1`,
		op.projectID).Scan(&currentState, &currentOperationID, &currentOperationKind); err != nil {
		return errors.Join(rpcErr, err)
	}
	if currentState == "ready" && currentOperationID == op.id && currentOperationKind == op.kind {
		s.logIdempotent(op, currentState)
		return nil
	}
	if currentState == "failed" && currentOperationID == op.id && currentOperationKind == op.kind {
		return rpcErr
	}
	s.logConflict(op, "ready", currentState, currentOperationID, currentOperationKind)
	return errors.Join(rpcErr, ErrLifecycleConflict)
}

func (s *Lifecycle) finish(ctx context.Context, op operation, targetState string) error {
	fromState := "creating"
	if op.kind == "delete" {
		fromState = "deleting"
	}
	if (op.kind == "create" && targetState != "ready") || (op.kind == "delete" && targetState != "deleted") ||
		(op.kind != "create" && op.kind != "delete") {
		s.logConflict(op, targetState, fromState, op.id, op.kind)
		return fmt.Errorf("%w: incompatible %s transition to %s", ErrLifecycleConflict, op.kind, targetState)
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE repositories SET state = $5, last_error_code = NULL, updated_at = now()
		WHERE project_id = $1 AND operation_id = $2 AND state = $3 AND operation_kind = $4`,
		op.projectID, op.id, fromState, op.kind, targetState)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 1 {
		return nil
	}
	var currentState, currentOperationID, currentOperationKind string
	if err := s.db.QueryRowContext(ctx, `
		SELECT state, operation_id, operation_kind FROM repositories WHERE project_id = $1`,
		op.projectID).Scan(&currentState, &currentOperationID, &currentOperationKind); err != nil {
		return err
	}
	if currentState == targetState && currentOperationID == op.id && currentOperationKind == op.kind {
		s.logIdempotent(op, currentState)
		return nil
	}
	s.logConflict(op, targetState, currentState, currentOperationID, currentOperationKind)
	return ErrLifecycleConflict
}

func (s *Lifecycle) logConflict(op operation, targetState, currentState, currentOperationID, currentOperationKind string) {
	s.logger.Warn("repository lifecycle conflict",
		"project_id", op.projectID,
		"operation_id", op.id,
		"operation_kind", op.kind,
		"target_state", targetState,
		"current_state", currentState,
		"current_operation_id", currentOperationID,
		"current_operation_kind", currentOperationKind)
}
