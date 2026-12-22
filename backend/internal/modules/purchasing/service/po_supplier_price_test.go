package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A line without a price takes the supplier's; one that has a price keeps it,
// zero included, and an item the supplier lists no price for stays at zero.
func TestApplySupplierPrice(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("VendorItem", map[string]any{
		"id": "vi-1", "vendor_id": "v-1", "product_id": "p-1", "currency": "EUR", "unit_price": 4.25, "supplier_sku": "F-1",
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo), vendors: pluginkit.NewPort(registry, pluginkit.VendorLookupCapability)}
	order := map[string]any{"supplier_id": "v-1", "company_id": "c1", "currency": "EUR"}
	for name, tc := range map[string]struct {
		line        map[string]any
		price, code any
	}{
		"no price":      {map[string]any{"product_id": "p-1", "quantity": 2.0}, 4.25, "F-1"},
		"own price":     {map[string]any{"product_id": "p-1", "quantity": 2.0, "unit_price": 3.0}, 3.0, "F-1"},
		"free goods":    {map[string]any{"product_id": "p-1", "quantity": 2.0, "unit_price": 0.0}, 0.0, "F-1"},
		"not listed":    {map[string]any{"product_id": "p-2", "quantity": 2.0}, nil, nil},
		"code is given": {map[string]any{"product_id": "p-1", "quantity": 2.0, "supplier_sku": "X"}, 4.25, "X"},
	} {
		if err := h.applySupplierPrice(context.Background(), order, tc.line, packs.Packs{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.line["unit_price"] != tc.price || tc.line["supplier_sku"] != tc.code {
			t.Errorf("%s: line = %v", name, tc.line)
		}
	}
}
