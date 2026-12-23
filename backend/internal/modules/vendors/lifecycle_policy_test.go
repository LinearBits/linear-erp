package vendors

import (
	"testing"

	vendorstypes "github.com/LinearBits/linear-erp/internal/modules/vendors/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestGenericWriteStartsVendorsActive(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("Vendor", map[string]any{"status": "active"}); err != nil {
		t.Fatalf("creating an active vendor: %v", err)
	}
	for _, status := range []string{"inactive", "draft", "pending", "suspended", "archived", "blacklisted"} {
		if err := entitypolicy.PrepareGenericCreate("Vendor", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("Vendor", map[string]any{"status": "active"}, map[string]any{"status": "active"}); err != nil {
		t.Fatalf("echoing active: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Vendor", map[string]any{"status": "active"}, map[string]any{"status": "inactive"}); err == nil {
		t.Fatal("expected deactivating by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Vendor", map[string]any{"status": "active"}, map[string]any{"status": "suspended"}); err == nil {
		t.Fatal("expected suspending by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Vendor", map[string]any{"status": "inactive"}, map[string]any{"status": "archived"}); err != nil {
		t.Fatalf("archiving an inactive vendor: %v", err)
	}
}

func TestVendorsAreArchivedNotVoided(t *testing.T) {
	for _, e := range vendorstypes.PluginSpec().Entities {
		if e.Name == vendorstypes.EntityVendorItem {
			continue // a price is ended by its date, or deleted
		}
		if e.PolicyFlags&pluginkit.FlagVoidable != 0 || e.PolicyFlags&pluginkit.FlagArchivable == 0 {
			t.Fatalf("%s must be archivable and not voidable (flags %b)", e.Name, e.PolicyFlags)
		}
	}
}
