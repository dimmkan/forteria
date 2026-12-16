package permissions

import (
	"context"
	"database/sql"
	"errors"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/projects"
)

var (
	ErrUnauthenticated = errors.New("authentication required")
	ErrForbidden       = errors.New("access forbidden")
	ErrNotFound        = errors.New("resource not found")
)

type Service struct {
	db       *sql.DB
	projects *projects.Store
}

func NewService(db *sql.DB, projectStore *projects.Store) *Service {
	return &Service{db: db, projects: projectStore}
}

func (s *Service) EffectiveProjectRole(ctx context.Context, userID, projectID int64) (int, error) {
	if userID <= 0 {
		return 0, nil
	}
	var role int
	err := s.db.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT n.id, n.parent_id FROM namespaces n JOIN projects p ON p.namespace_id = n.id WHERE p.id = $1
		  UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		)
		SELECT GREATEST(
		  COALESCE((SELECT access_level FROM project_members WHERE project_id = $1 AND user_id = $2), 0),
		  COALESCE((SELECT MAX(gm.access_level) FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $2), 0)
		)`, projectID, userID).Scan(&role)
	return role, err
}

func (s *Service) EffectiveGroupRole(ctx context.Context, userID, namespaceID int64) (int, error) {
	if userID <= 0 {
		return 0, nil
	}
	var role int
	err := s.db.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT id, parent_id FROM namespaces WHERE id = $1
		  UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		)
		SELECT COALESCE(MAX(gm.access_level), 0) FROM group_members gm
		JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $2`, namespaceID, userID).Scan(&role)
	return role, err
}

func (s *Service) AuthorizeRead(ctx context.Context, actor *auth.Actor, project projects.Project) error {
	if project.RepositoryState != "ready" {
		return ErrNotFound
	}
	if actor == nil {
		if project.Visibility == "public" {
			return nil
		}
		return ErrUnauthenticated
	}
	if !actor.CanReadRepository() {
		return ErrForbidden
	}
	if project.Visibility != "private" {
		return nil
	}
	role, err := s.EffectiveProjectRole(ctx, actor.UserID, project.ID)
	if err != nil {
		return err
	}
	if role >= 20 {
		return nil
	}
	if role > 0 {
		return ErrForbidden
	}
	return ErrNotFound
}

func (s *Service) AuthorizeWrite(ctx context.Context, actor *auth.Actor, project projects.Project) error {
	if project.RepositoryState != "ready" {
		return ErrNotFound
	}
	if actor == nil {
		return ErrUnauthenticated
	}
	if !actor.CanWriteRepository() {
		return ErrForbidden
	}
	role, err := s.EffectiveProjectRole(ctx, actor.UserID, project.ID)
	if err != nil {
		return err
	}
	if role >= 30 {
		return nil
	}
	if project.Visibility == "private" && role == 0 {
		return ErrNotFound
	}
	return ErrForbidden
}

func (s *Service) AuthorizeInternalWrite(ctx context.Context, userID int64, project projects.Project) error {
	if project.RepositoryState != "ready" {
		return ErrNotFound
	}
	role, err := s.EffectiveProjectRole(ctx, userID, project.ID)
	if err != nil {
		return err
	}
	if role < 30 {
		return ErrForbidden
	}
	return nil
}

func (s *Service) AuthorizeGroupRead(ctx context.Context, actor *auth.Actor, group groups.Group) error {
	if group.Visibility == "public" {
		return nil
	}
	if actor == nil {
		return ErrUnauthenticated
	}
	if group.Visibility == "internal" {
		return nil
	}
	role, err := s.EffectiveGroupRole(ctx, actor.UserID, group.ID)
	if err != nil {
		return err
	}
	if role < 10 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) AuthorizeGroupOwner(ctx context.Context, actor *auth.Actor, groupID int64) error {
	if actor == nil {
		return ErrUnauthenticated
	}
	role, err := s.EffectiveGroupRole(ctx, actor.UserID, groupID)
	if err != nil {
		return err
	}
	if role < 50 {
		return ErrForbidden
	}
	return nil
}

func (s *Service) AuthorizeProjectMetadata(ctx context.Context, actor *auth.Actor, project projects.Project) error {
	if project.Visibility == "public" {
		return nil
	}
	if actor == nil {
		return ErrUnauthenticated
	}
	if project.Visibility == "internal" {
		return nil
	}
	role, err := s.EffectiveProjectRole(ctx, actor.UserID, project.ID)
	if err != nil {
		return err
	}
	if role < 10 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) AuthorizeCreateProject(ctx context.Context, actor *auth.Actor, namespaceID int64) error {
	if actor == nil {
		return ErrUnauthenticated
	}
	var kind string
	var ownerID sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT kind, owner_id FROM namespaces WHERE id = $1`, namespaceID).Scan(&kind, &ownerID); err != nil {
		return ErrNotFound
	}
	if kind == "personal" {
		if ownerID.Valid && ownerID.Int64 == actor.UserID {
			return nil
		}
		return ErrNotFound
	}
	role, err := s.EffectiveGroupRole(ctx, actor.UserID, namespaceID)
	if err != nil {
		return err
	}
	if role < 30 {
		return ErrForbidden
	}
	return nil
}
