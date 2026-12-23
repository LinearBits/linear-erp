package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type zeroPurchaseOrderTax struct{ plugincaps.TaxCalculationPort }

func (zeroPurchaseOrderTax) PastLineTaxes(_ context.Context, _ []plugincaps.LineTaxInput, _, _ time.Time) ([]plugincaps.PastLineTaxes, error) {
	return nil, nil
}

func (zeroPurchaseOrderTax) LineTaxes(_ context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	return make([]plugincaps.LineTax, len(lines)), nil
}

func newAwardRFQService(t *testing.T, repo *testutil.MockEntityRepository) *DomainService {
	return newAwardRFQServiceWithPort(t, repo, crud.NewCRUDPort(repo))
}

func newAwardRFQServiceWithPort(t *testing.T, repo *testutil.MockEntityRepository, port plugincaps.CRUDPort) *DomainService {
	t.Helper()
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, allowAll{})
	registry.Register(plugincaps.CapTaxCalculation, zeroPurchaseOrderTax{})
	registry.Register(plugincaps.CapCatalogLookup, plugincaps.CatalogLookupPort(stubPOCatalog{}))
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     port,
		Registry: registry,
		TxMgr:    testutil.NoOpTxManager{},
	})
	rfqs := crud.NewCompositeServiceFromDeps(crud.EntityConfigFor(types.EntityRFQ, "purchasing"), deps)
	orders := newServiceWithNumber(deps, func(context.Context, string, string) (string, error) { return "PO-TEST", nil })
	return NewDomain(deps, nil, orders, rfqs)
}

type countingOrderLineListPort struct {
	plugincaps.CRUDPort
	lists int
}

func (p *countingOrderLineListPort) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	if entity == types.EntityPurchaseOrderItem {
		p.lists++
	}
	return p.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

func TestAwardRFQRefreshesOrderTotalsOnce(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	repo.Seed("Product", map[string]any{"id": "p-0"}, map[string]any{"id": "p-1"}, map[string]any{"id": "p-2"})
	items := make([]any, 3)
	prices := make([]any, 3)
	for i := range items {
		id := fmt.Sprintf("p-%d", i)
		items[i] = map[string]any{"product_id": id, "quantity": 1.0}
		prices[i] = map[string]any{"product_id": id, "unit_price": 2.0}
	}
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
		"rfq_number": "RFQ-1", "currency": "USD", "items": items,
		"raw_payload": map[string]any{"source": "test-fixture"},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
		"supplier_id": "v-1", "status": quotationReceived, "currency": "USD",
		"total_amount": 6.0, "items": prices,
	})
	port := &countingOrderLineListPort{CRUDPort: crud.NewCRUDPort(repo)}
	svc := newAwardRFQServiceWithPort(t, repo, port)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	result, err := svc.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	order, err := port.Get(ctx, types.EntityPurchaseOrder, result.PurchaseOrderID)
	if err != nil || conv.ToFloat64(order["total"]) != 6 {
		t.Fatalf("order total = %v, err = %v", order["total"], err)
	}
	record, err := port.Get(ctx, types.EntityRFQ, "rfq-1")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := record["raw_payload"].(map[string]any)
	ref, _ := payload["awarded_purchase_order"].(map[string]any)
	if ref["purchase_order_id"] != result.PurchaseOrderID || payload["source"] != "test-fixture" {
		t.Fatalf("RFQ award reference or existing metadata missing: %v", payload)
	}
	if port.lists != 1 {
		t.Fatalf("purchase order line scans = %d, want 1", port.lists)
	}
}

type receivedQuotationsFirstPort struct{ plugincaps.CRUDPort }

func (p receivedQuotationsFirstPort) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity != types.EntityVendorQuotation {
		return p.CRUDPort.List(ctx, entity, filters, limit, offset)
	}
	rows, _, err := p.CRUDPort.List(ctx, entity, filters, 1000, 0)
	if err != nil {
		return nil, 0, err
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return conv.AsString(rows[i]["status"]) == quotationReceived && conv.AsString(rows[j]["status"]) != quotationReceived
	})
	if int(offset) >= len(rows) {
		return nil, int64(len(rows)), nil
	}
	end := int(offset + limit)
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end], int64(len(rows)), nil
}

func TestAwardRFQ_RefusesUnquotedRFQLine(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
		"rfq_number": "RFQ-1", "title": "Stock", "currency": "USD",
		"items": []any{
			map[string]any{"product_id": "p-1", "description": "Flour", "quantity": 10.0},
			map[string]any{"product_id": "p-2", "description": "Sugar", "quantity": 5.0},
		},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
		"supplier_id": "v-1", "status": quotationReceived, "currency": "USD",
		"items": []any{
			map[string]any{"product_id": "p-1", "unit_price": 3.5},
		},
	})
	svc := newAwardRFQService(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	_, err := svc.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err == nil || !strings.Contains(err.Error(), "Sugar") {
		t.Fatalf("err = %v, want validation naming Sugar", err)
	}
	orders, _, listErr := crud.NewCRUDPort(repo).List(ctx, types.EntityPurchaseOrder, map[string]any{}, 10, 0)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(orders) != 0 {
		t.Fatalf("raised a purchase order: %v", orders)
	}
}

func TestSetRFQQuotationStatusesUpdatesEveryPage(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for i := 0; i < 205; i++ {
		repo.Seed(types.EntityVendorQuotation, map[string]any{
			"id": fmt.Sprintf("quote-%03d", i), "rfq_id": "rfq-1", "status": quotationReceived,
		})
	}
	port := receivedQuotationsFirstPort{CRUDPort: crud.NewCRUDPort(repo)}
	if err := setRFQQuotationStatuses(context.Background(), port, "rfq-1", "quote-204"); err != nil {
		t.Fatal(err)
	}
	quotes, _, err := port.List(context.Background(), types.EntityVendorQuotation, map[string]any{"rfq_id": "rfq-1"}, 205, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 205 {
		t.Fatalf("quotations = %d, want 205", len(quotes))
	}
	for _, quote := range quotes {
		want := quotationRejected
		if quote["id"] == "quote-204" {
			want = quotationAwarded
		}
		if quote["status"] != want {
			t.Fatalf("quotation %v status = %v, want %s", quote["id"], quote["status"], want)
		}
	}
}

func TestAwardRFQCreatesPricedOrderAndResolvesQuotations(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	repo.Seed("Product",
		map[string]any{"id": "p-1", "tenant_id": "t1", "company_id": "c1", "name": "Kettle"},
		map[string]any{"id": "p-2", "tenant_id": "t1", "company_id": "c1", "name": "Mug"})
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
		"rfq_number": "RFQ-1", "currency": "USD",
		"items": []any{
			map[string]any{"product_id": "p-1", "quantity": 2.0},
			map[string]any{"product_id": "p-2", "quantity": 3.0},
		},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
		"supplier_id": "v-1", "status": quotationReceived, "currency": "USD", "total_amount": 41.0,
		"items": []any{
			map[string]any{"product_id": "p-2", "unit_price": 7.0},
			map[string]any{"product_id": "p-1", "unit_price": 10.0},
		},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-2", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
		"supplier_id": "v-2", "status": quotationReceived, "currency": "USD", "total_amount": 50.0,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	result, err := newAwardRFQService(t, repo).AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.OrderNumber != "PO-TEST" {
		t.Fatalf("order number = %q", result.OrderNumber)
	}
	port := crud.NewCRUDPort(repo)
	order, err := port.Get(ctx, types.EntityPurchaseOrder, result.PurchaseOrderID)
	if err != nil {
		t.Fatal(err)
	}
	if order["supplier_id"] != "v-1" || conv.ToFloat64(order["total"]) != 41 || conv.AsString(order["issued_at"]) == "" {
		t.Fatalf("purchase order = %+v", order)
	}
	items, _, err := port.List(ctx, types.EntityPurchaseOrderItem, map[string]any{"purchase_order_id": result.PurchaseOrderID}, 10, 0)
	if err != nil || len(items) != 2 {
		t.Fatalf("purchase order items = %+v, err=%v", items, err)
	}
	prices := map[string]float64{"p-1": 10, "p-2": 7}
	for _, item := range items {
		productID := conv.AsString(item["product_id"])
		if conv.ToFloat64(item["unit_price"]) != prices[productID] {
			t.Fatalf("purchase order item = %+v", item)
		}
		if productID == "p-1" && item["description"] != "Kettle" {
			t.Fatalf("line description = %v, want the product name", item["description"])
		}
		delete(prices, productID)
	}
	if len(prices) != 0 {
		t.Fatalf("missing priced lines: %v", prices)
	}
	rfq, err := port.Get(ctx, types.EntityRFQ, "rfq-1")
	if err != nil || rfq["status"] != rfqAwarded {
		t.Fatalf("RFQ status = %v, err=%v", rfq["status"], err)
	}
	for id, want := range map[string]string{"q-1": quotationAwarded, "q-2": quotationRejected} {
		quote, err := port.Get(ctx, types.EntityVendorQuotation, id)
		if err != nil || quote["status"] != want {
			t.Fatalf("quotation %s status = %v, err=%v", id, quote["status"], err)
		}
	}
}

func TestAwardRFQ_RejectsStaleQuotation(t *testing.T) {
	baseLine := map[string]any{"product_id": "p-1", "unit_price": 10.0}
	for _, tc := range []struct {
		name     string
		currency string
		quantity float64
		items    []any
	}{
		{name: "currency changed", currency: "EUR", quantity: 1, items: []any{baseLine}},
		{name: "extra product", currency: "USD", quantity: 1, items: []any{baseLine, map[string]any{"product_id": "p-2", "unit_price": 2.0}}},
		{name: "duplicate product", currency: "USD", quantity: 1, items: []any{baseLine, baseLine}},
		{name: "quantity changed", currency: "USD", quantity: 2, items: []any{baseLine}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
			repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
			repo.Seed(types.EntityRFQ, map[string]any{
				"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
				"currency": "USD", "items": []any{map[string]any{"product_id": "p-1", "quantity": tc.quantity}},
			})
			repo.Seed(types.EntityVendorQuotation, map[string]any{
				"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
				"supplier_id": "v-1", "status": quotationReceived, "currency": tc.currency, "total_amount": 10.0, "items": tc.items,
			})
			svc := newAwardRFQService(t, repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			if _, err := svc.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"}); err == nil {
				t.Fatal("awarded a quotation that no longer matches the RFQ")
			}
			orders, _, err := crud.NewCRUDPort(repo).List(ctx, types.EntityPurchaseOrder, map[string]any{}, 1, 0)
			if err != nil || len(orders) != 0 {
				t.Fatalf("purchase orders = %v (%v), want none", orders, err)
			}
		})
	}
}

func TestAwardRFQRejectsSupplierNoLongerEligible(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      string
		supplierIDs []string
		want        string
	}{
		{name: "inactive vendor", status: "inactive", want: "not active"},
		{name: "supplier removed from RFQ", status: "active", supplierIDs: []string{"v-2"}, want: "not invited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
			repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": tc.status})
			repo.Seed(types.EntityRFQ, map[string]any{
				"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent,
				"currency": "USD", "supplier_ids": append([]string{}, tc.supplierIDs...),
				"items": []any{map[string]any{"product_id": "p-1", "quantity": 1.0}},
			})
			repo.Seed(types.EntityVendorQuotation, map[string]any{
				"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1",
				"supplier_id": "v-1", "status": quotationReceived, "currency": "USD",
				"total_amount": 10.0,
				"items":        []any{map[string]any{"product_id": "p-1", "unit_price": 10.0}},
			})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			if _, err := newAwardRFQService(t, repo).AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("award error = %v, want %q", err, tc.want)
			}
			port := crud.NewCRUDPort(repo)
			orders, _, err := port.List(ctx, types.EntityPurchaseOrder, map[string]any{}, 1, 0)
			if err != nil || len(orders) != 0 {
				t.Fatalf("purchase orders = %v (%v), want none", orders, err)
			}
			rfq, err := port.Get(ctx, types.EntityRFQ, "rfq-1")
			if err != nil || rfq["status"] != rfqSent {
				t.Fatalf("RFQ status = %v (%v), want sent", rfq["status"], err)
			}
		})
	}
}

func TestValidateAndOrderQuotation(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	rfq := map[string]any{
		"currency": "USD", "items": []any{
			map[string]any{"product_id": "p-1", "quantity": 2.0},
			map[string]any{"product_id": "p-2", "quantity": 3.0},
		},
	}
	quote := map[string]any{
		"currency": "USD", "total_amount": 41.0, "items": []any{
			map[string]any{"product_id": "p-2", "unit_price": 7.0},
			map[string]any{"product_id": "p-1", "unit_price": 10.0},
		},
	}
	lines, err := validateAndOrderQuotation(ctx, crud.NewCRUDPort(repo), rfq, quote)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].ProductID != "p-1" || lines[0].UnitPrice != 10 || lines[1].ProductID != "p-2" || lines[1].UnitPrice != 7 {
		t.Fatalf("ordered quotation = %+v", lines)
	}
}

// An RFQ that names no currency was quoted in the company's: the order its
// award raises is in it too, not in the supplier's own currency.
func TestAwardRFQWithoutACurrencyOrdersInTheCompanyCurrency(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "p-0"})
	repo.Seed(types.EntityRFQ, map[string]any{
		"id": "rfq-1", "tenant_id": "t1", "company_id": "c1", "status": rfqSent, "rfq_number": "RFQ-1",
		"items": []any{map[string]any{"product_id": "p-0", "quantity": 1.0}},
	})
	repo.Seed(types.EntityVendorQuotation, map[string]any{
		"id": "q-1", "tenant_id": "t1", "company_id": "c1", "rfq_id": "rfq-1", "supplier_id": "v-1",
		"status": quotationReceived, "total_amount": 50000.0,
		"items": []any{map[string]any{"product_id": "p-0", "unit_price": 50000.0}},
	})
	port := crud.NewCRUDPort(repo)
	svc := newAwardRFQServiceWithPort(t, repo, port)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	result, err := svc.AwardRFQ(ctx, AwardRFQRequest{RFQID: "rfq-1", QuotationID: "q-1"})
	if err != nil {
		t.Fatal(err)
	}
	order, err := port.Get(ctx, types.EntityPurchaseOrder, result.PurchaseOrderID)
	if err != nil || order["currency"] != "EGP" {
		t.Fatalf("order currency = %v, err = %v, want the company's EGP", order["currency"], err)
	}
}

// A new RFQ without a currency is quoted in the company's; a bad code is refused.
func TestRFQCurrencyDefaultsToTheCompanyCurrency(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	port := crud.NewCRUDPort(repo)
	for raw, want := range map[any]string{nil: "EGP", "": "EGP", " usd ": "USD"} {
		if got, err := rfqCurrency(ctx, port, "c1", raw); err != nil || got != want {
			t.Errorf("rfqCurrency(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := rfqCurrency(ctx, port, "c1", "dollars"); err == nil {
		t.Error("a currency that is not a three-letter code was accepted")
	}
}
