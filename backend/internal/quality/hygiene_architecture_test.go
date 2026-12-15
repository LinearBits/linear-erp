package quality

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func hasTopLevelStringConcat(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Kind == token.STRING
	case *ast.BinaryExpr:
		return x.Op == token.ADD && (hasTopLevelStringConcat(x.X) || hasTopLevelStringConcat(x.Y))
	case *ast.ParenExpr:
		return hasTopLevelStringConcat(x.X)
	}
	return false
}

func scanERPExtraHygieneSource(fset *token.FileSet, rel string, f *ast.File) []string {
	var findings []string

	// 1. Repository packages must never import net/http.
	if strings.Contains(rel, "/repository") {
		for _, imp := range f.Imports {
			if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == "net/http" {
				pos := fset.Position(imp.Pos())
				findings = append(findings, fmt.Sprintf("%s:%d [repo_no_net_http] repository package must not import net/http", rel, pos.Line))
			}
		}
	}

	// 2. HTTP JSON response helpers live solely in internal/platform/http/handlers_respond.go.
	if rel != "internal/platform/http/handlers_respond.go" && !strings.HasPrefix(rel, "internal/testutil/") {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
				continue
			}
			switch strings.ToLower(fn.Name.Name) {
			case "writejson", "respondjson", "responderror":
				firstType := types.ExprString(fn.Type.Params.List[0].Type)
				if strings.Contains(firstType, "ResponseWriter") {
					pos := fset.Position(fn.Pos())
					findings = append(findings, fmt.Sprintf("%s:%d [duplicate_http_json_helper] %s defines duplicate HTTP JSON helper", rel, pos.Line, fn.Name.Name))
				}
			}
		}
	}

	// 3. No quadratic string += on variables declared outside an enclosing loop.
	var loopStarts []token.Pos
	var walkLoops func(ast.Node)
	walkLoops = func(node ast.Node) {
		ast.Inspect(node, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			switch s := n.(type) {
			case *ast.ForStmt:
				if s.Body != nil {
					loopStarts = append(loopStarts, s.Pos())
					walkLoops(s.Body)
					loopStarts = loopStarts[:len(loopStarts)-1]
				}
				return false
			case *ast.RangeStmt:
				if s.Body != nil {
					loopStarts = append(loopStarts, s.Pos())
					walkLoops(s.Body)
					loopStarts = loopStarts[:len(loopStarts)-1]
				}
				return false
			case *ast.AssignStmt:
				if len(loopStarts) > 0 && s.Tok == token.ADD_ASSIGN && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
					id, ok := s.Lhs[0].(*ast.Ident)
					if ok && id.Obj != nil && id.Obj.Pos() < loopStarts[len(loopStarts)-1] && hasTopLevelStringConcat(s.Rhs[0]) {
						pos := fset.Position(s.Pos())
						findings = append(findings, fmt.Sprintf("%s:%d [string_concat_in_loop] %s += ... accumulates string in loop", rel, pos.Line, id.Name))
					}
				}
			}
			return true
		})
	}
	walkLoops(f)

	return findings
}

func TestHygiene_ExtraBackendInvariants(t *testing.T) {
	root := erpArchBackendRoot(t)
	fset := token.NewFileSet()
	var findings []string

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "bin" || name == ".git" || name == "dbgen" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/quality/") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		findings = append(findings, scanERPExtraHygieneSource(fset, rel, f)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk backend sources: %v", err)
	}
	if len(findings) > 0 {
		t.Fatalf("runtime hygiene violations:\n%s", strings.Join(findings, "\n"))
	}
}

func TestHygieneExtraGateRejectsEachViolation(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		src  string
		want string
	}{
		{
			name: "repo_no_net_http",
			rel:  "internal/modules/sample/repository/repo.go",
			src:  `package repository; import "net/http"; var _ = http.MethodGet`,
			want: "repo_no_net_http",
		},
		{
			name: "duplicate_http_json_helper",
			rel:  "internal/modules/sample/handler/h.go",
			src:  `package handler; import "net/http"; func writeJSON(w http.ResponseWriter, v any) {}`,
			want: "duplicate_http_json_helper",
		},
		{
			name: "string_concat_in_loop",
			rel:  "internal/modules/sample/service/s.go",
			src: `package service
func build(items []string) string {
	out := ""
	for _, it := range items {
		out += "," + it
	}
	return out
}`,
			want: "string_concat_in_loop",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, tc.rel, tc.src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got := strings.Join(scanERPExtraHygieneSource(fset, tc.rel, f), "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
