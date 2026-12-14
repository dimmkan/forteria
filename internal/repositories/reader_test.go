package repositories

import "testing"

func TestTreeEntriesPath(t *testing.T) {
	tests := []struct {
		name     string
		treePath string
		want     string
	}{
		{name: "omitted or empty root", treePath: "", want: "."},
		{name: "nested", treePath: "docs/nested", want: "docs/nested"},
		{name: "encoded characters decoded by HTTP", treePath: "docs/space directory", want: "docs/space directory"},
		{name: "unicode", treePath: "docs/пример", want: "docs/пример"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := treeEntriesPath(test.treePath); got != test.want {
				t.Fatalf("treeEntriesPath(%q) = %q, want %q", test.treePath, got, test.want)
			}
		})
	}
}
