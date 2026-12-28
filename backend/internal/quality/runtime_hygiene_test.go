package quality

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const maxERPProductionGoFileLines = 600

type erpHygieneViolation struct {
	rule string
	file string
	line int
	msg  string
}

func (v erpHygieneViolation) String() string {
	return fmt.Sprintf("[%s] %s:%d %s", v.rule, v.file, v.line, v.msg)
}

func scanERPProductionGoFile(fset *token.FileSet, relSlash string, raw []byte) ([]erpHygieneViolation, error) {
	src := string(raw)
	if strings.Contains(src, "Code generated") && strings.Contains(src, "DO NOT EDIT") {
		return nil, nil
	}
	var out []erpHygieneViolation
	lineCount := strings.Count(src, "\n") + 1
	if lineCount >= maxERPProductionGoFileLines {
		out = append(out, erpHygieneViolation{
			rule: "max_file_lines",
			file: relSlash,
			line: lineCount,
			msg:  fmt.Sprintf("file has %d lines (limit <%d); split into cohesive same-package files", lineCount, maxERPProductionGoFileLines),
		})
	}

	file, err := parser.ParseFile(fset, relSlash, raw, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	for _, imp := range file.Imports {
		if p, unquoteErr := strconv.Unquote(imp.Path.Value); unquoteErr == nil && p == "golang.org/x/sync/errgroup" {
			out = append(out, erpHygieneViolation{
				rule: "raw_errgroup",
				file: relSlash,
				line: fset.Position(imp.Pos()).Line,
				msg:  "use shared/safe.NewErrGroup instead of raw golang.org/x/sync/errgroup",
			})
		}
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		fnName := fn.Name.Name
		rowsNextVars := map[string]int{}
		rowsErrVars := map[string]bool{}

		var walk func(n ast.Node, loopDepth int)
		walk = func(n ast.Node, loopDepth int) {
			if n == nil {
				return
			}
			switch node := n.(type) {
			case *ast.ForStmt:
				walk(node.Init, loopDepth)
				walk(node.Cond, loopDepth)
				walk(node.Post, loopDepth)
				walk(node.Body, loopDepth+1)
				return
			case *ast.RangeStmt:
				walk(node.X, loopDepth)
				walk(node.Body, loopDepth+1)
				return
			case *ast.FuncLit:
				walk(node.Body, 0)
				return
			case *ast.DeferStmt:
				if loopDepth > 0 {
					pos := fset.Position(node.Pos())
					out = append(out, erpHygieneViolation{
						rule: "defer_in_loop",
						file: relSlash,
						line: pos.Line,
						msg:  fnName + ": defer inside loop leaks resources until function exit",
					})
				}
			case *ast.GoStmt:
				if !erpGoStmtHasRecovery(node) {
					pos := fset.Position(node.Pos())
					out = append(out, erpHygieneViolation{
						rule: "unrecovered_goroutine",
						file: relSlash,
						line: pos.Line,
						msg:  fnName + ": bare goroutine without panic recovery (use safe.Go / safe.GoWG / safe.GoFunc)",
					})
				}
			case *ast.CallExpr:
				pos := fset.Position(node.Pos())
				checkERPCallExpr(relSlash, fnName, pos.Line, loopDepth, node, rowsNextVars, rowsErrVars, &out)
			case *ast.CompositeLit:
				if sel, ok := node.Type.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "http" && sel.Sel.Name == "Client" {
						if !erpCompositeHasField(node, "Timeout") {
							pos := fset.Position(node.Pos())
							out = append(out, erpHygieneViolation{
								rule: "http_client_no_timeout",
								file: relSlash,
								line: pos.Line,
								msg:  fnName + ": http.Client literal must set an explicit Timeout",
							})
						}
					}
				}
			}
			ast.Inspect(n, func(child ast.Node) bool {
				if child == n || child == nil {
					return true
				}
				walk(child, loopDepth)
				return false
			})
		}
		walk(fn.Body, 0)

		for v, ln := range rowsNextVars {
			if !rowsErrVars[v] {
				out = append(out, erpHygieneViolation{
					rule: "rows_err_unchecked",
					file: relSlash,
					line: ln,
					msg:  fmt.Sprintf("%s: %s.Next() loop without %s.Err() check", fnName, v, v),
				})
			}
		}
	}

	return out, nil
}

func erpGoStmtHasRecovery(stmt *ast.GoStmt) bool {
	found := false
	ast.Inspect(stmt.Call, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := c.Fun.(type) {
		case *ast.Ident:
			lower := strings.ToLower(fun.Name)
			if fun.Name == "recover" || strings.Contains(lower, "recover") {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if strings.Contains(strings.ToLower(fun.Sel.Name), "recover") {
				found = true
				return false
			}
		}
		return true
	})
	if found {
		return true
	}
	if id, ok := stmt.Call.Fun.(*ast.Ident); ok {
		lower := strings.ToLower(id.Name)
		if strings.Contains(lower, "supervise") || strings.Contains(lower, "safe") {
			return true
		}
	}
	return false
}

func erpCompositeHasField(lit *ast.CompositeLit, field string) bool {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == field {
				return true
			}
		}
	}
	return false
}

func checkERPCallExpr(
	relSlash, fnName string,
	line, loopDepth int,
	call *ast.CallExpr,
	rowsNextVars map[string]int,
	rowsErrVars map[string]bool,
	out *[]erpHygieneViolation,
) {
	if erpCallLeaksInternalError(call) {
		*out = append(*out, erpHygieneViolation{
			rule: "http_500_error_leak",
			file: relSlash,
			line: line,
			msg:  fnName + ": HTTP 500 response must not serialize raw err.Error() to clients",
		})
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	selName := sel.Sel.Name

	if innerSel, ok := sel.X.(*ast.SelectorExpr); ok {
		if id, ok := innerSel.X.(*ast.Ident); ok && id.Name == "http" && innerSel.Sel.Name == "DefaultClient" {
			*out = append(*out, erpHygieneViolation{
				rule: "http_default_client",
				file: relSlash,
				line: line,
				msg:  fmt.Sprintf("%s: http.DefaultClient.%s has no timeout", fnName, selName),
			})
		}
	}

	pkgIdent, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return
	}
	pkg := pkgIdent.Name

	switch {
	case pkg == "http" && selName == "Error":
		*out = append(*out, erpHygieneViolation{
			rule: "raw_http_error",
			file: relSlash,
			line: line,
			msg:  fnName + ": raw http.Error bypasses RFC 7807 Problem JSON; use platformhttp.RespondError or shared/httputil",
		})
	case pkg == "http" && (selName == "Get" || selName == "Post" || selName == "PostForm" || selName == "Head"):
		*out = append(*out, erpHygieneViolation{
			rule: "http_default_client",
			file: relSlash,
			line: line,
			msg:  fmt.Sprintf("%s: http.%s uses http.DefaultClient with no timeout", fnName, selName),
		})
	case pkg == "time" && selName == "After" && loopDepth > 0:
		*out = append(*out, erpHygieneViolation{
			rule: "time_after_in_loop",
			file: relSlash,
			line: line,
			msg:  fnName + ": time.After inside loop leaks timers; use safe.SleepContext or time.NewTimer",
		})
	case pkg == "time" && selName == "Sleep":
		*out = append(*out, erpHygieneViolation{
			rule: "blocking_time_sleep",
			file: relSlash,
			line: line,
			msg:  fnName + ": blocking time.Sleep ignores context cancellation; use safe.SleepContext",
		})
	case pkg == "io" && selName == "Copy" && len(call.Args) == 2:
		if dst, ok := call.Args[0].(*ast.SelectorExpr); ok && dst.Sel.Name == "Discard" {
			limited := false
			if c2, ok := call.Args[1].(*ast.CallExpr); ok {
				if s2, ok := c2.Fun.(*ast.SelectorExpr); ok && s2.Sel.Name == "LimitReader" {
					limited = true
				}
			}
			if !limited {
				*out = append(*out, erpHygieneViolation{
					rule: "unbounded_discard_copy",
					file: relSlash,
					line: line,
					msg:  fnName + ": unbounded io.Copy(io.Discard, ...); use io.LimitReader or safe.DrainAndClose",
				})
			}
		}
	}

	if selName == "Next" && strings.Contains(strings.ToLower(pkg), "row") {
		rowsNextVars[pkg] = line
	}
	if selName == "Err" && strings.Contains(strings.ToLower(pkg), "row") {
		rowsErrVars[pkg] = true
	}
}

func erpCallLeaksInternalError(call *ast.CallExpr) bool {
	has500 := false
	hasErrString := false
	for _, arg := range call.Args {
		if sel, ok := arg.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "http" && sel.Sel.Name == "StatusInternalServerError" {
				has500 = true
			}
		}
		ast.Inspect(arg, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) != 0 {
				return true
			}
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Error" {
				hasErrString = true
				return false
			}
			return true
		})
	}
	return has500 && hasErrString
}

func TestRuntimeHygieneInvariants(t *testing.T) {
	backendRoot := erpBackendRoot(t)
	fset := token.NewFileSet()
	var violations []erpHygieneViolation

	for _, sub := range []string{"internal", "erp", "cmd"} {
		root := filepath.Join(backendRoot, sub)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				switch d.Name() {
				case "vendor", "node_modules", "testdata", "testutil", "_template", ".git":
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
			relSlash := "erp/" + sub + "/" + filepath.ToSlash(rel)
			if strings.Contains(relSlash, "/db/sqlc/") ||
				strings.HasSuffix(relSlash, "_generated.go") ||
				strings.HasSuffix(relSlash, ".sql.go") ||
				strings.HasSuffix(relSlash, ".pb.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fileViolations, err := scanERPProductionGoFile(fset, relSlash, raw)
			if err != nil {
				return fmt.Errorf("parse %s: %w", relSlash, err)
			}
			violations = append(violations, fileViolations...)
			return nil
		})
		if err != nil {
			t.Fatalf("walk erp/%s: %v", sub, err)
		}
	}

	sort.Slice(violations, func(i, j int) bool {
		return violations[i].String() < violations[j].String()
	})
	if len(violations) > 0 {
		lines := make([]string, len(violations))
		for i, v := range violations {
			lines[i] = "  " + v.String()
		}
		t.Fatalf("ERP runtime hygiene violations (%d):\n%s", len(violations), strings.Join(lines, "\n"))
	}
}

func TestRuntimeHygieneGateRejectsEachViolation(t *testing.T) {
	cases := []struct {
		name     string
		wantRule string
		src      string
	}{
		{
			name:     "http default client",
			wantRule: "http_default_client",
			src:      `package p; import "net/http"; func f() { _, _ = http.Get("https://example.com") }`,
		},
		{
			name:     "http client without timeout",
			wantRule: "http_client_no_timeout",
			src:      `package p; import "net/http"; func f() { _ = &http.Client{} }`,
		},
		{
			name:     "time.After in loop",
			wantRule: "time_after_in_loop",
			src:      `package p; import "time"; func f() { for { <-time.After(time.Second) } }`,
		},
		{
			name:     "blocking time.Sleep",
			wantRule: "blocking_time_sleep",
			src:      `package p; import "time"; func f() { time.Sleep(time.Second) }`,
		},
		{
			name:     "defer in loop",
			wantRule: "defer_in_loop",
			src:      `package p; func f(xs []func()) { for _, x := range xs { defer x() } }`,
		},
		{
			name:     "unbounded io.Copy to Discard",
			wantRule: "unbounded_discard_copy",
			src:      `package p; import "io"; func f(r io.Reader) { _, _ = io.Copy(io.Discard, r) }`,
		},
		{
			name:     "rows.Next without rows.Err",
			wantRule: "rows_err_unchecked",
			src:      `package p; type R interface{ Next() bool }; func f(rows R) { for rows.Next() {} }`,
		},
		{
			name:     "http 500 leaking raw err.Error",
			wantRule: "http_500_error_leak",
			src:      `package p; import "net/http"; func writeErr(http.ResponseWriter, int, string) {}; func f(w http.ResponseWriter, err error) { writeErr(w, http.StatusInternalServerError, err.Error()) }`,
		},
		{
			name:     "unrecovered goroutine",
			wantRule: "unrecovered_goroutine",
			src:      `package p; func work() {}; func f() { go work() }`,
		},
		{
			name:     "raw errgroup import",
			wantRule: "raw_errgroup",
			src:      `package p; import "golang.org/x/sync/errgroup"; var _ errgroup.Group`,
		},
		{
			name:     "raw http.Error call",
			wantRule: "raw_http_error",
			src:      `package p; import "net/http"; func f(w http.ResponseWriter) { http.Error(w, "bad", http.StatusBadRequest) }`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			got, err := scanERPProductionGoFile(fset, "erp/internal/sample/sample.go", []byte(tc.src))
			if err != nil {
				t.Fatalf("parse snippet: %v", err)
			}
			for _, v := range got {
				if v.rule == tc.wantRule {
					return
				}
			}
			t.Fatalf("expected rule %q to trigger, got %v", tc.wantRule, got)
		})
	}
}
