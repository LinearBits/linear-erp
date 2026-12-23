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

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/ownership"
)

const moduleImportRoot = "github.com/LinearBits/linear-erp/internal/modules/"

func erpBackendRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve backend/erp root: %v", err)
	}
	return root
}

func importModuleName(importPath string) (string, bool) {
	if !strings.HasPrefix(importPath, moduleImportRoot) {
		return "", false
	}
	rest := strings.TrimPrefix(importPath, moduleImportRoot)
	mod, _, _ := strings.Cut(rest, "/")
	if mod == "" || mod == "allimports" {
		return "", false
	}
	return mod, true
}

func TestSuiteBoundaries_ZeroCrossModuleGoImports(t *testing.T) {
	modulesRoot := filepath.Join(erpBackendRoot(t), "internal", "modules")
	fset := token.NewFileSet()
	var violations []string

	err := filepath.WalkDir(modulesRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == "_template" || d.Name() == "allimports" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(modulesRoot, path)
		if err != nil {
			return err
		}
		ownerMod, _, _ := strings.Cut(rel, string(filepath.Separator))
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			rawPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			targetMod, ok := importModuleName(rawPath)
			if ok && targetMod != ownerMod {
				violations = append(violations, rel+": "+ownerMod+" imports "+rawPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/modules: %v", err)
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("cross-module Go imports forbidden (%d):\n%s", len(violations), strings.Join(violations, "\n"))
	}
}

func TestSuiteBoundaries_NoFeatureSuiteImportsInPlatformOrAdapters(t *testing.T) {
	root := erpBackendRoot(t)
	fset := token.NewFileSet()
	var violations []string

	for _, area := range []string{"internal/platform", "internal/adapters"} {
		dir := filepath.Join(root, area)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			for _, imp := range file.Imports {
				rawPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					continue
				}
				targetMod, ok := importModuleName(rawPath)
				if !ok {
					continue
				}
				suiteID, known := suites.SuiteForModule(targetMod)
				if !known || suiteID != suites.SuiteKernel {
					violations = append(violations, rel+" imports non-kernel module package "+rawPath)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", area, err)
		}
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("non-kernel module imports in platform/adapters forbidden (%d):\n%s", len(violations), strings.Join(violations, "\n"))
	}
}

func TestSuiteBoundaries_NoCrossSuiteRequiresOrDependsOn(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	manifests := pluginkit.All()
	providerSuite := make(map[pluginkit.Capability]suites.SuiteID)
	for _, m := range manifests {
		sid, ok := suites.SuiteForModule(m.ID)
		if !ok {
			continue
		}
		for _, p := range m.Provides {
			providerSuite[p] = sid
		}
	}

	var violations []string
	for _, m := range manifests {
		ownerSuite, ok := suites.SuiteForModule(m.ID)
		if !ok {
			continue
		}
		for _, dep := range m.DependsOn {
			depSuite, ok := suites.SuiteForModule(dep)
			if !ok {
				violations = append(violations, m.ID+" DependsOn unknown module "+dep)
				continue
			}
			if depSuite != suites.SuiteKernel && depSuite != ownerSuite {
				violations = append(violations, m.ID+" ("+string(ownerSuite)+") DependsOn "+dep+" ("+string(depSuite)+") — convert cross-suite edge to Uses or optional seam")
			}
		}
		for _, req := range m.Requires {
			ps, ok := providerSuite[req]
			if !ok {
				continue
			}
			if ps != suites.SuiteKernel && ps != ownerSuite {
				violations = append(violations, m.ID+" ("+string(ownerSuite)+") Requires "+string(req)+" provided by "+string(ps)+" — convert cross-suite edge to Uses")
			}
		}
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("cross-suite hard dependencies forbidden (%d):\n%s", len(violations), strings.Join(violations, "\n"))
	}
}

var sqlTableClauseRe = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+([a-z_][a-z0-9_]*)\b`)

// TestSuiteBoundaries_ExtendsNameARealEntity: a module extends another
// module's record by name only, so a name nobody owns would never run.
func TestSuiteBoundaries_ExtendsNameARealEntity(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners := make(map[string]string)
	for _, m := range pluginkit.All() {
		for _, entity := range m.Entities {
			owners[entitypolicy.NormalizeEntity(entity.Name)] = m.ID
		}
	}
	for _, m := range pluginkit.All() {
		for _, extension := range m.Extends {
			if owner := owners[extension.Entity]; owner == "" || owner == m.ID {
				t.Errorf("%s extends %q, which belongs to %q; name a record of another module", m.ID, extension.Entity, owner)
			}
		}
	}
}

// knownCrossSuiteRawSQL baselines existing cross-suite table touches in shared Postgres SQL
// so new cross-suite raw SQL queries are rejected unless routed through plugincaps/outbox.
var knownCrossSuiteRawSQL = map[string]bool{}

func TestSuiteBoundaries_CrossSuiteRawSQLRatchet(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	owners, err := ownership.Build(pluginkit.All())
	if err != nil {
		t.Fatalf("table ownership: %v", err)
	}
	tableOwner := make(map[string]suites.SuiteID, len(owners))
	for table, owner := range owners {
		tableOwner[table] = owner.Suite
	}

	modulesRoot := filepath.Join(erpBackendRoot(t), "internal", "modules")
	fset := token.NewFileSet()
	found := make(map[string]string)

	err = filepath.WalkDir(modulesRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == "_template" || d.Name() == "allimports" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(modulesRoot, path)
		if err != nil {
			return err
		}
		ownerMod, _, _ := strings.Cut(rel, string(filepath.Separator))
		ownerSuite, knownMod := suites.SuiteForModule(ownerMod)
		if !knownMod {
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
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, match := range sqlTableClauseRe.FindAllStringSubmatch(val, -1) {
				tbl := strings.ToLower(match[1])
				targetSuite, owned := tableOwner[tbl]
				if !owned || targetSuite == ownerSuite || targetSuite == suites.SuiteKernel {
					continue
				}
				key := ownerMod + ":" + tbl
				if _, exists := found[key]; !exists {
					found[key] = rel + " (" + string(ownerSuite) + " -> " + string(targetSuite) + ")"
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/modules: %v", err)
	}

	var newViolations []string
	for key, loc := range found {
		if !knownCrossSuiteRawSQL[key] {
			newViolations = append(newViolations, key+" at "+loc)
		}
	}
	sort.Strings(newViolations)
	if len(newViolations) > 0 {
		t.Fatalf("new cross-suite raw SQL table references detected (%d); use plugincaps instead:\n%s",
			len(newViolations), strings.Join(newViolations, "\n"))
	}
}
