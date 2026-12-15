package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// Capabilities are resolved per call, with the caller's context, so the
// enablement gate sees the tenant of every call and the requires gate sees
// the resolving plugin. A resolve with a context that carries no request
// (context.Background, context.TODO or a logging root context) is the shape of
// construction-time resolution: it would bind one provider for the life of
// the process and skip the per-tenant gate. No production code may do it.
func TestCapabilitiesAreResolvedWithTheCallersContext(t *testing.T) {
	roots := []string{"..", filepath.Join("..", "..", "cmd")}
	fset := token.NewFileSet()
	var violations []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name := d.Name(); name == "testdata" || name == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 || !isResolveCall(call.Fun) {
					return true
				}
				if detachedContext(call.Args[0]) {
					violations = append(violations, fset.Position(call.Pos()).String())
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	for _, v := range violations {
		t.Errorf("%s resolves a capability without the caller's context", v)
	}
}

// isResolveCall reports whether fun names pluginkit.Resolve,
// pluginkit.ResolveCapability or a Port's Resolve method.
func isResolveCall(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.IndexExpr:
		return isResolveCall(f.X)
	case *ast.IndexListExpr:
		return isResolveCall(f.X)
	case *ast.SelectorExpr:
		return f.Sel.Name == "Resolve" || f.Sel.Name == "ResolveCapability"
	case *ast.Ident:
		return f.Name == "Resolve" || f.Name == "ResolveCapability"
	}
	return false
}

// detachedContext reports whether expr is context.Background(),
// context.TODO() or logging.RootContext(...).
func detachedContext(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	switch {
	case pkg.Name == "context" && (sel.Sel.Name == "Background" || sel.Sel.Name == "TODO"):
		return true
	case pkg.Name == "logging" && sel.Sel.Name == "RootContext":
		return true
	}
	return false
}
