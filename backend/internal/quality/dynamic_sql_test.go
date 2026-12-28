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
	"strconv"
	"strings"
	"testing"
)

var dynamicSQLFmtPattern = regexp.MustCompile(`(?is)\b(SELECT\s+(?:.*\bFROM\b|EXISTS\s*\(|COALESCE\()|INSERT\s+INTO|UPDATE\s+\S+\s+SET|DELETE\s+FROM)\b`)

// maxDynamicSQLSites freezes the existing fmt.Sprintf SQL construction count
// across internal/ and erp/ so new dynamic queries must use
// github.com/LinearBits/linear-bits/shared/pgkit (Ident / QualifiedIdent / FormatSQL).
// Lower this number as sites migrate; never raise it.
const maxDynamicSQLSites = 0

func TestDynamicSQL_ShrinkOnlyRatchet(t *testing.T) {
	backendRoot := erpBackendRoot(t)
	fset := token.NewFileSet()
	var hits []string

	for _, sub := range []string{"internal", "erp"} {
		root := filepath.Join(backendRoot, sub)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				switch d.Name() {
				case "vendor", "node_modules", "testdata", "testutil", "_template", "sqlc", ".git":
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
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
					rel, _ := filepath.Rel(backendRoot, path)
					hits = append(hits, filepath.ToSlash(rel)+":"+strconv.Itoa(pos.Line))
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", sub, err)
		}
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

func TestDynamicSQL_Pattern(t *testing.T) {
	mustMatch := []string{
		"SELECT row_to_json(t) FROM %s t",
		"SELECT\n  id\nFROM %s WHERE id = $1",
		"SELECT EXISTS (SELECT 1 FROM %s)",
		"SELECT COALESCE(SUM(%s), 0) FROM %s %s",
		"INSERT INTO %s (%s) VALUES (%s)",
		"UPDATE %s SET status = $1 WHERE id = $2",
		"DELETE FROM %s WHERE %s",
	}
	for _, s := range mustMatch {
		if !dynamicSQLFmtPattern.MatchString(s) {
			t.Errorf("expected pattern to match SQL literal %q", s)
		}
	}
	mustNotMatch := []string{
		"a default platform template for logic key %q already exists; update it instead",
		"decision table reference %q is an internal engine ref; select a stored decision table",
		"There are %d with this %s, so it is not clear which one to update.",
	}
	for _, s := range mustNotMatch {
		if dynamicSQLFmtPattern.MatchString(s) {
			t.Errorf("expected pattern NOT to match prose %q", s)
		}
	}
}
