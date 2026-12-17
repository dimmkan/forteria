package projects

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"forteria.dev/forteria/internal/namespaces"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound     = errors.New("project not found")
	ErrInvalidInput = errors.New("invalid project input")
	ErrConflict     = errors.New("project already exists")
	ErrInvalidState = errors.New("project lifecycle state does not allow this operation")
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Project struct {
	ID                          int64               `json:"id"`
	NamespaceID                 int64               `json:"namespace_id"`
	CreatorID                   int64               `json:"creator_id"`
	NamespacePath               string              `json:"namespace_path"`
	NamespaceName               string              `json:"namespace_name"`
	NamespaceKind               string              `json:"namespace_kind"`
	NamespaceVisibility         string              `json:"namespace_visibility"`
	NamespaceAncestors          []NamespaceAncestor `json:"namespace_ancestors,omitempty"`
	NamespaceAncestorsTruncated bool                `json:"namespace_ancestors_truncated,omitempty"`
	RootNamespaceID             int64               `json:"root_namespace_id,omitempty"`
	Name                        string              `json:"name"`
	Path                        string              `json:"path"`
	PathWithNamespace           string              `json:"path_with_namespace"`
	Description                 string              `json:"description"`
	Visibility                  string              `json:"visibility"`
	DefaultBranch               string              `json:"default_branch,omitempty"`
	WebURL                      string              `json:"web_url"`
	HTTPURLToRepo               string              `json:"http_url_to_repo"`
	StorageName                 string              `json:"storage_name"`
	RelativePath                string              `json:"relative_path"`
	RepositoryState             string              `json:"repository_state"`
	LastErrorCode               string              `json:"last_error_code,omitempty"`
	OperationID                 string              `json:"operation_id"`
	OperationKind               string              `json:"operation_kind"`
	AccessLevel                 int                 `json:"access_level,omitempty"`
	CreatedAt                   time.Time           `json:"created_at"`
	UpdatedAt                   time.Time           `json:"updated_at"`
}

type ListOptions struct {
	UserID     int64
	Search     string
	Visibility string
	Page       int
	PerPage    int
}

type ProjectPage struct {
	Projects []Project
	Total    int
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
	return s.CreateProjectInNamespaceWithDescription(ctx, creatorID, namespaceID, path, name, "", visibility)
}

func (s *Store) CreateProjectInNamespaceWithDescription(ctx context.Context, creatorID, namespaceID int64, path, name, description, visibility string) (Project, error) {
	name = strings.TrimSpace(name)
	if !validAttributes(path, name, description, visibility) {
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
	var namespaceKind, namespaceVisibility, namespacePath string
	if err := tx.QueryRowContext(ctx, `SELECT kind, visibility, full_path FROM namespaces WHERE id = $1`, namespaceID).Scan(&namespaceKind, &namespaceVisibility, &namespacePath); err != nil {
		return Project{}, err
	}
	if namespaceKind == "group" && !namespaces.VisibilityAllowed(visibility, namespaceVisibility) {
		return Project{}, ErrInvalidInput
	}
	var collision bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM namespaces WHERE lower(full_path) = lower($1)) OR
		       EXISTS(SELECT 1 FROM projects WHERE namespace_id = $2 AND lower(name) = lower($3) AND lower(path) <> lower($4))`,
		namespacePath+"/"+path, namespaceID, name, path).Scan(&collision); err != nil {
		return Project{}, err
	}
	if collision {
		return Project{}, ErrConflict
	}
	var projectID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO projects(namespace_id, creator_id, name, path, description, visibility)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING RETURNING id`, namespaceID, creatorID, name, path, description, visibility).Scan(&projectID)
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

func (s *Store) FindByFullPath(ctx context.Context, fullPath string) (Project, error) {
	separator := strings.LastIndex(fullPath, "/")
	if separator <= 0 || separator == len(fullPath)-1 {
		return Project{}, ErrNotFound
	}
	return s.FindByPath(ctx, fullPath[:separator], fullPath[separator+1:])
}

func (s *Store) FindByRelativePath(ctx context.Context, relativePath string) (Project, error) {
	return s.find(ctx, `r.relative_path = $1`, relativePath)
}

func (s *Store) find(ctx context.Context, condition string, args ...any) (Project, error) {
	var project Project
	var lastError sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT p.id, p.namespace_id, p.creator_id, n.full_path, n.name, n.kind, n.visibility,
		       p.name, p.path, p.description, p.visibility, p.created_at, p.updated_at,
		       r.storage_name, r.relative_path, r.state, r.operation_id, r.operation_kind, r.last_error_code
		FROM projects p
		JOIN namespaces n ON n.id = p.namespace_id
		JOIN repositories r ON r.project_id = p.id
		WHERE `+condition, args...).Scan(
		&project.ID, &project.NamespaceID, &project.CreatorID, &project.NamespacePath, &project.NamespaceName, &project.NamespaceKind, &project.NamespaceVisibility,
		&project.Name, &project.Path, &project.Description, &project.Visibility, &project.CreatedAt, &project.UpdatedAt,
		&project.StorageName, &project.RelativePath, &project.RepositoryState, &project.OperationID, &project.OperationKind, &lastError)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return project, err
	}
	project.PathWithNamespace = project.NamespacePath + "/" + project.Path
	project.WebURL = "/" + project.PathWithNamespace
	project.LastErrorCode = lastError.String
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

func (s *Store) ListAccessible(ctx context.Context, options ListOptions) (ProjectPage, error) {
	conditions := []string{`r.state <> 'deleted'`, `(
		p.visibility = 'public' OR ($1 > 0 AND p.visibility = 'internal') OR
		EXISTS(SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $1) OR
		EXISTS(
			WITH RECURSIVE ancestors AS (
			  SELECT id, parent_id FROM namespaces WHERE id = p.namespace_id
			  UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
			)
			SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		))`}
	args := []any{options.UserID}
	if options.Visibility != "" {
		args = append(args, options.Visibility)
		conditions = append(conditions, fmt.Sprintf("p.visibility = $%d", len(args)))
	}
	for _, term := range strings.Fields(options.Search) {
		args = append(args, "%"+escapeLike(strings.ToLower(term))+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		conditions = append(conditions, fmt.Sprintf(`(
			lower(p.name) LIKE %s ESCAPE '\' OR lower(p.path) LIKE %s ESCAPE '\' OR
			lower(n.full_path) LIKE %s ESCAPE '\' OR lower(p.description) LIKE %s ESCAPE '\'
		)`, placeholder, placeholder, placeholder, placeholder))
	}
	where := strings.Join(conditions, " AND ")
	from := `FROM projects p JOIN namespaces n ON n.id = p.namespace_id JOIN repositories r ON r.project_id = p.id WHERE `
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) `+from+where, args...).Scan(&total); err != nil {
		return ProjectPage{}, err
	}
	args = append(args, options.PerPage, (options.Page-1)*options.PerPage)
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.namespace_id, p.creator_id, n.full_path, n.name, n.kind, n.visibility,
		       p.name, p.path, p.description, p.visibility, p.created_at, p.updated_at,
		       r.storage_name, r.relative_path, r.state, r.operation_id, r.operation_kind, r.last_error_code
		`+from+where+` ORDER BY p.created_at DESC, p.id DESC LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return ProjectPage{}, err
	}
	defer rows.Close()
	result := ProjectPage{Projects: []Project{}, Total: total}
	for rows.Next() {
		var project Project
		var lastError sql.NullString
		if err := rows.Scan(
			&project.ID, &project.NamespaceID, &project.CreatorID, &project.NamespacePath, &project.NamespaceName, &project.NamespaceKind, &project.NamespaceVisibility,
			&project.Name, &project.Path, &project.Description, &project.Visibility, &project.CreatedAt, &project.UpdatedAt,
			&project.StorageName, &project.RelativePath, &project.RepositoryState, &project.OperationID, &project.OperationKind, &lastError); err != nil {
			return ProjectPage{}, err
		}
		project.PathWithNamespace = project.NamespacePath + "/" + project.Path
		project.WebURL = "/" + project.PathWithNamespace
		project.LastErrorCode = lastError.String
		result.Projects = append(result.Projects, project)
	}
	return result, rows.Err()
}

func (s *Store) Update(ctx context.Context, id int64, name, projectPath, description, visibility *string) (Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return Project{}, err
	}
	var currentName, currentPath, currentDescription, currentVisibility, namespacePath, namespaceVisibility, state string
	err = tx.QueryRowContext(ctx, `
		SELECT p.name, p.path, p.description, p.visibility, n.full_path, n.visibility, r.state
		FROM projects p JOIN namespaces n ON n.id = p.namespace_id JOIN repositories r ON r.project_id = p.id
		WHERE p.id = $1 FOR UPDATE OF p`, id).Scan(
		&currentName, &currentPath, &currentDescription, &currentVisibility, &namespacePath, &namespaceVisibility, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, err
	}
	if state == "deleting" || state == "deleted" {
		return Project{}, ErrInvalidState
	}
	newName, newPath, newDescription, newVisibility := currentName, currentPath, currentDescription, currentVisibility
	if name != nil {
		newName = strings.TrimSpace(*name)
	}
	if projectPath != nil {
		newPath = *projectPath
	}
	if description != nil {
		newDescription = *description
	}
	if visibility != nil {
		newVisibility = *visibility
	}
	if !validAttributes(newPath, newName, newDescription, newVisibility) || !namespaces.VisibilityAllowed(newVisibility, namespaceVisibility) {
		return Project{}, ErrInvalidInput
	}
	var collision bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM namespaces WHERE lower(full_path) = lower($1)) OR
		       EXISTS(SELECT 1 FROM projects WHERE namespace_id = (SELECT namespace_id FROM projects WHERE id = $2)
		              AND id <> $2 AND lower(name) = lower($3))`,
		namespacePath+"/"+newPath, id, newName).Scan(&collision); err != nil {
		return Project{}, err
	}
	if collision {
		return Project{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE projects SET name = $2, path = $3, description = $4, visibility = $5, updated_at = now() WHERE id = $1`,
		id, newName, newPath, newDescription, newVisibility)
	if isProjectUniqueViolation(err) {
		return Project{}, ErrConflict
	}
	if err != nil {
		return Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return Project{}, err
	}
	return s.FindByID(ctx, id)
}

func validAttributes(projectPath, name, description, visibility string) bool {
	return namespaces.ValidPath(projectPath, false) && name != "" && utf8.RuneCountInString(name) <= 255 &&
		utf8.RuneCountInString(description) <= 2000 && namespaces.ValidVisibility(visibility)
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

func isProjectUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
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
