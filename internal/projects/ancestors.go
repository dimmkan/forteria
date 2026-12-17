package projects

import (
	"context"

	"forteria.dev/forteria/internal/namespaces"
)

type NamespaceAncestor = namespaces.Ancestor

func (s *Store) NamespaceAncestors(ctx context.Context, namespaceID int64) ([]NamespaceAncestor, error) {
	ancestors, err := s.NamespaceAncestorsByNamespace(ctx, []int64{namespaceID})
	if err != nil {
		return nil, err
	}
	return ancestors[namespaceID], nil
}

func (s *Store) NamespaceAncestorsByNamespace(ctx context.Context, namespaceIDs []int64) (map[int64][]NamespaceAncestor, error) {
	unique := make([]int64, 0, len(namespaceIDs))
	seen := make(map[int64]struct{}, len(namespaceIDs))
	for _, namespaceID := range namespaceIDs {
		if namespaceID <= 0 {
			continue
		}
		if _, exists := seen[namespaceID]; exists {
			continue
		}
		seen[namespaceID] = struct{}{}
		unique = append(unique, namespaceID)
	}
	namespaceIDs = unique
	result := make(map[int64][]NamespaceAncestor, len(namespaceIDs))
	if len(namespaceIDs) == 0 {
		return result, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE ancestors AS (
		  SELECT n.id AS namespace_id, n.id, n.parent_id, n.name, n.path, n.full_path, n.depth, n.kind
		  FROM namespaces n WHERE n.id = ANY($1::bigint[])
		  UNION ALL
		  SELECT a.namespace_id, p.id, p.parent_id, p.name, p.path, p.full_path, p.depth, p.kind
		  FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		)
		SELECT namespace_id, id, name, path, full_path
		FROM ancestors WHERE kind = 'group' ORDER BY namespace_id, depth, id /* namespace-ancestors */`, namespaceIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var namespaceID int64
		var ancestor NamespaceAncestor
		if err := rows.Scan(&namespaceID, &ancestor.ID, &ancestor.Name, &ancestor.Path, &ancestor.FullPath); err != nil {
			return nil, err
		}
		ancestor.WebURL = "/groups/" + ancestor.FullPath
		result[namespaceID] = append(result[namespaceID], ancestor)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, namespaceID := range namespaceIDs {
		if result[namespaceID] == nil {
			result[namespaceID] = []NamespaceAncestor{}
		}
	}
	return result, nil
}
