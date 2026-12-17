package groups

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"forteria.dev/forteria/internal/namespaces"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound       = errors.New("group not found")
	ErrInvalidInput   = errors.New("invalid group input")
	ErrConflict       = errors.New("group path already exists")
	ErrNotEmpty       = errors.New("group is not empty")
	ErrLastOwner      = errors.New("last owner cannot be removed or demoted")
	ErrMemberNotFound = errors.New("member not found")
)

type Group struct {
	ID                 int64      `json:"id"`
	ParentID           *int64     `json:"parent_id"`
	Name               string     `json:"name"`
	Path               string     `json:"path"`
	FullPath           string     `json:"full_path"`
	FullName           string     `json:"full_name"`
	Description        string     `json:"description"`
	Visibility         string     `json:"visibility"`
	Depth              int        `json:"depth"`
	WebURL             string     `json:"web_url"`
	AccessLevel        int        `json:"access_level,omitempty"`
	SubgroupCount      int        `json:"subgroup_count"`
	ProjectCount       int        `json:"project_count"`
	CanCreateSubgroup  bool       `json:"can_create_subgroup"`
	CanCreateProject   bool       `json:"can_create_project"`
	CanLeaveGroup      bool       `json:"can_leave_group"`
	Ancestors          []Ancestor `json:"ancestors"`
	AncestorsTruncated bool       `json:"ancestors_truncated,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	Projects           []Project  `json:"projects,omitempty"`
	Subgroups          []Group    `json:"subgroups,omitempty"`
}

type Project struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Visibility string `json:"visibility"`
	WebURL     string `json:"web_url"`
}

type Member struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	Name        string    `json:"name"`
	AccessLevel int       `json:"access_level"`
	CreatedAt   time.Time `json:"created_at"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Create(ctx context.Context, creatorID int64, parentID *int64, name, path, visibility string) (Group, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 || !namespaces.ValidPath(path, true) || !namespaces.ValidVisibility(visibility) {
		return Group{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return Group{}, err
	}
	fullPath := path
	depth := 0
	if parentID == nil {
		var reserved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM reserved_paths WHERE path = lower($1))`, path).Scan(&reserved); err != nil {
			return Group{}, err
		}
		if reserved {
			return Group{}, ErrInvalidInput
		}
	} else {
		var kind, parentPath, parentVisibility string
		var parentDepth int
		if err := tx.QueryRowContext(ctx, `SELECT kind, full_path, depth, visibility FROM namespaces WHERE id = $1`, *parentID).Scan(
			&kind, &parentPath, &parentDepth, &parentVisibility); err != nil {
			return Group{}, ErrInvalidInput
		}
		if kind != "group" || parentDepth >= namespaces.MaxDepth || !namespaces.VisibilityAllowed(visibility, parentVisibility) {
			return Group{}, ErrInvalidInput
		}
		fullPath = parentPath + "/" + path
		depth = parentDepth + 1
	}
	var projectCollision bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM projects p JOIN namespaces n ON n.id = p.namespace_id
		              WHERE lower(n.full_path || '/' || p.path) = lower($1))`, fullPath).Scan(&projectCollision); err != nil {
		return Group{}, err
	}
	if projectCollision {
		return Group{}, ErrConflict
	}
	var group Group
	err = tx.QueryRowContext(ctx, `
		INSERT INTO namespaces(kind, parent_id, name, path, full_path, depth, visibility)
		VALUES ('group', $1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at`, parentID, name, path, fullPath, depth, visibility).Scan(
		&group.ID, &group.CreatedAt, &group.UpdatedAt)
	if isUniqueViolation(err) {
		return Group{}, ErrConflict
	}
	if err != nil {
		return Group{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO group_members(namespace_id, user_id, access_level, created_by)
		VALUES ($1, $2, 50, $2)`, group.ID, creatorID); err != nil {
		return Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return Group{}, err
	}
	group.ParentID = parentID
	group.Name = name
	group.Path = path
	group.FullPath = fullPath
	group.FullName = name
	group.Visibility = visibility
	group.Depth = depth
	group.WebURL = "/groups/" + fullPath
	group.AccessLevel = 50
	return group, nil
}

func (s *Store) FindByID(ctx context.Context, id int64) (Group, error) {
	return s.find(ctx, `n.id = $1`, id)
}

func (s *Store) FindByPath(ctx context.Context, fullPath string) (Group, error) {
	return s.find(ctx, `lower(n.full_path) = lower($1)`, fullPath)
}

func (s *Store) find(ctx context.Context, condition string, args ...any) (Group, error) {
	var group Group
	err := s.db.QueryRowContext(ctx, `
		SELECT n.id, n.parent_id, n.name, n.path, n.full_path, n.visibility, n.depth, n.created_at, n.updated_at
		FROM namespaces n WHERE n.kind = 'group' AND `+condition, args...).Scan(
		&group.ID, &group.ParentID, &group.Name, &group.Path, &group.FullPath, &group.Visibility,
		&group.Depth, &group.CreatedAt, &group.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	group.FullName = group.Name
	group.WebURL = "/groups/" + group.FullPath
	return group, err
}

func (s *Store) List(ctx context.Context, userID int64, allAvailable bool, parentID *int64) ([]Group, error) {
	parentCondition := "TRUE"
	args := []any{userID, allAvailable}
	if parentID != nil {
		parentCondition = "n.parent_id = $3"
		args = append(args, *parentID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.parent_id, n.name, n.path, n.full_path, n.visibility, n.depth, n.created_at, n.updated_at,
		       COALESCE((SELECT MAX(gm.access_level) FROM group_members gm
		         WHERE gm.user_id = $1 AND gm.namespace_id IN (
		           WITH RECURSIVE ancestors AS (
		             SELECT id, parent_id FROM namespaces WHERE id = n.id
		             UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		           ) SELECT id FROM ancestors)), 0) AS access_level
		FROM namespaces n
		WHERE n.kind = 'group' AND `+parentCondition+` AND (
		  CASE WHEN $2 THEN
		    n.visibility = 'public' OR ($1 > 0 AND n.visibility = 'internal') OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1)
		  ELSE EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1)
		  END)
		ORDER BY lower(n.name), n.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []Group{}
	for rows.Next() {
		var group Group
		if err := rows.Scan(&group.ID, &group.ParentID, &group.Name, &group.Path, &group.FullPath,
			&group.Visibility, &group.Depth, &group.CreatedAt, &group.UpdatedAt, &group.AccessLevel); err != nil {
			return nil, err
		}
		group.FullName = group.Name
		group.WebURL = "/groups/" + group.FullPath
		groups = append(groups, group)
	}
	return groups, rows.Err()
}

func (s *Store) Update(ctx context.Context, id int64, name, path, visibility *string) (Group, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return Group{}, err
	}
	var current Group
	var parentPath, parentVisibility sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT n.id, n.parent_id, n.name, n.path, n.full_path, n.visibility, n.depth, n.created_at, n.updated_at,
		       p.full_path, p.visibility
		FROM namespaces n LEFT JOIN namespaces p ON p.id = n.parent_id
		WHERE n.id = $1 AND n.kind = 'group'`, id).Scan(
		&current.ID, &current.ParentID, &current.Name, &current.Path, &current.FullPath, &current.Visibility,
		&current.Depth, &current.CreatedAt, &current.UpdatedAt, &parentPath, &parentVisibility)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	if err != nil {
		return Group{}, err
	}
	newName, newPath, newVisibility := current.Name, current.Path, current.Visibility
	if name != nil {
		newName = strings.TrimSpace(*name)
	}
	if path != nil {
		newPath = *path
	}
	if visibility != nil {
		newVisibility = *visibility
	}
	if newName == "" || utf8.RuneCountInString(newName) > 255 || !namespaces.ValidPath(newPath, true) || !namespaces.ValidVisibility(newVisibility) {
		return Group{}, ErrInvalidInput
	}
	if current.ParentID == nil {
		var reserved bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM reserved_paths WHERE path = lower($1))`, newPath).Scan(&reserved); err != nil {
			return Group{}, err
		}
		if reserved {
			return Group{}, ErrInvalidInput
		}
	} else if !namespaces.VisibilityAllowed(newVisibility, parentVisibility.String) {
		return Group{}, ErrInvalidInput
	}
	var incompatible bool
	if err := tx.QueryRowContext(ctx, `
		WITH RECURSIVE descendants AS (
		  SELECT id FROM namespaces WHERE id = $1
		  UNION ALL SELECT n.id FROM namespaces n JOIN descendants d ON n.parent_id = d.id
		)
		SELECT EXISTS(
		  SELECT 1 FROM namespaces n JOIN descendants d ON d.id = n.id
		  WHERE CASE n.visibility WHEN 'public' THEN 0 WHEN 'internal' THEN 10 ELSE 20 END <
		        CASE $2 WHEN 'public' THEN 0 WHEN 'internal' THEN 10 ELSE 20 END
		) OR EXISTS(
		  SELECT 1 FROM projects p JOIN descendants d ON d.id = p.namespace_id WHERE
		  CASE p.visibility WHEN 'public' THEN 0 WHEN 'internal' THEN 10 ELSE 20 END <
		  CASE $2 WHEN 'public' THEN 0 WHEN 'internal' THEN 10 ELSE 20 END
		)`, id, newVisibility).Scan(&incompatible); err != nil {
		return Group{}, err
	}
	if incompatible {
		return Group{}, ErrInvalidInput
	}
	newFullPath := newPath
	if parentPath.Valid {
		newFullPath = parentPath.String + "/" + newPath
	}
	var projectCollision bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM projects p JOIN namespaces n ON n.id = p.namespace_id
		              WHERE lower(n.full_path || '/' || p.path) = lower($1))`, newFullPath).Scan(&projectCollision); err != nil {
		return Group{}, err
	}
	if projectCollision {
		return Group{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `
		WITH RECURSIVE descendants AS (
		  SELECT id FROM namespaces WHERE id = $1
		  UNION ALL SELECT n.id FROM namespaces n JOIN descendants d ON n.parent_id = d.id
		)
		UPDATE namespaces n SET
		  path = CASE WHEN n.id = $1 THEN $2 ELSE n.path END,
		  name = CASE WHEN n.id = $1 THEN $3 ELSE n.name END,
		  visibility = CASE WHEN n.id = $1 THEN $4 ELSE n.visibility END,
		  full_path = $5 || substring(n.full_path from char_length($6) + 1),
		  updated_at = now()
		FROM descendants d WHERE n.id = d.id`, id, newPath, newName, newVisibility, newFullPath, current.FullPath)
	if isUniqueViolation(err) {
		return Group{}, ErrConflict
	}
	if err != nil {
		return Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return Group{}, err
	}
	return s.FindByID(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(741852964)`); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM namespaces WHERE id = $1 AND kind = 'group')`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	var nonempty bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM namespaces WHERE parent_id = $1) OR
		       EXISTS(SELECT 1 FROM projects WHERE namespace_id = $1)`, id).Scan(&nonempty); err != nil {
		return err
	}
	if nonempty {
		return ErrNotEmpty
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM namespaces WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListProjects(ctx context.Context, id int64) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.name, p.path, p.visibility FROM projects p WHERE p.namespace_id = $1 ORDER BY lower(p.name), p.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Project{}
	for rows.Next() {
		var project Project
		if err := rows.Scan(&project.ID, &project.Name, &project.Path, &project.Visibility); err != nil {
			return nil, err
		}
		result = append(result, project)
	}
	return result, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
