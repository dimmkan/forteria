package permissions

import (
	"context"

	"forteria.dev/forteria/internal/auth"
)

func (s *Service) ReadableGroupIDs(ctx context.Context, actor *auth.Actor, groupIDs []int64) (map[int64]bool, error) {
	readable := make(map[int64]bool, len(groupIDs))
	if len(groupIDs) == 0 {
		return readable, nil
	}
	var userID int64
	if actor != nil {
		userID = actor.UserID
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.visibility = 'public' OR ($1 > 0 AND n.visibility = 'internal') OR EXISTS (
		  WITH RECURSIVE ancestors AS (
		    SELECT id, parent_id FROM namespaces WHERE id = n.id
		    UNION ALL SELECT p.id, p.parent_id FROM namespaces p JOIN ancestors a ON p.id = a.parent_id
		  )
		  SELECT 1 FROM group_members gm JOIN ancestors a ON a.id = gm.namespace_id WHERE gm.user_id = $1
		)
		FROM namespaces n
		WHERE n.kind = 'group' AND n.id = ANY($2::bigint[]) /* readable-group-metadata */`, userID, groupIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var allowed bool
		if err := rows.Scan(&id, &allowed); err != nil {
			return nil, err
		}
		readable[id] = allowed
	}
	return readable, rows.Err()
}

func (s *Service) EffectiveProjectRoles(ctx context.Context, userID int64, projectIDs []int64) (map[int64]int, error) {
	roles := make(map[int64]int, len(projectIDs))
	if userID <= 0 || len(projectIDs) == 0 {
		return roles, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE project_ancestors AS (
		  SELECT p.id AS project_id, n.id, n.parent_id
		  FROM projects p JOIN namespaces n ON n.id = p.namespace_id WHERE p.id = ANY($1::bigint[])
		  UNION ALL
		  SELECT pa.project_id, n.id, n.parent_id
		  FROM namespaces n JOIN project_ancestors pa ON n.id = pa.parent_id
		)
		SELECT p.id, GREATEST(
		  COALESCE((SELECT pm.access_level FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $2), 0),
		  COALESCE((SELECT MAX(gm.access_level) FROM group_members gm
		    JOIN project_ancestors pa ON pa.project_id = p.id AND pa.id = gm.namespace_id WHERE gm.user_id = $2), 0)
		)
		FROM projects p WHERE p.id = ANY($1::bigint[]) /* effective-project-roles */`, projectIDs, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var role int
		if err := rows.Scan(&id, &role); err != nil {
			return nil, err
		}
		roles[id] = role
	}
	return roles, rows.Err()
}
