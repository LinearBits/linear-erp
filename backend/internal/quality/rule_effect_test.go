package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
)

// A built-in rule is a promise: change it, and the module behaves differently.
// Rules were offered for years whose answers no module read. So every one of
// them has an end-to-end test that publishes a company's own table under its
// key (flowCompany.put) and looks at what the module does then.
func TestEveryBuiltInRuleIsProvedToChangeWhatTheModuleDoes(t *testing.T) {
	published := keysPublishedInFlowTests(t)
	for _, entry := range catalog.LogicCatalog() {
		if !published[entry.Key] {
			t.Errorf("no end-to-end test in internal/platform/app publishes %s and checks what changes (see flows_prices_integration_test.go)", entry.Key)
		}
	}
}

// keysPublishedInFlowTests are the rule keys that the end-to-end tests pass to
// put, as a literal or as a constant.
func keysPublishedInFlowTests(t *testing.T) map[string]bool {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "platform", "app", "*_integration_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := make([]*ast.File, 0, len(paths))
	shared := map[string]string{}
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		for _, decl := range file.Decls {
			if group, ok := decl.(*ast.GenDecl); ok {
				addTextConstants(shared, group)
			}
		}
	}
	keys := map[string]bool{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			own := map[string]string{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if group, ok := n.(*ast.GenDecl); ok {
					addTextConstants(own, group)
				}
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) < 2 {
					return true
				}
				if method, ok := call.Fun.(*ast.SelectorExpr); !ok || !slices.Contains([]string{"put", "tryPut"}, method.Sel.Name) {
					return true
				}
				switch key := call.Args[0].(type) {
				case *ast.BasicLit:
					keys[unquoted(key)] = true
				case *ast.Ident:
					if text, ok := own[key.Name]; ok {
						keys[text] = true
					} else {
						keys[shared[key.Name]] = true
					}
				}
				return true
			})
		}
	}
	return keys
}

func addTextConstants(into map[string]string, group *ast.GenDecl) {
	if group.Tok != token.CONST {
		return
	}
	for _, spec := range group.Specs {
		value, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, name := range value.Names {
			if i < len(value.Values) {
				if literal, ok := value.Values[i].(*ast.BasicLit); ok {
					into[name.Name] = unquoted(literal)
				}
			}
		}
	}
}

func unquoted(literal *ast.BasicLit) string {
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		return ""
	}
	return text
}
