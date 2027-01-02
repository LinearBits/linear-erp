package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDecodeLinesValidatesShapeAndAcceptsTypedSuppliers(t *testing.T) {
	for _, raw := range []any{"not JSON", `{"supplier":"v1"}`, 1, true, "null", " null "} {
		if _, err := decodeLines[string](raw, "supplier_ids"); err == nil {
			t.Errorf("supplier list %v accepted", raw)
		}
	}
	for _, raw := range []any{[]string{"v1", "v2"}, []any{"v1", "v2"}, `["v1","v2"]`} {
		lines, err := decodeLines[string](raw, "supplier_ids")
		if err != nil || len(lines) != 2 {
			t.Errorf("typed supplier list lost: %v, %v", lines, err)
		}
	}
}

func TestNormalizeOrderUpdate_BlocksLockedWarehouseAndAddress(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Warehouse",
		map[string]any{"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "is_active": true, "address": "123 Old St"},
		map[string]any{"id": "wh-2", "tenant_id": "t1", "company_id": "c1", "is_active": true, "address": "456 New Rd"},
	)
	repo.Seed(types.EntityPurchaseOrder,
		map[string]any{"id": "po-approved", "tenant_id": "t1", "company_id": "c1", "status": "approved", "warehouse_id": "wh-1", "shipping_address": "123 Old St"},
		map[string]any{"id": "po-draft", "tenant_id": "t1", "company_id": "c1", "status": "draft", "warehouse_id": "wh-1", "shipping_address": "123 Old St"},
	)
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	for _, patch := range []map[string]any{
		{"warehouse_id": "wh-2"},
		{"shipping_address": "PO Box 99"},
	} {
		if err := h.normalizeOrderUpdate(ctx, "po-approved", patch); err == nil {
			t.Fatalf("locked purchase order allowed mutation %v", patch)
		}
	}
	echo := map[string]any{"warehouse_id": "wh-1", "shipping_address": "123 Old St"}
	if err := h.normalizeOrderUpdate(ctx, "po-approved", echo); err != nil {
		t.Fatalf("unchanged locked warehouse/address rejected: %v", err)
	}
	draftPatch := map[string]any{"warehouse_id": "wh-2"}
	if err := h.normalizeOrderUpdate(ctx, "po-draft", draftPatch); err != nil {
		t.Fatalf("draft warehouse move failed: %v", err)
	}
	if addr, _ := draftPatch["shipping_address"].(map[string]any); addr["address"] != "456 New Rd" {
		t.Fatalf("shipping_address = %#v, want warehouse address", draftPatch["shipping_address"])
	}
}

func TestRepackLine_RequiresPackPriceWhenConvertingPricedLine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p-1", "tenant_id": "t1", "company_id": "c1", "name": "Flour"})
	repo.Seed("ProductUnit", map[string]any{"id": "pu-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p-1", "unit_name": "case", "units_per_pack": 12.0})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	current := map[string]any{"id": "poi-1", "product_id": "p-1", "quantity": 10.0, "unit_price": 25.0}
	patch := map[string]any{"pack_quantity": 2.0, "pack_unit": "case", "pack_size": 12.0}
	merged := map[string]any{"id": "poi-1", "product_id": "p-1", "quantity": 10.0, "unit_price": 25.0, "pack_quantity": 2.0, "pack_unit": "case", "pack_size": 12.0}
	if err := h.repackLine(ctx, current, patch, merged); err == nil || !strings.Contains(err.Error(), "price of a pack") {
		t.Fatalf("converting priced line to packs without pack_price = %v, want pack_price validation error", err)
	}
}

func TestNormalizeLineUpdate_RefreshesDescriptionOnProductChange(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "currency": "USD"})
	repo.Seed("Product",
		map[string]any{"id": "p-1", "name": "Flour", "status": "active", "purchaseable": true},
		map[string]any{"id": "p-2", "name": "Sugar", "status": "active", "purchaseable": true},
	)
	repo.Seed(types.EntityPurchaseOrder, map[string]any{"id": "po-1", "company_id": "c1", "status": "draft", "currency": "USD"})
	repo.Seed(types.EntityPurchaseOrderItem, map[string]any{
		"id": "poi-1", "purchase_order_id": "po-1", "product_id": "p-1", "description": "Flour", "quantity": 2.0, "unit_price": 10.0,
	})
	h := purchaseOrderHooks{port: crud.NewCRUDPort(repo)}
	patch := map[string]any{"product_id": "p-2"}
	if err := h.normalizeLineUpdate(ctx, "poi-1", patch); err != nil {
		t.Fatalf("line product swap failed: %v", err)
	}
	if patch["description"] != "Sugar" {
		t.Fatalf("description after swapping product = %v, want Sugar", patch["description"])
	}
}

func TestNormalizeRFQUpdate_AllowsQuotedDraftSaveWithUnchangedItems(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p-1", "name": "Flour"})
	lines := []any{map[string]any{"product_id": "p-1", "quantity": 2.0}}
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "status": rfqDraft, "rfq_number": "RFQ-001", "currency": "USD", "title": "Restock", "items": lines,
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{"id": "q-1", "rfq_id": "rfq-1", "status": quotationReceived})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	patch := map[string]any{
		"status": rfqSent,
		"items":  []any{map[string]any{"product_id": "p-1", "quantity": 2.0}},
	}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", patch); err != nil {
		t.Fatalf("saving quoted draft RFQ with unchanged items failed: %v", err)
	}
	if _, kept := patch["items"]; kept {
		t.Fatal("unchanged items should be stripped from patch")
	}
}

func TestReopenRFQOfOrder_WorksAfterSupplierChange(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor",
		map[string]any{"id": "v-1", "name": "Acme", "status": "active"},
		map[string]any{"id": "v-2", "name": "Other", "status": "active"},
	)
	repo.Seed("Product", map[string]any{"id": "p-1", "name": "Flour"})
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
		"rfq_number": "RFQ-1", "currency": "USD",
		"items": []any{map[string]any{"product_id": "p-1", "quantity": 1.0}},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
		"supplier_id": "v-1", "status": quotationReceived, "currency": "USD",
		"total_amount": 10.0, "items": []any{map[string]any{"product_id": "p-1", "unit_price": 10.0}},
	})
	port := crud.NewCRUDPort(repo)
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, allowAll{})
	registry.Register(plugincaps.CapTaxCalculation, zeroPurchaseOrderTax{})
	registry.Register(plugincaps.CapCatalogLookup, plugincaps.CatalogLookupPort(stubPOCatalog{}))
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: registry, TxMgr: testutil.NoOpTxManager{}})
	rfqs := crud.NewCompositeServiceFromDeps(crud.EntityConfigFor(types.EntityRFQ, "purchasing"), deps)
	orders := newServiceWithNumber(deps, func(context.Context, string, string) (string, error) { return "PO-TEST", nil })
	domain := NewDomain(deps, nil, orders, rfqs)
	fns := functions.NewRegistry()
	RegisterFunctions(fns, domain)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "company_admin"})

	awarded, err := domain.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := port.Update(ctx, types.EntityPurchaseOrder, awarded.PurchaseOrderID, map[string]any{"supplier_id": "v-2"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"purchase_order_id": awarded.PurchaseOrderID, "action": "cancel"})
	if _, err := fns.Dispatch(ctx, "approvePurchaseOrder", raw); err != nil {
		t.Fatalf("cancel PO after supplier change failed: %v", err)
	}
	rfq, _ := port.Get(ctx, types.EntityRFQ, "rfq-1")
	if conv.AsString(rfq["status"]) != rfqSent {
		t.Fatalf("RFQ status = %v, want sent after cancelling PO whose supplier changed", rfq["status"])
	}
	quote, _ := port.Get(ctx, types.EntityVendorQuotation, "q-1")
	if conv.AsString(quote["status"]) != quotationReceived {
		t.Fatalf("quotation status = %v, want received", quote["status"])
	}
}

func TestPurchaseOrderBudgetNet_UsesStoredOrderTaxBasisOnApproval(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	ctx := adminCtx()
	// Save submitted PO totals as tax-inclusive: 10*30 + (2*100-40) = 460 - 20 = 440 gross, tax 50 -> 390 net, 440 total.
	if _, err := f.repo.Update(ctx, "PurchaseOrder", "po-1", map[string]any{"subtotal": 390.0, "tax_total": 50.0, "total": 440.0}); err != nil {
		t.Fatal(err)
	}
	// Live tax setting currently says false (flipped while awaiting approval).
	if _, err := f.act(ctx, "approve"); err != nil {
		t.Fatal(err)
	}
	if f.budget.req.Amount != 390 {
		t.Fatalf("inclusive PO charged %v after setting flipped false, want 390 net", f.budget.req.Amount)
	}

	// Now test tax-exclusive submitted PO (440 net + 50 tax = 490 total) when setting flipped true.
	f2 := newPurchasingFixture(t, "submitted")
	if _, err := f2.repo.Update(ctx, "PurchaseOrder", "po-1", map[string]any{"subtotal": 440.0, "tax_total": 50.0, "total": 490.0}); err != nil {
		t.Fatal(err)
	}
	f2.repo.Seed("SystemSetting", map[string]any{
		"id": "s-1", "tenant_id": "t1", "company_id": "c1",
		"category": "tax", "setting_key": "purchase_prices_include_tax", "setting_value": "true",
	})
	if _, err := f2.act(ctx, "approve"); err != nil {
		t.Fatal(err)
	}
	if f2.budget.req.Amount != 440 {
		t.Fatalf("exclusive PO charged %v after setting flipped true, want 440 net", f2.budget.req.Amount)
	}
}
