package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"forteria.dev/forteria/internal/gitaly"
	"forteria.dev/forteria/internal/projects"
	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Lifecycle struct {
	db     *sql.DB
	gitaly *gitaly.Client
}

func NewLifecycle(db *sql.DB, client *gitaly.Client) *Lifecycle {
	return &Lifecycle{db: db, gitaly: client}
}

func (s *Lifecycle) Create(ctx context.Context, projectID int64) error {
	operation, err := s.prepareCreate(ctx, projectID)
	if err != nil || operation.id == "" {
		return err
	}
	rpcCtx, cancel := gitaly.OperationContext(ctx)
	defer cancel()
	repository := s.gitaly.Repository(operation.storage, operation.relativePath, "project-"+fmt.Sprint(projectID), "")
	exists, err := s.gitaly.Repositories().RepositoryExists(rpcCtx, &gitalypb.RepositoryExistsRequest{Repository: repository})
	if err == nil && !exists.GetExists() {
		_, err = s.gitaly.Repositories().CreateRepository(rpcCtx, &gitalypb.CreateRepositoryRequest{
			Repository:    repository,
			DefaultBranch: []byte("main"),
		})
	}
	if status.Code(err) == codes.AlreadyExists {
		err = nil
	}
	if err != nil {
		return s.createFailed(ctx, operation, err)
	}
	return s.finish(ctx, operation, "ready")
}

func (s *Lifecycle) Delete(ctx context.Context, projectID int64) error {
	operation, err := s.prepareDelete(ctx, projectID)
	if err != nil || operation.id == "" {
		return err
	}
	rpcCtx, cancel := gitaly.OperationContext(ctx)
	defer cancel()
	repository := s.gitaly.Repository(operation.storage, operation.relativePath, "project-"+fmt.Sprint(projectID), "")
	exists, err := s.gitaly.Repositories().RepositoryExists(rpcCtx, &gitalypb.RepositoryExistsRequest{Repository: repository})
	if err == nil && exists.GetExists() {
		_, err = s.gitaly.Repositories().RemoveRepository(rpcCtx, &gitalypb.RemoveRepositoryRequest{Repository: repository})
	}
	if status.Code(err) == codes.NotFound {
		err = nil
	}
	if err != nil {
		return err
	}
	return s.finish(ctx, operation, "deleted")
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

type operation struct {
	projectID    int64
	id           string
	kind         string
	storage      string
	relativePath string
}

func (s *Lifecycle) prepareCreate(ctx context.Context, projectID int64) (operation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return operation{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, projectID); err != nil {
		return operation{}, err
	}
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
		return operation{}, tx.Commit()
	}
	if state == "deleting" {
		return operation{}, errors.New("repository deletion is in progress")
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
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, projectID); err != nil {
		return operation{}, err
	}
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
		return operation{}, tx.Commit()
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
	if _, err := s.db.ExecContext(ctx, `
		UPDATE repositories SET state = 'failed', last_error_code = $3, updated_at = now()
		WHERE project_id = $1 AND state = 'creating' AND operation_id = $2`,
		op.projectID, op.id, code.String()); err != nil {
		return errors.Join(rpcErr, err)
	}
	return rpcErr
}

func (s *Lifecycle) finish(ctx context.Context, op operation, targetState string) error {
	fromState := "creating"
	if op.kind == "delete" {
		fromState = "deleting"
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE repositories SET state = $4, last_error_code = NULL, updated_at = now()
		WHERE project_id = $1 AND operation_id = $2 AND state = $3`, op.projectID, op.id, fromState, targetState)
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
	var currentState, currentOperationID string
	if err := s.db.QueryRowContext(ctx, `SELECT state, operation_id FROM repositories WHERE project_id = $1`, op.projectID).Scan(&currentState, &currentOperationID); err != nil {
		return err
	}
	if currentState == targetState && currentOperationID == op.id {
		return nil
	}
	return errors.New("repository lifecycle state changed concurrently")
}
