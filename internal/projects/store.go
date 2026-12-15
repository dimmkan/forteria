package projects

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"forteria.dev/forteria/internal/namespaces"
)

var (
	ErrNotFound     = errors.New("project not found")
	ErrInvalidInput = errors.New("invalid project input")
	ErrConflict     = errors.New("project already exists")
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Project struct {
	ID              int64  `json:"id"`
	NamespaceID     int64  `json:"namespace_id"`
	CreatorID       int64  `json:"creator_id"`
	NamespacePath   string `json:"namespace_path"`
	NamespaceKind   string `json:"namespace_kind"`
	RootNamespaceID int64  `json:"root_namespace_id"`
	Name            string `json:"name"`
	Path            string `json:"path"`
	Visibility      string `json:"visibility"`
	StorageName     string `json:"storage_name"`
	RelativePath    string `json:"relative_path"`
	RepositoryState string `json:"repository_state"`
	OperationID     string `json:"operation_id"`
	OperationKind   string `json:"operation_kind"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) CreateUser(ctx context.Context, username string) (User, error) {
	if !namespaces.ValidPath(username, true) {
		return User{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return User{}, err
	}
	var reserved bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM reserved_paths WHERE path = lower($1))`, username).Scan(&reserved); err != nil {
		return User{}, err
	}
	if reserved {
		return User{}, ErrInvalidInput
	}
	var user User
	user.Username = username
	if _, err := tx.ExecContext(ctx, `INSERT INTO users(username, name) VALUES ($1, $1) ON CONFLICT DO NOTHING`, username); err != nil {
		return User{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT id, username FROM users WHERE lower(username) = lower($1)`, username).Scan(&user.ID, &user.Username); err != nil {
		return User{}, err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO namespaces(owner_id, kind, path, full_path, depth, visibility, name)
		VALUES ($1, 'personal', $2, $2, 0, 'public', $2) ON CONFLICT DO NOTHING`, user.ID, username); err != nil {
		return User{}, err
	}
	return user, tx.Commit()
}

func (s *Store) CreateProject(ctx context.Context, ownerID int64, path, name, visibility string) (Project, error) {
	var namespaceID int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM namespaces WHERE owner_id = $1 AND kind = 'personal'`, ownerID).Scan(&namespaceID); err != nil {
		return Project{}, err
	}
	return s.CreateProjectInNamespace(ctx, ownerID, namespaceID, path, name, visibility)
}

func (s *Store) CreateProjectInNamespace(ctx context.Context, creatorID, namespaceID int64, path, name, visibility string) (Project, error) {
	if !namespaces.ValidPath(path, false) || name == "" || !namespaces.ValidVisibility(visibility) {
		return Project{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return Project{}, err
	}
	var namespaceKind, namespaceVisibility string
	if err := tx.QueryRowContext(ctx, `SELECT kind, visibility FROM namespaces WHERE id = $1`, namespaceID).Scan(&namespaceKind, &namespaceVisibility); err != nil {
		return Project{}, err
	}
	if namespaceKind == "group" && !namespaces.VisibilityAllowed(visibility, namespaceVisibility) {
		return Project{}, ErrInvalidInput
	}
	var projectID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO projects(namespace_id, creator_id, name, path, visibility)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING RETURNING id`, namespaceID, creatorID, name, path, visibility).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		if err := tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE namespace_id = $1 AND lower(path) = lower($2)`, namespaceID, path).Scan(&projectID); err != nil {
			return Project{}, err
		}
	} else if err != nil {
		return Project{}, err
	}
	if namespaceKind == "personal" {
		var ownerID int64
		if err := tx.QueryRowContext(ctx, `SELECT owner_id FROM namespaces WHERE id = $1`, namespaceID).Scan(&ownerID); err != nil {
			return Project{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_members(project_id, user_id, access_level)
			VALUES ($1, $2, 50) ON CONFLICT DO NOTHING`, projectID, ownerID); err != nil {
			return Project{}, err
		}
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM repositories WHERE project_id = $1)`, projectID).Scan(&exists); err != nil {
		return Project{}, err
	}
	if !exists {
		relativePath, err := NewRelativePath()
		if err != nil {
			return Project{}, err
		}
		operationID, err := NewOperationID()
		if err != nil {
			return Project{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO repositories(project_id, relative_path, state, operation_id, operation_kind)
			VALUES ($1, $2, 'creating', $3, 'create')`, projectID, relativePath, operationID); err != nil {
			return Project{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}
	return s.FindByID(ctx, projectID)
}

func (s *Store) FindByID(ctx context.Context, id int64) (Project, error) {
	return s.find(ctx, `p.id = $1`, id)
}

func (s *Store) FindByPath(ctx context.Context, namespacePath, projectPath string) (Project, error) {
	return s.find(ctx, `lower(n.full_path) = lower($1) AND lower(p.path) = lower($2)`, namespacePath, projectPath)
}

func (s *Store) FindByRelativePath(ctx context.Context, relativePath string) (Project, error) {
	return s.find(ctx, `r.relative_path = $1`, relativePath)
}

func (s *Store) find(ctx context.Context, condition string, args ...any) (Project, error) {
	var project Project
	err := s.db.QueryRowContext(ctx, `
		SELECT p.id, p.namespace_id, p.creator_id, n.full_path, n.kind, p.name, p.path, p.visibility,
		       r.storage_name, r.relative_path, r.state, r.operation_id, r.operation_kind
		FROM projects p
		JOIN namespaces n ON n.id = p.namespace_id
		JOIN repositories r ON r.project_id = p.id
		WHERE `+condition, args...).Scan(
		&project.ID, &project.NamespaceID, &project.CreatorID, &project.NamespacePath, &project.NamespaceKind,
		&project.Name, &project.Path, &project.Visibility, &project.StorageName,
		&project.RelativePath, &project.RepositoryState, &project.OperationID, &project.OperationKind)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return project, err
	}
	err = s.db.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT id, parent_id FROM namespaces WHERE id = $1
		  UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		) SELECT id FROM ancestors WHERE parent_id IS NULL`, project.NamespaceID).Scan(&project.RootNamespaceID)
	return project, err
}

func (s *Store) ListPending(ctx context.Context, limit int) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.namespace_id, p.creator_id, n.full_path, p.name, p.path, p.visibility,
		       r.storage_name, r.relative_path, r.state, r.operation_id, r.operation_kind
		FROM repositories r
		JOIN projects p ON p.id = r.project_id
		JOIN namespaces n ON n.id = p.namespace_id
		WHERE r.state IN ('creating', 'deleting')
		ORDER BY r.operation_started_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Project
	for rows.Next() {
		var project Project
		if err := rows.Scan(&project.ID, &project.NamespaceID, &project.CreatorID, &project.NamespacePath,
			&project.Name, &project.Path, &project.Visibility, &project.StorageName,
			&project.RelativePath, &project.RepositoryState, &project.OperationID, &project.OperationKind); err != nil {
			return nil, err
		}
		result = append(result, project)
	}
	return result, rows.Err()
}

func (s *Store) Member(ctx context.Context, projectID, userID int64) (bool, error) {
	var member bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM project_members WHERE project_id = $1 AND user_id = $2 AND access_level >= 30)`,
		projectID, userID).Scan(&member)
	return member, err
}

func NewRelativePath() (string, error) {
	value, err := randomHex(16)
	return "@forteria/" + value + ".git", err
}

func NewOperationID() (string, error) {
	return randomHex(16)
}

func randomHex(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func validVisibility(value string) bool {
	return value == "private" || value == "internal" || value == "public"
}

func RepositoryTimeout() time.Duration {
	return 20 * time.Second
}
