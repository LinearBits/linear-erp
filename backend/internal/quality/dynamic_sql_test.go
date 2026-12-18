package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var dynamicSQLFmtPattern = regexp.MustCompile(`(?i)\b(SELECT|INSERT\s+INTO|UPDATE|DELETE\s+FROM)\b`)

// maxDynamicSQLSites freezes the existing fmt.Sprintf SQL construction count
// under internal/adapters/repository/postgres so new dynamic queries must use
// github.com/LinearBits/linear-bits/shared/pgkit (Ident / SafeFragment).
// Lower this number as sites migrate; never raise it.
const maxDynamicSQLSites = 15

func TestDynamicSQL_ShrinkOnlyRatchet(t *testing.T) {
	root := filepath.Join("..", "..", "internal", "adapters", "repository", "postgres")
	fset := token.NewFileSet()
	var hits []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Sprintf" {
				return true
			}
			pkgIdent, ok := sel.X.(*ast.Ident)
			if !ok || pkgIdent.Name != "fmt" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if dynamicSQLFmtPattern.MatchString(lit.Value) {
				pos := fset.Position(call.Pos())
				rel, _ := filepath.Rel(root, path)
				hits = append(hits, filepath.ToSlash(rel)+":"+strings.TrimSpace(pos.String()[strings.LastIndex(pos.String(), ":")+1:]))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk postgres repos: %v", err)
	}
	sort.Strings(hits)
	if len(hits) > maxDynamicSQLSites {
		t.Fatalf("dynamic fmt.Sprintf SQL count %d > ratchet %d (use shared/pgkit SafeFragment/Ident):\n%s",
			len(hits), maxDynamicSQLSites, strings.Join(hits, "\n"))
	}
	if len(hits) < maxDynamicSQLSites {
		t.Logf("dynamic fmt.Sprintf SQL count improved (%d < %d) — lower maxDynamicSQLSites in dynamic_sql_test.go", len(hits), maxDynamicSQLSites)
	}
}
