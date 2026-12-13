package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "forteriactl is reserved for a later stage; no administrator has been provisioned")
	os.Exit(2)
}
