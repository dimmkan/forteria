package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "forteria worker is reserved for a later stage")
	os.Exit(2)
}
