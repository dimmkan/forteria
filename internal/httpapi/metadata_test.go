package httpapi

import (
	"testing"

	"forteria.dev/forteria/internal/namespaces"
)

func TestFilterAncestorsPerItem(t *testing.T) {
	ancestors := []namespaces.Ancestor{{ID: 1, Name: "Public root"}, {ID: 2, Name: "Private parent"}, {ID: 3, Name: "Private child"}}
	filtered, truncated := filterAncestors(ancestors, map[int64]bool{1: true, 2: false, 3: false})
	if !truncated || len(filtered) != 1 || filtered[0].ID != 1 {
		t.Fatalf("unexpected filtered ancestors: %#v, truncated=%v", filtered, truncated)
	}
	all, truncated := filterAncestors(ancestors, map[int64]bool{1: true, 2: true, 3: true})
	if truncated || len(all) != 3 {
		t.Fatalf("fully readable hierarchy changed: %#v, truncated=%v", all, truncated)
	}
}

func TestReadableParentUsesNull(t *testing.T) {
	readableID := int64(10)
	unreadableID := int64(20)
	readable := map[int64]bool{readableID: true, unreadableID: false}
	if got := readableParent(&readableID, readable); got == nil || *got != readableID {
		t.Fatalf("readable parent was removed: %v", got)
	}
	if got := readableParent(&unreadableID, readable); got != nil {
		t.Fatalf("unreadable parent leaked: %v", *got)
	}
	if got := readableParent(nil, readable); got != nil {
		t.Fatalf("root parent changed: %v", *got)
	}
}
