package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Awarding writes the RFQ and its quotations through the raw port; the RFQ's
// move is published as rfq.awarded (its status event, marked as the record
// change, naming the order it raised) and each quotation's move as
// entity.status_changed.
func TestAwardRFQ_PublishesRecordChanges(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"}, map[string]any{"id": "v-2", "name": "Nile", "status": "active"})
	repo.Seed("Product", map[string]any{"id": "p-1"})
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
		"rfq_number": "RFQ-1", "title": "Stock", "currency": "USD",
		"items": []any{map[string]any{"product_id": "p-1", "quantity": 1.0}},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1", "supplier_id": "v-1",
		"status": quotationReceived, "currency": "USD", "total_amount": 2.0,
		"items": []any{map[string]any{"product_id": "p-1", "unit_price": 2.0}},
	}, map[string]any{
		"id": "q-2", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1", "supplier_id": "v-2",
		"status": quotationReceived, "currency": "USD", "total_amount": 3.0,
		"items": []any{map[string]any{"product_id": "p-1", "unit_price": 3.0}},
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, allowAll{})
	registry.Register(plugincaps.CapTaxCalculation, zeroPurchaseOrderTax{})
	registry.Register(plugincaps.CapCatalogLookup, plugincaps.CatalogLookupPort(stubPOCatalog{}))
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testutil.NoOpTxManager{}})
	rfqs, quotations := NewRFQServices(deps)
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.Register(types.EntityRFQ, rfqs)
	crud.Register(types.EntityVendorQuotation, quotations)
	orders := newServiceWithNumber(deps, func(context.Context, string, string) (string, error) { return "PO-TEST", nil })
	svc := NewDomain(deps, nil, orders, rfqs)

	var awarded, moved []events.Event
	deps.EventBus.Subscribe(events.RFQAwarded, "rfq-awarded-test", func(_ context.Context, e events.Event) error {
		awarded = append(awarded, e)
		return nil
	})
	deps.EventBus.Subscribe(events.EntityStatusChanged, "rfq-moves-test", func(_ context.Context, e events.Event) error {
		moved = append(moved, e)
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	result, err := svc.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}

	if len(awarded) != 1 {
		t.Fatalf("rfq.awarded events = %d, want 1", len(awarded))
	}
	payload := awarded[0].Payload
	if awarded[0].EntityID != "rfq-1" || payload["entity_type"] != types.EntityRFQ || payload["rfq_number"] != "RFQ-1" ||
		payload[events.PayloadRecordChange] != events.RecordUpdated || payload[events.PayloadOldStatus] != rfqSent || payload[events.PayloadNewStatus] != rfqAwarded ||
		payload["purchase_order_id"] != result.PurchaseOrderID || payload["quotation_id"] != "q-1" || payload["supplier_id"] != "v-1" {
		t.Fatalf("rfq.awarded = %s %v", awarded[0].EntityID, payload)
	}
	statuses := map[string]string{}
	for _, e := range moved {
		if e.Payload["entity_type"] != types.EntityVendorQuotation {
			t.Fatalf("unexpected status change of %v: the RFQ's own move is rfq.awarded", e.Payload["entity_type"])
		}
		statuses[e.EntityID], _ = e.Payload[events.PayloadNewStatus].(string)
	}
	if len(statuses) != 2 || statuses["q-1"] != quotationAwarded || statuses["q-2"] != quotationRejected {
		t.Fatalf("quotation moves = %v, want q-1 awarded and q-2 rejected", statuses)
	}
}
