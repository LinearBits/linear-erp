package crud

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

const internalImportPrefix = "github.com/LinearBits/linear-erp/internal/"

type entityRegistration struct {
	entity string
	module string
	source string
	kind   string
}

const (
	registrationKindRuntime  = "runtime"
	registrationKindManifest = "manifest"
)

type pendingStringConst struct {
	name    string
	expr    ast.Expr
	imports map[string]string
}

type stringConstResolver struct {
	internalRoot string
	cache        map[string]map[string]string
}

// Ensures no two modules expose the same entity name through either direct CRUD
// registration, entityplugin PluginSpec ownership, or manual plugin-manifest
// entity declarations. Cross-module collisions are risky because the process-
// wide CRUD registry and plugin host both normalize entity keys and then keep a
// single owner.
func TestDefaultRegistryNoDuplicateEntityNames(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	internalRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	modulesRoot := filepath.Join(internalRoot, "modules")
	resolver := &stringConstResolver{
		internalRoot: internalRoot,
		cache:        map[string]map[string]string{},
	}

	registrations, err := collectEntityRegistrations(modulesRoot, resolver)
	if err != nil {
		t.Fatalf("collect entity registrations: %v", err)
	}

	owners := map[string]map[string][]string{}
	for _, reg := range registrations {
		if reg.entity == "" || reg.module == "" {
			continue
		}
		key := normalizeEntityKey(reg.entity)
		if owners[key] == nil {
			owners[key] = map[string][]string{}
		}
		owners[key][reg.module] = appendUniqueString(owners[key][reg.module], reg.source)
	}

	var dupes []string
	for entity, byModule := range owners {
		if len(byModule) < 2 {
			continue
		}
		modules := sortedKeys(byModule)
		parts := make([]string, 0, len(modules))
		for _, module := range modules {
			paths := append([]string(nil), byModule[module]...)
			sort.Strings(paths)
			parts = append(parts, fmt.Sprintf("%s: %s", module, strings.Join(paths, ", ")))
		}
		dupes = append(dupes, fmt.Sprintf("%s -> %s", entity, strings.Join(parts, "; ")))
	}

	sort.Strings(dupes)
	if len(dupes) > 0 {
		t.Fatalf("duplicate CRUD registry entity names across modules:\n%s", strings.Join(dupes, "\n"))
	}
}

// Ensures every runtime CRUD registration is also declared in the owning
// module's plugin manifest after canonical alias resolution. A runtime-only
// registration is high risk because entityregistry/entitypolicy/support wiring
// is manifest-driven, so generic CRUD routes can become unreachable or lose
// policy enforcement even though a service was registered.
func TestRuntimeCRUDEntitiesDeclaredInModuleManifest(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	internalRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	modulesRoot := filepath.Join(internalRoot, "modules")
	resolver := &stringConstResolver{
		internalRoot: internalRoot,
		cache:        map[string]map[string]string{},
	}

	registrations, err := collectEntityRegistrations(modulesRoot, resolver)
	if err != nil {
		t.Fatalf("collect entity registrations: %v", err)
	}

	manifestKeysByModule := map[string]map[string]struct{}{}
	for _, reg := range registrations {
		if reg.kind != registrationKindManifest || reg.entity == "" || reg.module == "" {
			continue
		}
		key := normalizeEntityKey(reg.entity)
		if manifestKeysByModule[reg.module] == nil {
			manifestKeysByModule[reg.module] = map[string]struct{}{}
		}
		manifestKeysByModule[reg.module][key] = struct{}{}
	}

	var missing []string
	for _, reg := range registrations {
		if reg.kind != registrationKindRuntime || reg.entity == "" || reg.module == "" {
			continue
		}
		key := normalizeEntityKey(reg.entity)
		if _, ok := manifestKeysByModule[reg.module][key]; ok {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s:%s -> %s", reg.module, reg.entity, reg.source))
	}

	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("runtime CRUD entities missing same-module manifest declarations:\n%s", strings.Join(missing, "\n"))
	}
}

func collectEntityRegistrations(modulesRoot string, resolver *stringConstResolver) ([]entityRegistration, error) {
	var regs []entityRegistration

	err := filepath.Walk(modulesRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		module := moduleNameFromPath(modulesRoot, path)
		if module == "" {
			return nil
		}

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}

		imports := fileImports(file)
		consts, err := resolver.packageConsts(filepath.Dir(path))
		if err != nil {
			return fmt.Errorf("package consts for %s: %w", path, err)
		}

		relPath, err := filepath.Rel(modulesRoot, path)
		if err != nil {
			return err
		}
		relPath = filepath.ToSlash(relPath)

		regs = append(regs, collectDirectCRUDRegistrations(file, module, relPath, imports, consts, resolver)...)
		regs = append(regs, collectPluginSpecRegistrations(file, module, relPath, imports, consts, resolver)...)
		regs = append(regs, collectManifestBuilderRegistrations(file, module, relPath, imports, consts, resolver)...)
		regs = append(regs, collectManifestEntityAppendRegistrations(file, module, relPath, imports, consts, resolver)...)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return regs, nil
}

func collectDirectCRUDRegistrations(
	file *ast.File,
	module, relPath string,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) []entityRegistration {
	var regs []entityRegistration

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		receiver, name, ok := selectorParts(call.Fun)
		if !ok || receiver != "crud" {
			return true
		}

		entity, ok := resolveEntityFromRegistrationCall(name, call.Args, imports, consts, resolver)
		if ok {
			regs = append(regs, entityRegistration{
				entity: entity,
				module: module,
				source: relPath,
				kind:   registrationKindRuntime,
			})
		}
		return true
	})

	return regs
}

func collectManifestBuilderRegistrations(
	file *ast.File,
	module, relPath string,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) []entityRegistration {
	var regs []entityRegistration

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		methodName := callSelectorName(call.Fun)
		if !isManifestEntityMethod(methodName) || len(call.Args) == 0 {
			return true
		}
		entity, ok := resolver.evalStringExpr(imports, consts, call.Args[0])
		if !ok {
			return true
		}
		regs = append(regs, entityRegistration{
			entity: entity,
			module: module,
			source: relPath,
			kind:   registrationKindManifest,
		})
		return true
	})

	return regs
}

func collectManifestEntityAppendRegistrations(
	file *ast.File,
	module, relPath string,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) []entityRegistration {
	var regs []entityRegistration

	ast.Inspect(file, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		lhs, ok := assign.Lhs[0].(*ast.SelectorExpr)
		if !ok || lhs.Sel == nil || lhs.Sel.Name != "Entities" {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		fnIdent, ok := call.Fun.(*ast.Ident)
		if !ok || fnIdent.Name != "append" || len(call.Args) < 2 {
			return true
		}
		for _, arg := range call.Args[1:] {
			lit, ok := arg.(*ast.CompositeLit)
			if !ok {
				continue
			}
			entity, ok := entityNameFromConfigLiteral(lit, imports, consts, resolver)
			if !ok {
				continue
			}
			regs = append(regs, entityRegistration{
				entity: entity,
				module: module,
				source: relPath,
				kind:   registrationKindManifest,
			})
		}
		return true
	})

	return regs
}

func collectPluginSpecRegistrations(
	file *ast.File,
	fallbackModule, relPath string,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) []entityRegistration {
	var regs []entityRegistration

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != "PluginSpec" || fn.Body == nil {
			continue
		}

		specExpr := pluginSpecExpr(fn)
		specLit, ok := specExpr.(*ast.CompositeLit)
		if !ok {
			continue
		}

		module := fallbackModule
		for _, elt := range specLit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}

			switch identName(kv.Key) {
			case "ID":
				if id, ok := resolver.evalStringExpr(imports, consts, kv.Value); ok && id != "" {
					module = id
				}
			case "Entities":
				entitiesLit, ok := kv.Value.(*ast.CompositeLit)
				if !ok {
					continue
				}
				for _, entityElt := range entitiesLit.Elts {
					entityLit, ok := entityElt.(*ast.CompositeLit)
					if !ok {
						continue
					}
					entityName, ok := entityNameFromConfigLiteral(entityLit, imports, consts, resolver)
					if !ok {
						continue
					}
					regs = append(regs, entityRegistration{
						entity: entityName,
						module: module,
						source: relPath,
						kind:   registrationKindManifest,
					})
				}
			}
		}
	}

	return regs
}

func pluginSpecExpr(fn *ast.FuncDecl) ast.Expr {
	locals := map[string]ast.Expr{}

	for _, stmt := range fn.Body.List {
		switch s := stmt.(type) {
		case *ast.AssignStmt:
			if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
				if ident, ok := s.Lhs[0].(*ast.Ident); ok {
					locals[ident.Name] = s.Rhs[0]
				}
			}
		case *ast.DeclStmt:
			gen, ok := s.Decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || len(vs.Values) == 0 {
					continue
				}
				for i, name := range vs.Names {
					idx := i
					if idx >= len(vs.Values) {
						idx = len(vs.Values) - 1
					}
					locals[name.Name] = vs.Values[idx]
				}
			}
		case *ast.ReturnStmt:
			if len(s.Results) != 1 {
				return nil
			}
			if ident, ok := s.Results[0].(*ast.Ident); ok {
				if expr, exists := locals[ident.Name]; exists {
					return expr
				}
			}
			return s.Results[0]
		}
	}

	return nil
}

func resolveEntityFromRegistrationCall(
	callName string,
	args []ast.Expr,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) (string, bool) {
	if len(args) == 0 {
		return "", false
	}

	switch callName {
	case "Register", "RegisterEntity":
		return resolver.evalStringExpr(imports, consts, args[0])
	case "RegisterConfiguredEntity":
		return resolver.entityNameFromConfigExpr(imports, consts, args[0])
	default:
		return "", false
	}
}

func (r *stringConstResolver) entityNameFromConfigExpr(
	imports, consts map[string]string,
	expr ast.Expr,
) (string, bool) {
	switch cfg := expr.(type) {
	case *ast.CallExpr:
		receiver, name, ok := selectorParts(cfg.Fun)
		if !ok || receiver != "crud" || len(cfg.Args) == 0 {
			return "", false
		}
		switch name {
		case "EntityConfigFor", "EntityConfigWithHooks":
			return r.evalStringExpr(imports, consts, cfg.Args[0])
		}
	case *ast.CompositeLit:
		return entityNameFromConfigLiteral(cfg, imports, consts, r)
	}
	return "", false
}

func entityNameFromConfigLiteral(
	lit *ast.CompositeLit,
	imports, consts map[string]string,
	resolver *stringConstResolver,
) (string, bool) {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch identName(kv.Key) {
		case "EntityName", "Name":
			return resolver.evalStringExpr(imports, consts, kv.Value)
		}
	}
	return "", false
}

func (r *stringConstResolver) evalStringExpr(
	imports, localConsts map[string]string,
	expr ast.Expr,
) (string, bool) {
	switch v := expr.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		if err != nil {
			return "", false
		}
		return s, true
	case *ast.Ident:
		s, ok := localConsts[v.Name]
		return s, ok
	case *ast.SelectorExpr:
		pkgIdent, ok := v.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		importPath, ok := imports[pkgIdent.Name]
		if !ok {
			return "", false
		}
		dir, ok := r.importDir(importPath)
		if !ok {
			return "", false
		}
		consts, err := r.packageConsts(dir)
		if err != nil {
			return "", false
		}
		s, ok := consts[v.Sel.Name]
		return s, ok
	case *ast.ParenExpr:
		return r.evalStringExpr(imports, localConsts, v.X)
	}
	return "", false
}

func (r *stringConstResolver) importDir(importPath string) (string, bool) {
	if !strings.HasPrefix(importPath, internalImportPrefix) {
		return "", false
	}
	return filepath.Join(r.internalRoot, strings.TrimPrefix(importPath, internalImportPrefix)), true
}

func (r *stringConstResolver) packageConsts(dir string) (map[string]string, error) {
	if cached, ok := r.cache[dir]; ok {
		return cached, nil
	}

	fset := token.NewFileSet()
	//nolint:staticcheck // SA1019: test reads package consts directly from source dir.
	pkgs, err := parser.ParseDir(fset, dir, func(info os.FileInfo) bool {
		return !info.IsDir() && strings.HasSuffix(info.Name(), ".go") && !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		return nil, err
	}

	var pending []pendingStringConst
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			imports := fileImports(file)
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok || len(vs.Values) == 0 {
						continue
					}
					for i, name := range vs.Names {
						idx := i
						if idx >= len(vs.Values) {
							idx = len(vs.Values) - 1
						}
						pending = append(pending, pendingStringConst{
							name:    name.Name,
							expr:    vs.Values[idx],
							imports: imports,
						})
					}
				}
			}
		}
	}

	resolved := map[string]string{}
	for {
		progress := false
		remaining := pending[:0]
		for _, item := range pending {
			if value, ok := r.evalStringExpr(item.imports, resolved, item.expr); ok {
				resolved[item.name] = value
				progress = true
				continue
			}
			remaining = append(remaining, item)
		}
		pending = remaining
		if !progress {
			break
		}
	}

	r.cache[dir] = resolved
	return resolved, nil
}

func fileImports(file *ast.File) map[string]string {
	imports := make(map[string]string, len(file.Imports))
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		if spec.Name != nil && spec.Name.Name != "" {
			name = spec.Name.Name
		}
		imports[name] = path
	}
	return imports
}

func selectorParts(expr ast.Expr) (string, string, bool) {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	return ident.Name, sel.Sel.Name, true
}

func callSelectorName(expr ast.Expr) string {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil {
		return ""
	}
	return sel.Sel.Name
}

func isManifestEntityMethod(name string) bool {
	switch name {
	case "Entity", "EntityWithPolicy", "EntityWithListPolicy", "EntityWithRestrictedFields", "EntityWithRestrictedFieldsAndListPolicy":
		return true
	default:
		return false
	}
}

func identName(expr ast.Expr) string {
	ident, ok := expr.(*ast.Ident)
	if !ok {
		return ""
	}
	return ident.Name
}

func moduleNameFromPath(modulesRoot, path string) string {
	rel, err := filepath.Rel(modulesRoot, path)
	if err != nil {
		return ""
	}
	parts := strings.Split(rel, string(os.PathSeparator))
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func appendUniqueString(items []string, value string) []string {
	for _, existing := range items {
		if existing == value {
			return items
		}
	}
	return append(items, value)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func normalizeEntityKey(name string) string {
	return entitypolicy.NormalizeEntity(name)
}
