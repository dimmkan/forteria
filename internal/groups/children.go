package groups

import (
	"context"
	"strings"
	"time"
)

type Ancestor struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	FullPath string `json:"full_path"`
	WebURL   string `json:"web_url"`
}

type Details struct {
	Ancestors     []Ancestor
	SubgroupCount int
	ProjectCount  int
	DirectMember  bool
}

type Child struct {
	ID            int64     `json:"id"`
	ParentID      *int64    `json:"parent_id"`
	Kind          string    `json:"kind"`
	Name          string    `json:"name"`
	Path          string    `json:"path"`
	FullPath      string    `json:"full_path"`
	Visibility    string    `json:"visibility"`
	WebURL        string    `json:"web_url"`
	AvatarURL     string    `json:"avatar_url"`
	UpdatedAt     time.Time `json:"updated_at"`
	SubgroupCount int       `json:"subgroup_count"`
	ProjectCount  int       `json:"project_count"`
	ChildrenCount int       `json:"children_count"`
	HasChildren   bool      `json:"has_children"`
	IsMatch       bool      `json:"is_match"`
}

type ChildrenPage struct {
	Children []Child
	Total    int
}

func (s *Store) Details(ctx context.Context, userID, groupID int64) (Details, error) {
	var details Details
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT p.id, p.parent_id, p.name, p.path, p.full_path, p.depth
		  FROM namespaces n JOIN namespaces p ON p.id = n.parent_id WHERE n.id = $1
		  UNION ALL
		  SELECT p.id, p.parent_id, p.name, p.path, p.full_path, p.depth
		  FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		)
		SELECT id, name, path, full_path FROM ancestors WHERE id IS DISTINCT FROM $1 ORDER BY depth, id`, groupID)
	if err != nil {
		return Details{}, err
	}
	defer rows.Close()
	details.Ancestors = []Ancestor{}
	for rows.Next() {
		var ancestor Ancestor
		if err := rows.Scan(&ancestor.ID, &ancestor.Name, &ancestor.Path, &ancestor.FullPath); err != nil {
			return Details{}, err
		}
		ancestor.WebURL = "/groups/" + ancestor.FullPath
		details.Ancestors = append(details.Ancestors, ancestor)
	}
	if err := rows.Err(); err != nil {
		return Details{}, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM namespaces n WHERE n.parent_id = $2 AND n.kind = 'group' AND (
		    n.visibility = 'public' OR ($1 > 0 AND n.visibility = 'internal') OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )),
		  (SELECT COUNT(*) FROM projects p JOIN repositories r ON r.project_id = p.id
		   WHERE p.namespace_id = $2 AND r.state NOT IN ('deleting', 'deleted') AND (
		    p.visibility = 'public' OR ($1 > 0 AND p.visibility = 'internal') OR
		    EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $1) OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = p.namespace_id
		        UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )),
		  EXISTS (SELECT 1 FROM group_members WHERE namespace_id = $2 AND user_id = $1)`, userID, groupID).Scan(
		&details.SubgroupCount, &details.ProjectCount, &details.DirectMember)
	return details, err
}

func (s *Store) ListChildren(ctx context.Context, userID, groupID int64, search, sort string, page, perPage int) (ChildrenPage, error) {
	searching := search != ""
	pattern := ""
	if searching {
		replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
		pattern = "%" + replacer.Replace(strings.ToLower(search)) + "%"
	}
	base := `
		WITH RECURSIVE subtree AS (
		  SELECT n.id FROM namespaces n WHERE n.id = $2
		  UNION ALL
		  SELECT n.id FROM namespaces n JOIN subtree s ON n.parent_id = s.id WHERE $4
		),
		matched AS (
		  SELECT n.id, n.parent_id, 'group' AS kind, n.name, n.path, n.full_path, n.visibility,
		    '/groups/' || n.full_path AS web_url, n.updated_at, TRUE AS is_match
		  FROM namespaces n
		  WHERE n.kind = 'group' AND n.id <> $2 AND (
		    ($4 AND n.id IN (SELECT id FROM subtree)) OR (NOT $4 AND n.parent_id = $2)
		  ) AND (NOT $4 OR lower(n.name) LIKE $3 ESCAPE '\' OR lower(n.path) LIKE $3 ESCAPE '\') AND (
		    n.visibility = 'public' OR ($1 > 0 AND n.visibility = 'internal') OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )
		  UNION ALL
		  SELECT p.id, p.namespace_id, 'project' AS kind, p.name, p.path,
		    n.full_path || '/' || p.path AS full_path, p.visibility,
		    '/' || n.full_path || '/' || p.path AS web_url, p.updated_at, TRUE AS is_match
		  FROM projects p JOIN namespaces n ON n.id = p.namespace_id
		  JOIN repositories r ON r.project_id = p.id
		  WHERE r.state NOT IN ('deleting', 'deleted') AND (
		    ($4 AND p.namespace_id IN (SELECT id FROM subtree)) OR (NOT $4 AND p.namespace_id = $2)
		  ) AND (NOT $4 OR lower(p.name) LIKE $3 ESCAPE '\' OR lower(p.path) LIKE $3 ESCAPE '\') AND (
		    p.visibility = 'public' OR ($1 > 0 AND p.visibility = 'internal') OR
		    EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $1) OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = p.namespace_id
		        UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )
		)`
	args := []any{userID, groupID, pattern, searching}
	var total int
	if err := s.db.QueryRowContext(ctx, base+` SELECT COUNT(*) FROM matched`, args...).Scan(&total); err != nil {
		return ChildrenPage{}, err
	}
	direction := "ASC"
	if sort == "name_desc" {
		direction = "DESC"
	}
	query := base + `,
		paged AS (
		  SELECT * FROM matched ORDER BY lower(name) ` + direction + `, kind ASC, id ASC LIMIT $5 OFFSET $6
		),
		paged_ancestors AS (
		  SELECT n.id, n.parent_id, n.name, n.path, n.full_path, n.visibility, n.updated_at
		  FROM namespaces n JOIN (SELECT DISTINCT parent_id FROM paged WHERE parent_id IS NOT NULL AND parent_id <> $2) p ON n.id = p.parent_id
		  WHERE n.kind = 'group'
		  UNION ALL
		  SELECT p.id, p.parent_id, p.name, p.path, p.full_path, p.visibility, p.updated_at
		  FROM namespaces p JOIN paged_ancestors a ON p.id = a.parent_id
		  WHERE p.kind = 'group' AND p.id <> $2
		),
		combined AS (
		  SELECT id, parent_id, kind, name, path, full_path, visibility, web_url, updated_at, is_match FROM paged
		  UNION ALL
		  SELECT a.id, a.parent_id, 'group', a.name, a.path, a.full_path, a.visibility,
		    '/groups/' || a.full_path, a.updated_at, FALSE
		  FROM paged_ancestors a
		  WHERE a.visibility = 'public' OR ($1 > 0 AND a.visibility = 'internal') OR EXISTS (
		    WITH RECURSIVE ancestors AS (
		      SELECT id, parent_id FROM namespaces WHERE id = a.id
		      UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors x ON p.id = x.parent_id
		    ) SELECT 1 FROM group_members gm JOIN ancestors x ON x.id = gm.namespace_id WHERE gm.user_id = $1
		  )
		),
		deduplicated AS (
		  SELECT DISTINCT ON (kind, id) * FROM combined ORDER BY kind, id, is_match DESC
		)
		SELECT d.id, d.parent_id, d.kind, d.name, d.path, d.full_path, d.visibility, d.web_url, d.updated_at, d.is_match,
		  CASE WHEN d.kind = 'group' THEN (SELECT COUNT(*) FROM namespaces n WHERE n.parent_id = d.id AND n.kind = 'group' AND (
		    n.visibility = 'public' OR ($1 > 0 AND n.visibility = 'internal') OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )) ELSE 0 END,
		  CASE WHEN d.kind = 'group' THEN (SELECT COUNT(*) FROM projects p JOIN repositories r ON r.project_id = p.id
		   WHERE p.namespace_id = d.id AND r.state NOT IN ('deleting', 'deleted') AND (
		    p.visibility = 'public' OR ($1 > 0 AND p.visibility = 'internal') OR
		    EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $1) OR EXISTS (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = p.namespace_id
		        UNION ALL SELECT n.id, n.parent_id FROM namespaces n JOIN ancestors a ON n.id = a.parent_id
		      ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		    )
		  )) ELSE 0 END
		FROM deduplicated d ORDER BY lower(d.full_path), d.kind, d.id`
	args = append(args, perPage, (page-1)*perPage)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return ChildrenPage{}, err
	}
	defer rows.Close()
	result := ChildrenPage{Children: []Child{}, Total: total}
	for rows.Next() {
		var child Child
		if err := rows.Scan(&child.ID, &child.ParentID, &child.Kind, &child.Name, &child.Path, &child.FullPath,
			&child.Visibility, &child.WebURL, &child.UpdatedAt, &child.IsMatch, &child.SubgroupCount, &child.ProjectCount); err != nil {
			return ChildrenPage{}, err
		}
		child.ChildrenCount = child.SubgroupCount + child.ProjectCount
		child.HasChildren = child.Kind == "group" && child.ChildrenCount > 0
		result.Children = append(result.Children, child)
	}
	return result, rows.Err()
}
