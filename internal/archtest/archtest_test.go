// SPDX-License-Identifier: Apache-2.0

package archtest

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func loadFile(t *testing.T, root, p string) File {
	t.Helper()
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, p, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", p, err)
	}
	fh, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	first := ""
	if sc.Scan() {
		first = strings.TrimRight(sc.Text(), "\r")
	}
	rel, err := filepath.Rel(root, filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	f := File{Dir: filepath.ToSlash(rel), Name: filepath.Base(p), FirstLine: first}
	importLits := map[*ast.BasicLit]bool{}
	for _, imp := range af.Imports {
		v, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		f.Imports = append(f.Imports, v)
		importLits[imp.Path] = true
	}
	ast.Inspect(af, func(n ast.Node) bool {
		if bl, ok := n.(*ast.BasicLit); ok && bl.Kind == token.STRING && !importLits[bl] {
			if v, err := strconv.Unquote(bl.Value); err == nil {
				f.Strings = append(f.Strings, v)
			}
		}
		return true
	})
	return f
}

// TestRepository walks every Go file in the module and applies Check.
func TestRepository(t *testing.T) {
	root := moduleRoot(t)
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "dist", "bin", ".claude":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		n++
		for _, v := range Check(loadFile(t, root, p)) {
			t.Error(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 5 {
		t.Fatalf("walked only %d Go files; is the module root right?", n)
	}
}

func TestCheckRules(t *testing.T) {
	ok := func(dir, name string, imports ...string) File {
		return File{Dir: dir, Name: name, FirstLine: SPDXHeader, Imports: imports}
	}
	cases := []struct {
		name string
		file File
		want string // substring of the violation; "" means none
	}{
		{"clean core", ok("internal/parse", "parse.go", "golang.org/x/net/html"), ""},
		{"missing header", File{Dir: "internal/parse", Name: "x.go", FirstLine: "package parse"}, "first line"},
		{"wails in desktop", ok("internal/desktop", "app.go", "github.com/wailsapp/wails/v3/pkg/application"), ""},
		{"wails in root main", ok(".", "main.go", "github.com/wailsapp/wails/v3/pkg/application"), ""},
		{"wails in core", ok("internal/render", "r.go", "github.com/wailsapp/wails/v3/pkg/application"), "imports Wails"},
		{"sql in store", ok("internal/store", "s.go", "database/sql", "modernc.org/sqlite"), ""},
		{"sql in crawl", ok("internal/crawl", "c.go", "database/sql"), "SQL lives in internal/store"},
		{"sqlite driver in service", ok("internal/service", "s.go", "modernc.org/sqlite"), "SQL lives in internal/store"},
		{"cli uses service", ok("cmd/peakfocal", "crawl.go", Module+"/internal/service", Module+"/internal/brand"), ""},
		{"cli uses store", ok("cmd/peakfocal", "crawl.go", Module+"/internal/store"), "interfaces call internal/service only"},
		{"mcp uses crawl", ok("internal/mcp", "tools.go", Module+"/internal/crawl"), "interfaces call internal/service only"},
		{"mcp test uses fixture", ok("internal/mcp", "tools_test.go", Module+"/internal/fixturesite"), ""},
		{"mcp code uses fixture", ok("internal/mcp", "tools.go", Module+"/internal/fixturesite"), "interfaces call internal/service only"},
		{"desktop uses query", ok("internal/desktop", "grid.go", Module+"/internal/query"), ""},
		{"cli starts mcp", ok("cmd/peakfocal", "mcp.go", Module+"/internal/mcp"), ""},
		{"root main starts desktop", ok(".", "main.go", Module+"/internal/desktop"), ""},
		{"desktop tool imports desktop", ok("internal/desktop/brandgen", "main.go", Module+"/internal/desktop"), ""},
		{"desktop tool imports store", ok("internal/desktop/brandgen", "main.go", Module+"/internal/store"), "interfaces call internal/service only"},
		{"mcp subpackage imports desktop", ok("internal/mcp/x", "x.go", Module+"/internal/desktop"), "interfaces call internal/service only"},
		{"mcp imports desktop", ok("internal/mcp", "x.go", Module+"/internal/desktop"), "interfaces call internal/service only"},
		{"desktop imports mcp", ok("internal/desktop", "x.go", Module+"/internal/mcp"), "interfaces call internal/service only"},
		{"root main imports store", ok(".", "main.go", Module+"/internal/store"), "interfaces call internal/service only"},
		{"query imports config", ok("internal/query", "q.go", Module+"/internal/config"), "leaf package"},
		{"query imports third party", ok("internal/query", "q.go", "github.com/stretchr/testify/require"), "imports only the standard library"},
		{"query test imports testify", ok("internal/query", "q_test.go", "github.com/stretchr/testify/require"), ""},
		{"brand imports query", ok("internal/brand", "b.go", Module+"/internal/query"), "leaf package"},
		{"core imports service", ok("internal/crawl", "c.go", Module+"/internal/service"), "only interfaces may call"},
		{"core imports mcp", ok("internal/report", "r.go", Module+"/internal/mcp"), "only interfaces may call"},
		{"service imports cli", ok("internal/service", "s.go", Module+"/cmd/peakfocal"), "service layer imports interface"},
		{"service imports store", ok("internal/service", "s.go", Module+"/internal/store"), ""},
		{"product name literal", File{Dir: "internal/crawl", Name: "c.go", FirstLine: SPDXHeader, Strings: []string{"PeakFocal bot"}}, "names the product"},
		{"module path literal", File{Dir: "internal/crawl", Name: "c.go", FirstLine: SPDXHeader, Strings: []string{Module + "/internal/brand.Version"}}, ""},
		{"product name in test", File{Dir: "internal/crawl", Name: "c_test.go", FirstLine: SPDXHeader, Strings: []string{"peakfocal"}}, ""},
		{"product name in brand", File{Dir: "internal/brand", Name: "brand.go", FirstLine: SPDXHeader, Strings: []string{"PeakFocal"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Check(tc.file)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected violations: %v", got)
				}
				return
			}
			found := false
			for _, v := range got {
				if strings.Contains(v, tc.want) {
					found = true
				}
			}
			if !found {
				t.Fatalf("want a violation containing %q, got %v", tc.want, got)
			}
		})
	}
}
