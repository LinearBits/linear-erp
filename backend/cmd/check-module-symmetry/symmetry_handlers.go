package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
)

func extractHandlerFuncs(src string) []string {
	re := regexp.MustCompile(`func \(h \*Routes\) (handle[A-Za-z0-9]+)\(`)
	matches := re.FindAllStringSubmatch(src, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, m[1])
	}
	return names
}

// handleJSONAuthRE matches HandleJSON / HandleJSONNoBody options that both set a
// non-empty Resource and pass Auth — HandleJSON calls CheckPermission when Resource != "".
var handleJSONAuthRE = regexp.MustCompile(`HandleJSON(?:NoBody)?\s*\(\s*[A-Za-z0-9_.]*HandleJSONOptions\s*\{[^}]*Resource:\s*"[^"]+"[^}]*Auth\s*:`)

// handlerEnforcesAuth reports whether a handler body performs RBAC either via an
// explicit CheckPermission call or via platformhttp.HandleJSON(NoBody) with Resource+Auth.
func handlerEnforcesAuth(body string) bool {
	f, err := parser.ParseFile(token.NewFileSet(), "handler.go", "package main\nfunc check() "+body, 0)
	checksPermission := false
	if err == nil {
		ast.Inspect(f, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			case *ast.Ident:
				name = fn.Name
			}
			switch name {
			case "CheckPermission", "CheckPermissionWithLimits", "CheckEntityPermission":
				checksPermission = true
			}
			return true
		})
	}
	if checksPermission {
		return true
	}
	// Options fields may appear in any order; accept Resource…Auth or Auth…Resource.
	if handleJSONAuthRE.MatchString(body) {
		return true
	}
	alt := regexp.MustCompile(`HandleJSON(?:NoBody)?\s*\(\s*[A-Za-z0-9_.]*HandleJSONOptions\s*\{[^}]*Auth\s*:[^}]*Resource:\s*"[^"]+"`)
	return alt.MatchString(body)
}

func extractFuncBody(src, funcName string) string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "routes.go", src, 0)
	if err != nil {
		return ""
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Name.Name != funcName {
			continue
		}
		start := fset.Position(fn.Body.Pos()).Offset
		end := fset.Position(fn.Body.End()).Offset
		if start >= 0 && end <= len(src) {
			return src[start:end]
		}
	}
	return ""
}
