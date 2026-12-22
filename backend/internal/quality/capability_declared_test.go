package quality

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// A module that asks for a capability its manifest does not name is refused it
// at run time, in every workspace, and a check of what the caller may see then
// answers for nobody. No unit test notices: they hand the service a registry
// that belongs to no plugin.
func TestEveryCapabilityAModuleAsksForIsInItsManifest(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	platform := filepath.Join("..", "platform")
	names := capabilityNames(t, filepath.Join(platform, "plugincaps"))
	refs := capabilityRefs(t, filepath.Join(platform, "pluginkit", "resolve.go"), names)
	refs["AuthorizationFromRegistry"] = refs["AuthorizationCapability"]
	if refs["AuthorizationCapability"] == "" || len(refs) < 30 {
		t.Fatalf("read only %d capability references", len(refs))
	}
	for _, m := range pluginkit.All() {
		declared := slices.Concat(m.Requires, m.Uses, m.Provides)
		root := filepath.Join("..", "modules", m.ID)
		if m.ID == "coderevision" {
			root = filepath.Join(platform, m.ID)
		}
		asked := map[string]string{}
		eachGoFile(t, root, func(path string, file *ast.File) {
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch pkg.Name {
				case "pluginkit":
					if name := refs[sel.Sel.Name]; name != "" {
						asked[name] = path
					}
				case "plugincaps":
					if name := names[sel.Sel.Name]; name != "" {
						asked[name] = path
					}
				}
				return true
			})
		})
		for name, path := range asked {
			if !slices.Contains(declared, pluginkit.Capability(name)) {
				t.Errorf("%s asks for %s (%s) but its manifest does not list it in Requires, Uses or Provides", m.ID, name, path)
			}
		}
	}
}

// capabilityNames reads the Cap constants: their Go name to their value.
func capabilityNames(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	eachGoFile(t, dir, func(_ string, file *ast.File) {
		for _, decl := range file.Decls {
			group, ok := decl.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range value.Names {
					if !strings.HasPrefix(name.Name, "Cap") || i >= len(value.Values) {
						continue
					}
					if lit, ok := value.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						out[name.Name], _ = strconv.Unquote(lit.Value)
					}
				}
			}
		}
	})
	return out
}

// capabilityRefs reads the typed references: XCapability to the value of the
// constant it wraps.
func capabilityRefs(t *testing.T, path string, names map[string]string) map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || len(spec.Values) != 1 {
			return true
		}
		call, ok := spec.Values[0].(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		if sel, ok := call.Args[0].(*ast.SelectorExpr); ok && names[sel.Sel.Name] != "" {
			out[spec.Names[0].Name] = names[sel.Sel.Name]
		}
		return true
	})
	return out
}

func eachGoFile(t *testing.T, root string, visit func(path string, file *ast.File)) {
	t.Helper()
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		visit(path, file)
		return nil
	})
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
}
