package suites

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSuiteMetadataReadsDoNotShareModules(t *testing.T) {
	for _, reader := range []struct {
		name string
		read func() SuiteSpec
	}{
		{"catalog", func() SuiteSpec { return Catalog()[0] }},
		{"spec", func() SuiteSpec {
			spec, ok := Spec(SuiteKernel)
			if !ok {
				t.Fatal("kernel suite missing")
			}
			return spec
		}},
	} {
		t.Run(reader.name, func(t *testing.T) {
			snapshot := reader.read()
			original := snapshot.Modules[0]
			t.Cleanup(func() { snapshot.Modules[0] = original })
			snapshot.Modules[0] = "changed-by-reader"

			fresh, ok := Spec(snapshot.ID)
			if !ok || fresh.Modules[0] != original {
				t.Fatalf("Spec changed after editing a returned snapshot: %+v", fresh)
			}
			if got := Catalog()[0].Modules[0]; got != original {
				t.Fatalf("Catalog module = %q after editing a returned snapshot, want %q", got, original)
			}
		})
	}
}

func TestCatalog_CoversEveryERPModuleUniquely(t *testing.T) {
	modulesDir, err := filepath.Abs("../modules")
	if err != nil {
		t.Fatalf("resolve modules dir: %v", err)
	}
	entries, err := os.ReadDir(modulesDir)
	if err != nil {
		t.Fatalf("read modules dir: %v", err)
	}

	seenModules := make(map[string]SuiteID)
	for _, s := range Catalog() {
		if s.ID == "" || s.Schema == "" || s.Title == "" {
			t.Fatalf("invalid suite metadata: %+v", s)
		}
		for _, m := range s.Modules {
			if prev, dup := seenModules[m]; dup {
				t.Fatalf("module %q assigned to both %q and %q", m, prev, s.ID)
			}
			seenModules[m] = s.ID
		}
	}

	var fsModules []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "_template" || name == "allimports" {
			continue
		}
		modPath := filepath.Join(modulesDir, name)
		hasPlugin := fileExists(filepath.Join(modPath, "plugin.go"))
		hasModule := fileExists(filepath.Join(modPath, "module.go"))
		if !hasPlugin && !hasModule {
			continue
		}
		fsModules = append(fsModules, name)
		if _, ok := seenModules[name]; !ok {
			t.Errorf("module directory %q is missing from internal/suites/catalog.go", name)
		}
	}

	for mod, suiteID := range seenModules {
		if !slices.Contains(fsModules, mod) {
			t.Errorf("catalog suite %q references unknown module %q", suiteID, mod)
		}
		if SchemaForModule(mod) == "" {
			t.Errorf("SchemaForModule(%q) returned empty schema", mod)
		}
	}

	if got, want := len(fsModules), 55; got != want {
		t.Fatalf("module count = %d, want %d", got, want)
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
