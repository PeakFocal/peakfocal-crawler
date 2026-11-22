// SPDX-License-Identifier: Apache-2.0

// Command brandgen writes the front end's brand module (see
// desktop.BrandTS). Run it with go generate ./internal/desktop.
package main

import (
	"fmt"
	"os"

	"github.com/cnu/sitewise/internal/desktop"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: brandgen <output.ts>")
		os.Exit(2)
	}
	if err := os.WriteFile(os.Args[1], []byte(desktop.BrandTS()), 0o644); err != nil { //nolint:gosec // a source file in the repository, world-readable like the others
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
