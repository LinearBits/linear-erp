package purchasing

import (
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestPurchasingModuleName(t *testing.T) {
	var m PurchasingModule
	if m.Name() != "purchasing" {
		t.Fatalf("expected module name purchasing, got %q", m.Name())
	}
}

// Purchasing totals are taxed when the finance suite is on and untaxed
// without it, so tax is a use, not a requirement.
func TestPurchasingUsesTaxCalculation(t *testing.T) {
	var m PurchasingModule
	for _, capability := range m.Manifest().Requires {
		if capability == pluginkit.Capability(plugincaps.CapTaxCalculation) {
			t.Fatal("purchasing must boot without the finance suite: tax calculation is a use")
		}
	}
	for _, capability := range m.Manifest().Uses {
		if capability == pluginkit.Capability(plugincaps.CapTaxCalculation) {
			return
		}
	}
	t.Fatal("purchasing totals use the tax calculation capability")
}

func TestVendorQuotationsCanBeListedByRFQ(t *testing.T) {
	var m PurchasingModule
	for _, entity := range m.Manifest().Entities {
		if entity.Name != "vendorquotation" {
			continue
		}
		for _, field := range entity.AllowedFilterFields {
			if field == "rfq_id" {
				return
			}
		}
		t.Fatalf("vendorquotation filters = %v, want rfq_id (the RFQ page lists an RFQ's quotations)", entity.AllowedFilterFields)
	}
	t.Fatal("vendorquotation entity not declared")
}

func TestPurchaseOrdersCanBeFilteredByExpectedDay(t *testing.T) {
	var m PurchasingModule
	for _, entity := range m.Manifest().Entities {
		if entity.Name != "purchaseorder" {
			continue
		}
		if !slices.Contains(entity.AllowedFilterFields, "expected_at") {
			t.Fatalf("purchaseorder filters = %v, want expected_at (the procurement hub counts late orders)", entity.AllowedFilterFields)
		}
		return
	}
	t.Fatal("purchaseorder entity not declared")
}
