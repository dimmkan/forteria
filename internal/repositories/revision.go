package repositories

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"forteria.dev/forteria/internal/projects"
)

type revisionSelector struct {
	kind string
	name string
}

type ResolvedRevision struct {
	Ref    string
	Type   string
	Exists bool
}

func parseRevision(value, refType string) (revisionSelector, error) {
	if len(value) > 1024 || !utf8.ValidString(value) {
		return revisionSelector{}, ErrNotFound
	}
	for _, character := range value {
		if character <= 31 || character == 127 {
			return revisionSelector{}, ErrNotFound
		}
	}
	kind := ""
	switch refType {
	case "":
	case "heads", "branch":
		kind = "heads"
	case "tags", "tag":
		kind = "tags"
	case "commit":
		kind = "commit"
	default:
		return revisionSelector{}, ErrNotFound
	}
	if value == "" {
		if kind != "" && kind != "heads" {
			return revisionSelector{}, ErrNotFound
		}
		return revisionSelector{}, nil
	}
	if isFullCommitID(value) {
		if kind != "" && kind != "commit" {
			return revisionSelector{}, ErrNotFound
		}
		return revisionSelector{kind: "commit", name: value}, nil
	}
	if kind == "commit" {
		return revisionSelector{}, ErrNotFound
	}
	name := value
	explicitKind := ""
	switch {
	case strings.HasPrefix(value, "refs/heads/"):
		explicitKind = "heads"
		name = strings.TrimPrefix(value, "refs/heads/")
	case strings.HasPrefix(value, "refs/tags/"):
		explicitKind = "tags"
		name = strings.TrimPrefix(value, "refs/tags/")
	case strings.HasPrefix(value, "refs/"):
		return revisionSelector{}, ErrNotFound
	}
	if (kind != "" && explicitKind != "" && kind != explicitKind) || !validReferenceName(name) {
		return revisionSelector{}, ErrNotFound
	}
	if explicitKind != "" {
		kind = explicitKind
	}
	return revisionSelector{kind: kind, name: name}, nil
}

func isFullCommitID(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, character := range value {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') && (character < 'A' || character > 'F') {
			return false
		}
	}
	return true
}

func validReferenceName(value string) bool {
	if value == "" || value == "@" || strings.HasPrefix(value, "/") || strings.HasSuffix(value, "/") ||
		strings.HasPrefix(value, ".") || strings.HasSuffix(value, ".") || strings.Contains(value, "..") ||
		strings.Contains(value, "@{") || strings.ContainsAny(value, "\\^~:?*[\x00") {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	for _, character := range value {
		if character <= 32 || character == 127 {
			return false
		}
	}
	return true
}

func (r *Reader) ResolveRevision(ctx context.Context, project projects.Project, value, refType string) (ResolvedRevision, error) {
	selector, err := parseRevision(value, refType)
	if err != nil {
		return ResolvedRevision{}, err
	}
	if selector.kind == "" && selector.name == "" {
		defaultBranch, err := r.DefaultBranch(ctx, project)
		if err != nil {
			return ResolvedRevision{}, err
		}
		selector = revisionSelector{kind: "heads", name: defaultBranch}
		exists, err := r.namedRefExists(ctx, project, "heads", defaultBranch)
		if err != nil {
			return ResolvedRevision{}, err
		}
		if !exists {
			return ResolvedRevision{Ref: "refs/heads/" + defaultBranch, Type: "heads"}, nil
		}
	}
	if selector.kind == "commit" {
		exists, err := r.commitExists(ctx, project, selector.name)
		if err != nil {
			return ResolvedRevision{}, err
		}
		if !exists {
			return ResolvedRevision{}, ErrNotFound
		}
		return ResolvedRevision{Ref: selector.name, Type: "commit", Exists: true}, nil
	}
	kinds := []string{selector.kind}
	if selector.kind == "" {
		kinds = []string{"heads", "tags"}
	}
	for _, kind := range kinds {
		exists, err := r.namedRefExists(ctx, project, kind, selector.name)
		if err != nil {
			return ResolvedRevision{}, err
		}
		if !exists {
			continue
		}
		qualified := "refs/" + kind + "/" + selector.name
		commitExists, err := r.commitExists(ctx, project, qualified)
		if err != nil {
			return ResolvedRevision{}, err
		}
		if !commitExists {
			return ResolvedRevision{}, ErrNotFound
		}
		return ResolvedRevision{Ref: qualified, Type: kind, Exists: true}, nil
	}
	return ResolvedRevision{}, ErrNotFound
}

func (r *Reader) namedRefExists(ctx context.Context, project projects.Project, kind, name string) (bool, error) {
	token := ""
	for {
		page := Page{Number: 1, PerPage: 100, PageToken: token}
		if kind == "heads" {
			branches, next, _, err := r.Branches(ctx, project, page, false, "")
			if err != nil {
				return false, err
			}
			for _, branch := range branches {
				if branch.Name == name {
					return true, nil
				}
			}
			token = next
		} else if kind == "tags" {
			tags, next, err := r.Tags(ctx, project, page, "")
			if err != nil {
				return false, err
			}
			for _, tag := range tags {
				if tag.Name == name {
					return true, nil
				}
			}
			token = next
		} else {
			return false, errors.New("unsupported reference kind")
		}
		if token == "" {
			return false, nil
		}
	}
}
