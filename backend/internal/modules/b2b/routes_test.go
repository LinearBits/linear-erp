package b2b_test

import (
	"testing"

	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

// TestTenantEnablementSmoke verifies b2b is promoted and tenant-enabled by default.
func TestTenantEnablementSmoke(t *testing.T) {
	spec := b2btypes.PluginSpec()
	if spec.CatalogStatus != "promoted" {
		t.Fatalf("expected catalogStatus promoted, got %q", spec.CatalogStatus)
	}
	if !spec.EnabledByDefault {
		t.Fatal("b2b plugin should be enabled by default for tenant enablement")
	}
	manifest := entityplugin.BuildPromotedManifest(spec)
	if manifest.ID != spec.ID {
		t.Fatalf("manifest.ID = %q, want %q", manifest.ID, spec.ID)
	}
	if !manifest.EnabledByDefault {
		t.Fatal("promoted manifest should preserve EnabledByDefault")
	}
	if len(spec.Functions) == 0 {
		t.Fatal("promoted b2b module must declare lifecycle functions")
	}
}

// A generic save cannot change the lifecycle status: the entity restricts it.
func TestLifecycleStatusIsRestricted(t *testing.T) {
	for _, e := range b2btypes.PluginSpec().Entities {
		if e.Name != b2btypes.EntityB2bContract {
			continue
		}
		for _, f := range e.RestrictedFields {
			if f == "status" {
				return
			}
		}
		t.Fatalf("%s RestrictedFields = %v, want status", e.Name, e.RestrictedFields)
	}
	t.Fatal("entity missing from the spec")
}
