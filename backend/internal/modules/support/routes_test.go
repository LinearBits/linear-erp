package support

import (
	"strings"
	"testing"

	supporttypes "github.com/LinearBits/linear-erp/internal/modules/support/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestModuleInit verifies that NewModule and its manifest initialise without panic.
func TestModuleInit(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("NewModule panicked: %v", r)
		}
	}()

	m := NewModule(depstest.Complete(pluginkit.ServiceDeps{})) // zero-value deps sufficient for manifest/name checks
	if m == nil {
		t.Fatal("NewModule returned nil")
	}
	if m.Name() != "support" {
		t.Fatalf("expected Name()=support, got %q", m.Name())
	}
}

// TestManifestEntities verifies that the plugin manifest covers the expected entities.
func TestManifestEntities(t *testing.T) {
	spec := supporttypes.PluginSpec()
	if spec.ID != "support" {
		t.Fatalf("unexpected spec ID: %q", spec.ID)
	}

	entityNames := make(map[string]bool, len(spec.Entities))
	for _, e := range spec.Entities {
		entityNames[e.Name] = true
	}

	required := []string{
		supporttypes.EntitySupportCase,
		supporttypes.EntitySupportArticle,
	}
	for _, name := range required {
		if !entityNames[name] {
			t.Errorf("entity %q not found in spec", name)
		}
	}
}

// status and resolved_at change only through the lifecycle functions, and the
// case number is assigned on create; generic writes strip all three.
func TestSupportCaseManifestRestrictsServerFields(t *testing.T) {
	mod := NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	for _, e := range mod.Manifest().Entities {
		if e.Name != supporttypes.EntitySupportCase {
			continue
		}
		want := []string{"status", "resolved_at", "case_number"}
		if strings.Join(e.RestrictedFields, ",") != strings.Join(want, ",") {
			t.Fatalf("SupportCase RestrictedFields = %v, want %v", e.RestrictedFields, want)
		}
		return
	}
	t.Fatal("SupportCase entity missing from manifest")
}
