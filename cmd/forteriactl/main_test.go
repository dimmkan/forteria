package main

import (
	"strings"
	"testing"
)

func TestReadPassword(t *testing.T) {
	for _, input := range []string{"correct-horse", "correct-horse\n", "correct-horse\r\n"} {
		password, err := readPassword(strings.NewReader(input))
		if err != nil || password != "correct-horse" {
			t.Fatalf("readPassword(%q) = %q, %v", input, password, err)
		}
	}
	for _, input := range []string{"two\nlines\n", "embedded\rreturn", strings.Repeat("x", 130)} {
		if _, err := readPassword(strings.NewReader(input)); err == nil {
			t.Fatalf("invalid password input %q accepted", input)
		}
	}
}
