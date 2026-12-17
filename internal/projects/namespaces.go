package projects

import (
	"context"
)

func (s *Store) NamespaceIDByPath(ctx context.Context, fullPath string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM namespaces WHERE lower(full_path) = lower($1)`, fullPath).Scan(&id)
	return id, err
}

type Namespace struct {
	ID                          int64               `json:"id"`
	Kind                        string              `json:"kind"`
	Name                        string              `json:"name"`
	Path                        string              `json:"path"`
	FullPath                    string              `json:"full_path"`
	Visibility                  string              `json:"visibility"`
	AccessLevel                 int                 `json:"access_level"`
	NamespaceAncestors          []NamespaceAncestor `json:"namespace_ancestors"`
	NamespaceAncestorsTruncated bool                `json:"namespace_ancestors_truncated"`
}

func (s *Store) ListAccessibleNamespaces(ctx context.Context, userID int64) ([]Namespace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.kind, n.name, n.path, n.full_path, n.visibility,
		  CASE WHEN n.kind = 'personal' THEN 50 ELSE COALESCE((
		    SELECT MAX(gm.access_level) FROM group_members gm WHERE gm.user_id = $1 AND gm.namespace_id IN (
		      WITH RECURSIVE ancestors AS (
		        SELECT id, parent_id FROM namespaces WHERE id = n.id
		        UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		      ) SELECT id FROM ancestors)), 0) END AS access_level
		FROM namespaces n
		WHERE (n.kind = 'personal' AND n.owner_id = $1) OR (n.kind = 'group' AND EXISTS (
		  WITH RECURSIVE ancestors AS (
		    SELECT id, parent_id FROM namespaces WHERE id = n.id
		    UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		  ) SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id
		  WHERE gm.user_id = $1 AND gm.access_level >= 30))
		ORDER BY lower(n.full_path)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Namespace{}
	for rows.Next() {
		var namespace Namespace
		if err := rows.Scan(&namespace.ID, &namespace.Kind, &namespace.Name, &namespace.Path,
			&namespace.FullPath, &namespace.Visibility, &namespace.AccessLevel); err != nil {
			return nil, err
		}
		if namespace.Kind == "personal" {
			namespace.Kind = "user"
		}
		result = append(result, namespace)
	}
	return result, rows.Err()
}
