package commissions_test

import (
	"slices"
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/commissions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestModuleIntegrationManifestRegistered(t *testing.T) {
	assertModuleManifestRegistered(t, "commissions")
}

func assertModuleManifestRegistered(t *testing.T, moduleID string) {
	t.Helper()
	for _, manifest := range pluginkit.All() {
		if manifest.ID != moduleID {
			continue
		}
		if manifest.Title == "" || manifest.Version == "" {
			t.Fatalf("manifest %q missing title or version", moduleID)
		}
		return
	}
	t.Fatalf("manifest %q not registered", moduleID)
}

// The app refuses a capability the module does not declare, so without this a
// commission cannot be paid from a till.
func TestCommissionsMayUseTheTill(t *testing.T) {
	for _, manifest := range pluginkit.All() {
		if manifest.ID == "commissions" && !slices.Contains(manifest.Uses, plugincaps.CapPOSSessionOps) {
			t.Fatalf("commissions uses %v, want %s among them", manifest.Uses, plugincaps.CapPOSSessionOps)
		}
	}
}

// A commission rule has no voided status: the list retires it by archiving.
func TestCommissionRuleIsArchivableNotVoidable(t *testing.T) {
	for _, manifest := range pluginkit.All() {
		if manifest.ID != "commissions" {
			continue
		}
		for _, entity := range manifest.Entities {
			switch entity.Name {
			case "CommissionRule":
				if entity.PolicyFlags&pluginkit.FlagArchivable == 0 || entity.PolicyFlags&pluginkit.FlagVoidable != 0 {
					t.Fatalf("CommissionRule flags %b: want archivable, not voidable", entity.PolicyFlags)
				}
			}
		}
		return
	}
	t.Fatal("commissions manifest not registered")
}
