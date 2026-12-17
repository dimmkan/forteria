package projects

import "context"

type NamespaceAncestor struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	FullPath string `json:"full_path"`
	WebURL   string `json:"web_url"`
}

func (s *Store) NamespaceAncestors(ctx context.Context, namespaceID int64) ([]NamespaceAncestor, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT n.id, n.parent_id, n.name, n.path, n.full_path, n.depth, n.kind
		  FROM namespaces n WHERE n.id = $1
		  UNION ALL
		  SELECT p.id, p.parent_id, p.name, p.path, p.full_path, p.depth, p.kind
		  FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		)
		SELECT id, name, path, full_path FROM ancestors WHERE kind = 'group' ORDER BY depth, id`, namespaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ancestors := []NamespaceAncestor{}
	for rows.Next() {
		var ancestor NamespaceAncestor
		if err := rows.Scan(&ancestor.ID, &ancestor.Name, &ancestor.Path, &ancestor.FullPath); err != nil {
			return nil, err
		}
		ancestor.WebURL = "/groups/" + ancestor.FullPath
		ancestors = append(ancestors, ancestor)
	}
	return ancestors, rows.Err()
}
