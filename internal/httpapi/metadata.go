package httpapi

import (
	"context"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/groups"
	"forteria.dev/forteria/internal/namespaces"
	"forteria.dev/forteria/internal/projects"
)

func (h *BrowserHandler) readableGroups(ctx context.Context, actor *auth.Actor, ids []int64) (map[int64]bool, error) {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return h.permissions.ReadableGroupIDs(ctx, actor, unique)
}

func filterAncestors(ancestors []namespaces.Ancestor, readable map[int64]bool) ([]namespaces.Ancestor, bool) {
	filtered := make([]namespaces.Ancestor, 0, len(ancestors))
	for _, ancestor := range ancestors {
		if readable[ancestor.ID] {
			filtered = append(filtered, ancestor)
		}
	}
	return filtered, len(filtered) != len(ancestors)
}

func readableParent(parentID *int64, readable map[int64]bool) *int64 {
	if parentID != nil && !readable[*parentID] {
		return nil
	}
	return parentID
}

func (h *BrowserHandler) authorizeGroupDTOs(ctx context.Context, actor *auth.Actor, values []groups.Group) ([]groups.Group, error) {
	ids := make([]int64, 0, len(values))
	for _, group := range values {
		if group.ParentID != nil {
			ids = append(ids, *group.ParentID)
		}
		for _, ancestor := range group.Ancestors {
			ids = append(ids, ancestor.ID)
		}
	}
	readable, err := h.readableGroups(ctx, actor, ids)
	if err != nil {
		return nil, err
	}
	for index := range values {
		values[index].ParentID = readableParent(values[index].ParentID, readable)
		values[index].Ancestors, values[index].AncestorsTruncated = filterAncestors(values[index].Ancestors, readable)
	}
	return values, nil
}

func (h *BrowserHandler) authorizeChildDTOs(ctx context.Context, actor *auth.Actor, values []groups.Child) ([]groups.Child, error) {
	ids := make([]int64, 0, len(values))
	for _, child := range values {
		if child.ParentID != nil {
			ids = append(ids, *child.ParentID)
		}
	}
	readable, err := h.readableGroups(ctx, actor, ids)
	if err != nil {
		return nil, err
	}
	for index := range values {
		values[index].ParentID = readableParent(values[index].ParentID, readable)
	}
	return values, nil
}

func (h *BrowserHandler) authorizeProjectDTOs(ctx context.Context, actor *auth.Actor, values []projects.Project) ([]projects.Project, error) {
	namespaceIDs := make([]int64, 0, len(values))
	for _, project := range values {
		namespaceIDs = append(namespaceIDs, project.NamespaceID)
	}
	ancestors, err := h.projects.NamespaceAncestorsByNamespace(ctx, namespaceIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(values))
	for _, project := range values {
		ids = append(ids, project.RootNamespaceID)
		for _, ancestor := range ancestors[project.NamespaceID] {
			ids = append(ids, ancestor.ID)
		}
	}
	readable, err := h.readableGroups(ctx, actor, ids)
	if err != nil {
		return nil, err
	}
	for index := range values {
		project := &values[index]
		project.NamespaceAncestors, project.NamespaceAncestorsTruncated = filterAncestors(ancestors[project.NamespaceID], readable)
		if project.RootNamespaceID > 0 && !readable[project.RootNamespaceID] {
			project.RootNamespaceID = 0
		}
	}
	return values, nil
}

func (h *BrowserHandler) authorizeNamespaceDTOs(ctx context.Context, actor *auth.Actor, values []projects.Namespace) ([]projects.Namespace, error) {
	namespaceIDs := make([]int64, 0, len(values))
	for _, namespace := range values {
		namespaceIDs = append(namespaceIDs, namespace.ID)
	}
	ancestors, err := h.projects.NamespaceAncestorsByNamespace(ctx, namespaceIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0)
	for _, items := range ancestors {
		for _, ancestor := range items {
			ids = append(ids, ancestor.ID)
		}
	}
	readable, err := h.readableGroups(ctx, actor, ids)
	if err != nil {
		return nil, err
	}
	for index := range values {
		values[index].NamespaceAncestors, values[index].NamespaceAncestorsTruncated = filterAncestors(ancestors[values[index].ID], readable)
	}
	return values, nil
}
