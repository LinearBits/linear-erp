package recruitment_test

import (
	"testing"

	recruitmenttypes "github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

func TestPluginSpec(t *testing.T) {
	spec := recruitmenttypes.PluginSpec()
	if spec.ID != "recruitment" {
		t.Fatalf("expected ID %q, got %q", "recruitment", spec.ID)
	}
	if len(spec.Entities) == 0 {
		t.Fatal("PluginSpec must declare at least one entity")
	}
}

func TestPromotedManifestProductionStatus(t *testing.T) {
	spec := recruitmenttypes.PluginSpec()
	m := entityplugin.BuildPromotedManifest(spec)
	if m.CatalogStatus != "production" {
		t.Fatalf("expected production catalogStatus, got %q", m.CatalogStatus)
	}
	if len(m.Entities) < 2 {
		t.Fatal("promoted manifest must include JobPosting and JobApplication entities")
	}
}
