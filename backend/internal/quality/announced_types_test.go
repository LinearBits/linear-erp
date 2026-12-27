package quality

import (
	"go/ast"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// A company can only start a workflow on a record type the designer offers and
// a workflow may name, so each type a module announces is one of the entity
// API's, or listed with its fields in recordfields.
func TestAnnouncedRecordTypes_CanStartAWorkflow(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	announcedAt := announcedRecordTypes(t)
	if len(announcedAt) < 40 {
		t.Fatalf("found only %d announced record types: the scan sees too little", len(announcedAt))
	}
	listed := map[string]bool{}
	for _, kept := range recordfields.Announced() {
		listed[kept.Type] = true
		if _, served := entityregistry.Get(kept.Type); served {
			t.Errorf("%s has an entity API: take it out of recordfields.Announced", kept.Type)
		}
		if announcedAt[kept.Type] == "" {
			t.Errorf("nothing announces %s: take it out of recordfields.Announced", kept.Type)
		}
		if seen, _ := recordfields.SeenBy(kept.Type, map[string]any{kept.WithType: "Customer"}); (seen.Record == "") == (seen.Right == "") {
			t.Errorf("%s does not say who may see one: name the field with the record it belongs to (With), or a permission (Right)", kept.Type)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(announcedAt)) {
		if _, served := entityregistry.Get(name); !served && !listed[name] {
			t.Errorf("%s announces %s, and no workflow can start on it: list it with its fields in internal/platform/recordfields/announced.go", announcedAt[name], name)
		}
	}
}

// announcedRecordTypes are the types passed to crud.PublishCreated and its
// neighbours by name, each with a place that does.
func announcedRecordTypes(t *testing.T) map[string]string {
	t.Helper()
	source := &moduleSource{root: erpBackendRoot(t), fset: token.NewFileSet()}
	found := map[string]string{}
	err := filepath.WalkDir(filepath.Join(source.root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(source.root, path)
		if err != nil {
			return err
		}
		dir := filepath.ToSlash(rel)
		pkg, err := source.load(dir)
		if err != nil {
			return err
		}
		for _, file := range pkg.files {
			if file.imports["crud"] == "" {
				continue
			}
			ast.Inspect(file.tree, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) < 3 {
					return true
				}
				fun, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if _, announces := announcers[fun.Sel.Name]; !announces {
					return true
				}
				if name, known := source.text(dir, file, call.Args[1], 0); known {
					found[name] = file.path
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
