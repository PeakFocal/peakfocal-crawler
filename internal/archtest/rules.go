// SPDX-License-Identifier: Apache-2.0

package archtest

import (
	"fmt"
	"path"
	"strings"
)

// Module is the module path of this repository.
const Module = "github.com/PeakFocal/peakfocal-crawler"

// SPDXHeader is the first line every Go source file must carry.
const SPDXHeader = "// SPDX-License-Identifier: Apache-2.0"

// File describes one Go source file for the rule checks.
type File struct {
	// Dir is the slash-separated directory relative to the module root;
	// "." is the root.
	Dir string
	// Name is the base file name.
	Name string
	// FirstLine is the first line of the file.
	FirstLine string
	// Imports are the import paths.
	Imports []string
	// Strings are the non-import string literals (unquoted).
	Strings []string
}

func (f File) isTest() bool { return strings.HasSuffix(f.Name, "_test.go") }

func (f File) String() string { return path.Join(f.Dir, f.Name) }

func under(dir, prefix string) bool {
	return dir == prefix || strings.HasPrefix(dir, prefix+"/")
}

// isInterface reports whether dir holds an interface package.
func isInterface(dir string) bool {
	return dir == "." || under(dir, "cmd/peakfocal") || under(dir, "internal/mcp") || under(dir, "internal/desktop")
}

// interfaceRoot returns the interface package that dir belongs to, or ""
// for the root main package and non-interface directories.
func interfaceRoot(dir string) string {
	for _, r := range []string{"cmd/peakfocal", "internal/mcp", "internal/desktop"} {
		if under(dir, r) {
			return r
		}
	}
	return ""
}

// interfaceAllowed lists the module packages an interface may import.
func interfaceAllowed(rel string) bool {
	switch rel {
	case "internal/service", "internal/brand", "internal/config", "internal/query":
		return true
	}
	return false
}

func isSQLImport(imp string) bool {
	return imp == "database/sql" || strings.HasPrefix(imp, "database/sql/") ||
		strings.HasPrefix(imp, "modernc.org/sqlite") || strings.Contains(imp, "sqlite")
}

// Check returns every rule violation in f.
func Check(f File) []string {
	var out []string
	bad := func(format string, args ...any) {
		out = append(out, f.String()+": "+fmt.Sprintf(format, args...))
	}
	if f.FirstLine != SPDXHeader {
		bad("first line must be %q", SPDXHeader)
	}
	for _, imp := range f.Imports {
		if under(f.Dir, "internal/query") && !f.isTest() && strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") {
			bad("internal/query is a leaf: it imports only the standard library, not %s", imp)
		}
		if strings.HasPrefix(imp, "github.com/wailsapp/") && f.Dir != "." && !under(f.Dir, "internal/desktop") {
			bad("imports Wails (%s); only internal/desktop and the root main package may", imp)
		}
		if isSQLImport(imp) && !under(f.Dir, "internal/store") {
			bad("imports %s; SQL lives in internal/store only", imp)
		}
		if imp != Module && !strings.HasPrefix(imp, Module+"/") {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(imp, Module), "/")
		switch {
		case isInterface(f.Dir):
			// A package may import its own interface's packages (the
			// desktop's brand generator imports internal/desktop).
			own := f.Dir != "." && (under(rel, f.Dir) || under(rel, interfaceRoot(f.Dir)))
			fixture := f.isTest() && (under(rel, "internal/fixturesite") || under(rel, "internal/llm/llmtest"))
			// The CLI starts the MCP server ("peakfocal mcp"), and the
			// desktop main starts the Wails services.
			wiring := (under(f.Dir, "cmd/peakfocal") && under(rel, "internal/mcp")) ||
				(f.Dir == "." && under(rel, "internal/desktop"))
			if !own && !interfaceAllowed(rel) && !fixture && !wiring {
				bad("interface package imports %s; interfaces call internal/service only", rel)
			}
		case under(f.Dir, "internal/service"):
			if isInterface(rel) {
				bad("service layer imports interface package %s", rel)
			}
		case under(f.Dir, "internal/archtest"):
		case under(f.Dir, "internal/query") || under(f.Dir, "internal/brand"):
			bad("leaf package imports %s; it may import only the standard library", rel)
		default:
			if under(rel, "internal/service") || isInterface(rel) {
				bad("core package imports %s; only interfaces may call the service layer", rel)
			}
		}
	}
	if !f.isTest() && !under(f.Dir, "internal/brand") && !under(f.Dir, "internal/archtest") {
		for _, s := range f.Strings {
			s2 := strings.ReplaceAll(strings.ReplaceAll(s, Module, ""), "cmd/peakfocal", "")
			if strings.Contains(strings.ToLower(s2), "peakfocal") {
				bad("string literal %q names the product; use internal/brand", s)
			}
		}
	}
	return out
}
