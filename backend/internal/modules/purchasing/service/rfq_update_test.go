package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRFQUpdateDropsClientAwardFields(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqDraft})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	patch := map[string]any{
		"title": "Restock", "awarded_quotation_id": "fake-quote", "awarded_supplier_id": "fake-vendor",
	}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", patch); err != nil {
		t.Fatal(err)
	}
	if _, ok := patch["awarded_quotation_id"]; ok {
		t.Fatal("client award quotation survived normalization")
	}
	if _, ok := patch["awarded_supplier_id"]; ok {
		t.Fatal("client award supplier survived normalization")
	}
}

func TestRFQUpdateKeepsServerAssignedNumber(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqDraft, "rfq_number": "RFQ-001"})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", map[string]any{"rfq_number": "RFQ-OVERRIDE"}); err == nil {
		t.Fatal("draft RFQ accepted a client-edited number")
	}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", map[string]any{"rfq_number": "RFQ-001"}); err != nil {
		t.Fatalf("unchanged RFQ number was rejected: %v", err)
	}
}

func TestRFQUpdateRejectsLineAndCurrencyChangesAfterQuotation(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqDraft, "currency": "USD"})
	repo.Seed(types.EntityVendorQuotation, map[string]any{"id": "quote-1", "rfq_id": "rfq-1", "status": quotationReceived})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	for _, patch := range []map[string]any{
		{"items": []map[string]any{{"product_id": "p-1", "quantity": 2.0}}},
		{"currency": "EUR"},
	} {
		if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", patch); err == nil {
			t.Fatalf("accepted a quoted RFQ change: %v", patch)
		}
	}
}

// A sent RFQ's lines are fixed. A client that reads it and saves it back with
// a new due date repeats them unchanged: that save goes through.
func TestRFQUpdateAcceptsTheStoredRecordOnceSent(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	lines := []any{map[string]any{"product_id": "p-1", "quantity": 2.0}}
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "status": rfqSent, "rfq_number": "RFQ-001", "currency": "USD", "title": "Restock", "items": lines,
	})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	record := map[string]any{
		"id": "rfq-1", "status": rfqSent, "rfq_number": "RFQ-001", "currency": "USD", "title": "Restock",
		"items": []any{map[string]any{"product_id": "p-1", "quantity": 2.0}}, "due_date": "2026-11-01",
	}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", record); err != nil {
		t.Fatalf("saving the stored RFQ with a due date: %v", err)
	}
	if _, written := record["items"]; written {
		t.Fatal("the unchanged lines must not be rewritten")
	}
	changed := map[string]any{"items": []any{map[string]any{"product_id": "p-1", "quantity": 3.0}}}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", changed); err == nil {
		t.Fatal("a sent RFQ accepted other lines")
	}
}

// A supplier made inactive after it was invited stays on the RFQ, so another
// can still be asked; an inactive one cannot be newly invited.
func TestRFQUpdateKeepsAnInvitedSupplierNowInactive(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Vendor",
		map[string]any{"id": "v-old", "status": "inactive"},
		map[string]any{"id": "v-new", "status": "active"},
		map[string]any{"id": "v-gone", "status": "inactive"},
	)
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqSent, "supplier_ids": []any{"v-old"}})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	h := rfqHooks{deps: pluginkit.ServiceDeps{Registry: registry}, port: crud.NewCRUDPort(repo)}

	patch := map[string]any{"supplier_ids": []any{"v-old", "v-new"}}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", patch); err != nil {
		t.Fatalf("asking one more supplier: %v", err)
	}
	if got := patch["supplier_ids"].([]string); len(got) != 2 {
		t.Fatalf("supplier_ids = %v, want both", got)
	}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", map[string]any{"supplier_ids": []any{"v-old", "v-gone"}}); err == nil {
		t.Fatal("an inactive supplier was newly invited")
	}
}

// Cancelling an RFQ rejects the quotations it received: nothing can be
// awarded on a cancelled RFQ.
func TestRFQCancelRejectsItsQuotations(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqSent}, map[string]any{"id": "rfq-2", "status": rfqSent})
	repo.Seed(types.EntityVendorQuotation,
		map[string]any{"id": "quote-1", "rfq_id": "rfq-1", "status": quotationReceived},
		map[string]any{"id": "quote-2", "rfq_id": "rfq-1", "status": quotationReceived},
		map[string]any{"id": "quote-other", "rfq_id": "rfq-2", "status": quotationReceived},
	)
	port := crud.NewCRUDPort(repo)
	h := rfqHooks{port: port}
	if err := h.normalizeRFQUpdate(context.Background(), "rfq-1", map[string]any{"status": rfqCancelled}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"quote-1": quotationRejected, "quote-2": quotationRejected, "quote-other": quotationReceived} {
		quote, err := port.Get(context.Background(), types.EntityVendorQuotation, id)
		if err != nil {
			t.Fatal(err)
		}
		if got := quote["status"]; got != want {
			t.Fatalf("%s status = %v, want %s", id, got, want)
		}
	}
}

func TestRFQDeleteRejectsQuotedDraft(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqDraft})
	repo.Seed(types.EntityVendorQuotation, map[string]any{"id": "quote-1", "rfq_id": "rfq-1", "status": quotationReceived})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	if err := h.beforeRFQDelete(context.Background(), "rfq-1"); err == nil {
		t.Fatal("deleted an RFQ that still has a quotation")
	}
}

func TestQuotationDeleteRejectsAwardedRFQ(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{"id": "rfq-1", "status": rfqAwarded})
	repo.Seed(types.EntityVendorQuotation, map[string]any{"id": "quote-1", "rfq_id": "rfq-1", "status": quotationReceived})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	if err := h.beforeQuotationDelete(context.Background(), "quote-1"); err == nil {
		t.Fatal("deleted a quotation after its RFQ was awarded")
	}
}

func TestPriceQuotationKeepsDistinctProductVariantPairs(t *testing.T) {
	rfq := map[string]any{"items": []map[string]any{
		{"product_id": "p|v", "product_variant_id": "x", "quantity": 2.0},
		{"product_id": "p", "product_variant_id": "v|x", "quantity": 5.0},
	}}
	quote := map[string]any{"items": []map[string]any{
		{"product_id": "p|v", "product_variant_id": "x", "unit_price": 3.0},
		{"product_id": "p", "product_variant_id": "v|x", "unit_price": 7.0},
	}}
	if err := priceQuotation(rfq, quote, 2); err != nil {
		t.Fatal(err)
	}
	if quote["total_amount"] != 41.0 {
		t.Fatalf("quotation total = %v, want 41", quote["total_amount"])
	}
}

func TestPriceQuotationRequiresAwardablePrices(t *testing.T) {
	for _, tc := range []struct {
		name     string
		quantity float64
		price    map[string]any
	}{
		{"missing price", 1, map[string]any{"product_id": "p"}},
		{"null price", 1, map[string]any{"product_id": "p", "unit_price": nil}},
		{"price scale", 1, map[string]any{"product_id": "p", "unit_price": 1.00001}},
		{"price range", 1, map[string]any{"product_id": "p", "unit_price": 1e10}},
		{"order total range", 2, map[string]any{"product_id": "p", "unit_price": 6e9}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rfq := map[string]any{"items": []map[string]any{{"product_id": "p", "quantity": tc.quantity}}}
			quote := map[string]any{"items": []map[string]any{tc.price}}
			if err := priceQuotation(rfq, quote, 2); err == nil {
				t.Fatal("accepted a quotation that cannot become a purchase order")
			}
		})
	}
	rfq := map[string]any{"items": []map[string]any{{"product_id": "p", "quantity": 1.0}}}
	quote := map[string]any{"items": []map[string]any{{"product_id": "p", "unit_price": 0.0}}}
	if err := priceQuotation(rfq, quote, 2); err != nil || quote["total_amount"] != 0.0 {
		t.Fatalf("explicit free quote: total=%v err=%v", quote["total_amount"], err)
	}
}

func TestRFQRejectsUnawardableQuantity(t *testing.T) {
	for _, quantity := range []float64{0.00001, 1e10} {
		data := map[string]any{"items": []map[string]any{{"product_id": "p", "quantity": quantity}}}
		if err := (rfqHooks{}).normalizeRFQLines(context.Background(), data); err == nil {
			t.Fatalf("accepted RFQ quantity %v that cannot fit a purchase order", quantity)
		}
		quote := map[string]any{"items": []map[string]any{{"product_id": "p", "unit_price": 1.0}}}
		if err := priceQuotation(data, quote, 2); err == nil {
			t.Fatalf("priced an RFQ quantity %v that cannot fit a purchase order", quantity)
		}
	}
}

func TestRFQCannotSendUnavailableProducts(t *testing.T) {
	ctx := context.Background()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq", "status": rfqDraft, "items": []rfqLine{{ProductID: "p", Quantity: 1}},
	})
	repo.Seed("Product", map[string]any{"id": "p", "name": "Tea", "is_active": false})
	hooks := rfqHooks{port: crud.NewCRUDPort(repo)}
	if err := hooks.normalizeRFQUpdate(ctx, "rfq", map[string]any{"status": rfqSent}); err == nil {
		t.Fatal("a draft RFQ could be sent after its item became inactive")
	}
	if _, err := repo.Update(ctx, "Product", "p", map[string]any{"is_active": true}); err != nil {
		t.Fatal(err)
	}
	if err := hooks.normalizeRFQUpdate(ctx, "rfq", map[string]any{"status": rfqSent}); err != nil {
		t.Fatalf("an RFQ for an available product could not be sent: %v", err)
	}
}

func TestQuotationUpdateDerivesPriceAndDropsClientTotals(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "status": rfqSent, "currency": "USD",
		"items": []map[string]any{{"product_id": "p-1", "quantity": 2.0}},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "rfq_id": "rfq-1", "status": quotationReceived,
	})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	patch := map[string]any{
		"items":        []map[string]any{{"product_id": "p-1", "unit_price": 4.5}},
		"total_amount": 1.0, "currency": "EUR", "supplier_name": "Spoofed",
	}
	if err := h.normalizeQuotationUpdate(context.Background(), "q-1", patch); err != nil {
		t.Fatal(err)
	}
	if patch["total_amount"] != 9.0 {
		t.Fatalf("total_amount = %v, want 9", patch["total_amount"])
	}
	if _, ok := patch["currency"]; ok {
		t.Fatal("client currency survived normalization")
	}
	if _, ok := patch["supplier_name"]; ok {
		t.Fatal("client supplier name survived normalization")
	}
}

func TestQuotationCreateRejectsMalformedInvitations(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "status": rfqSent, "supplier_ids": "not a list",
	})
	h := rfqHooks{port: crud.NewCRUDPort(repo)}
	if err := h.normalizeQuotationCreate(context.Background(), map[string]any{
		"rfq_id": "rfq-1", "supplier_id": "v-1",
	}); err == nil {
		t.Fatal("malformed supplier invitations were ignored")
	}
}

func TestQuotationLeadTimeRejectsInvalidValues(t *testing.T) {
	// The column holds whole days: 2.5 would fail in Postgres, not here.
	for _, raw := range []any{nil, "unknown", -1, "NaN", "2.5"} {
		if err := normalizeQuotationLeadTime(map[string]any{"lead_time_days": raw}); err == nil {
			t.Errorf("accepted invalid lead time %v", raw)
		}
	}
	data := map[string]any{"lead_time_days": "3"}
	if err := normalizeQuotationLeadTime(data); err != nil || data["lead_time_days"] != 3.0 {
		t.Fatalf("numeric lead time = %v, err = %v", data["lead_time_days"], err)
	}
}
