package permissions

import (
	"context"
	"errors"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/projects"
)

var (
	ErrUnauthenticated = errors.New("authentication required")
	ErrForbidden       = errors.New("repository access forbidden")
	ErrNotFound        = errors.New("project not found")
)

type Service struct {
	projects *projects.Store
}

func NewService(projects *projects.Store) *Service {
	return &Service{projects: projects}
}

func (s *Service) AuthorizeRead(ctx context.Context, actor *auth.Actor, project projects.Project) error {
	if project.RepositoryState != "ready" {
		return ErrNotFound
	}
	switch project.Visibility {
	case "public":
		if actor == nil || actor.CanReadRepository() {
			return nil
		}
		return ErrForbidden
	case "internal":
		if actor == nil {
			return ErrUnauthenticated
		}
		if !actor.CanReadRepository() {
			return ErrForbidden
		}
		return nil
	case "private":
		if actor == nil {
			return ErrUnauthenticated
		}
		if !actor.CanReadRepository() {
			return ErrForbidden
		}
		member, err := s.projects.Member(ctx, project.ID, actor.UserID)
		if err != nil {
			return err
		}
		if !member {
			return ErrNotFound
		}
		return nil
	default:
		return ErrNotFound
	}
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
	member, err := s.projects.Member(ctx, project.ID, actor.UserID)
	if err != nil {
		return err
	}
	if !member {
		if project.Visibility == "private" {
			return ErrNotFound
		}
		return ErrForbidden
	}
	return nil
}

func (s *Service) AuthorizeInternalWrite(ctx context.Context, userID int64, project projects.Project) error {
	if project.RepositoryState != "ready" {
		return ErrNotFound
	}
	member, err := s.projects.Member(ctx, project.ID, userID)
	if err != nil {
		return err
	}
	if !member {
		return ErrForbidden
	}
	return nil
}
