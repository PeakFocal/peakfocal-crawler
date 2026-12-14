// SPDX-License-Identifier: Apache-2.0

// Command brandgen writes the front end's brand module (see
// desktop.BrandTS) and its licence module (desktop.LicenceTS, the text of
// the repository's LICENSE for the about box). Run it with go generate
// ./internal/desktop.
package main

import (
	"fmt"
	"os"

	"github.com/PeakFocal/peakfocal-crawler/internal/desktop"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: brandgen <brand.ts> <LICENSE> <licence.ts>")
	}
	if err := os.WriteFile(args[0], []byte(desktop.BrandTS()), 0o644); err != nil { //nolint:gosec // a source file in the repository, world-readable like the others
		return err
	}
	text, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	return os.WriteFile(args[2], []byte(desktop.LicenceTS(string(text))), 0o644) //nolint:gosec // as above
}
