// SPDX-License-Identifier: Apache-2.0

// Package archtest holds the import guard: tests that walk the repository
// and fail when a dependency rule from CLAUDE.md or ADR 0008 is broken.
//
//   - Only internal/desktop and the root main package import Wails.
//   - Only internal/store imports database/sql or an SQLite driver.
//   - Interface packages (cmd/peakfocal, internal/mcp, internal/desktop and
//     the root main package) import only internal/service and the leaf
//     packages internal/brand, internal/config and internal/query.
//   - Core packages never import the service layer or an interface.
//   - Every Go file starts with the SPDX licence header.
//   - The product name appears in string literals only in internal/brand.
package archtest
