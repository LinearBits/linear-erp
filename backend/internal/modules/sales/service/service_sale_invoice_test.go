package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestProcessSaleTransaction_PersistsInvoiceWithSaleID verifies B-006: a POS sale
// materializes exactly one Invoice row whose sale_id FK points at the sale. Before
// the create_invoice stage existed, ProcessSaleTransaction generated an
// invoice_number but never inserted an invoices row, leaving invoices.sale_id NULL
// (mirrors the verify query `SELECT count(*) FROM invoices WHERE sale_id IS NOT NULL`).
func TestProcessSaleTransaction_InvoiceOmitsInvalidCustomerID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-cust", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Walk-in Item", "price": 10.0, "sku": "CUST1", "allow_negative_stock": true,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-cust", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-cust", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-cust", "warehouse_id": "wh-cust",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	if _, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: testSaleKey(),
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-cust", Quantity: 1.0, UnitPrice: decimal.NewFromFloat(10.0)},
		},
		Subtotal:      decimal.NewFromFloat(10.0),
		Total:         decimal.NewFromFloat(10.0),
		Currency:      "USD",
		PaymentMethod: "cash",
		WarehouseID:   "wh-cust",
		CustomerID:    "deleted-or-walk-in-placeholder",
		CustomerName:  "Walk-in Customer",
	}); !apperr.IsNotFound(err) {
		t.Fatalf("sale for an unknown customer: err = %v, want not found", err)
	}
	if _, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: "sale-cust-1",
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-cust", Quantity: 1.0, UnitPrice: decimal.NewFromFloat(10.0)},
		},
		Subtotal:      decimal.NewFromFloat(10.0),
		Total:         decimal.NewFromFloat(10.0),
		Currency:      "USD",
		PaymentMethod: "cash",
		WarehouseID:   "wh-cust",
		CustomerName:  "Walk-in Customer",
	}); err != nil {
		t.Fatalf("walk-in sale: %v", err)
	}

	invoices, total, err := repo.List(ctx, "Invoice", map[string]any{"sale_id": saleID("tenant-test", "company-test", "sale-cust-1")}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(invoices) != 1 {
		t.Fatalf("expected 1 invoice, got %d", total)
	}
	if cid, _ := invoices[0]["customer_id"].(string); strings.TrimSpace(cid) != "" {
		t.Fatalf("invoice customer_id = %q, want empty for unknown customer", cid)
	}
	if name, _ := invoices[0]["customer_name"].(string); name != "Walk-in Customer" {
		t.Fatalf("invoice customer_name = %q", name)
	}
}

func TestProcessSaleTransaction_PersistsInvoiceWithSaleID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Customer", map[string]any{"id": "cust-inv", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Invoice Customer"})
	repo.Seed("Product", map[string]any{
		"id": "prod-inv", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Invoiced Item", "price": 25.0, "sku": "INV1", "allow_negative_stock": true, "tax_rate": 10.0,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-inv", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-inv", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-inv", "warehouse_id": "wh-inv",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	resp, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: "sale-inv-1",
		CustomerID:     "cust-inv",
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-inv", Quantity: 2.0, UnitPrice: decimal.NewFromFloat(25.0)},
		},
		Subtotal:      decimal.NewFromFloat(50.0),
		Tax:           decimal.NewFromFloat(5.0),
		Discount:      decimal.NewFromFloat(0.0),
		Total:         decimal.NewFromFloat(55.0),
		Currency:      "USD",
		PaymentMethod: "cash",
		WarehouseID:   "wh-inv",
	})
	if err != nil {
		t.Fatalf("ProcessSaleTransaction failed: %v", err)
	}

	// Invoice must be linked to the sale via sale_id.
	invoices, total, err := repo.List(ctx, "Invoice", map[string]any{"sale_id": saleID("tenant-test", "company-test", "sale-inv-1")}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(invoices) != 1 {
		t.Fatalf("expected exactly 1 invoice with sale_id=sale-inv-1, got %d (total %d)", len(invoices), total)
	}

	inv := invoices[0]
	if got, _ := inv["sale_id"].(string); got != resp.SaleID {
		t.Fatalf("invoice sale_id = %q, want %q", got, resp.SaleID)
	}
	if got, _ := inv["invoice_number"].(string); got != resp.InvoiceNumber {
		t.Fatalf("invoice invoice_number = %q, want %q (sale response number)", got, resp.InvoiceNumber)
	}
	if got, _ := inv["total"].(float64); got != 55.0 {
		t.Fatalf("invoice total = %v, want 55", got)
	}
	if got, _ := inv["tax"].(float64); got != 5.0 {
		t.Fatalf("invoice tax = %v, want 5", got)
	}
	if got, _ := inv["currency"].(string); got != "USD" {
		t.Fatalf("invoice currency = %q, want USD", got)
	}
	createdAt := conv.ToTime(inv["created_at"])
	for _, field := range []string{"invoice_date", "issued_at", "paid_at"} {
		if got := conv.ToTime(inv[field]); createdAt.IsZero() || !got.Equal(createdAt) {
			t.Fatalf("invoice %s = %v, want sale creation date %v", field, got, createdAt)
		}
	}
	if sid, ok := inv["supplier_id"].(string); ok && strings.TrimSpace(sid) != "" {
		t.Fatalf("POS sales invoice supplier_id = %q, want omitted/null", sid)
	}
}

// TestProcessSaleTransaction_InvoiceCarriesTaxBreakdown: the sale's invoice
// stores the booked tax per component under raw_payload "tax_breakdown" (here
// a product's own 8.25% rate, which no rule levies).
func TestProcessSaleTransaction_InvoiceCarriesTaxBreakdown(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestSession(repo, "tenant-test", "company-test")
	repo.Seed("Product", map[string]any{
		"id": "prod-tb", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Taxed Item", "price": 100.0, "sku": "TB1", "allow_negative_stock": true, "tax_rate": 8.25,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-tb", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Main", "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-tb", "tenant_id": "tenant-test", "company_id": "company-test",
		"product_id": "prod-tb", "warehouse_id": "wh-tb",
		"quantity_on_hand": 100.0, "quantity_available": 100.0,
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: func() pluginkit.ServiceRegistry {
			r := salesTestRegistry(crud.NewCRUDPort(repo))
			return r
		}(),
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}), newMockSaleStore(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "user-test", Role: "admin",
	})

	registerSaleTaxCaps(svc, crud.NewCRUDPort(repo))
	if _, err := svc.ProcessSaleTransaction(ctx, types.ProcessSaleRequest{
		SessionID:      testSessionID,
		IdempotencyKey: "sale-tb-1",
		Items: []types.ProcessSaleItem{
			{ProductID: "prod-tb", Quantity: 1.0, UnitPrice: decimal.NewFromFloat(100.0)},
		},
		Subtotal:      decimal.NewFromFloat(100.0),
		Tax:           decimal.NewFromFloat(8.25),
		Discount:      decimal.NewFromFloat(0.0),
		Total:         decimal.NewFromFloat(108.25),
		Currency:      "USD",
		PaymentMethod: "cash",
		WarehouseID:   "wh-tb",
	}); err != nil {
		t.Fatalf("ProcessSaleTransaction failed: %v", err)
	}

	invoices, total, err := repo.List(ctx, "Invoice", map[string]any{"sale_id": saleID("tenant-test", "company-test", "sale-tb-1")}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(invoices) != 1 {
		t.Fatalf("expected exactly 1 invoice, got %d (total %d)", len(invoices), total)
	}

	if _, exists := invoices[0]["tax_breakdown"]; exists {
		t.Fatal("virtual tax_breakdown must not be sent as an invoice table column")
	}
	rawPayload, ok := invoices[0]["raw_payload"].(map[string]any)
	if !ok {
		t.Fatalf("invoice raw_payload is not an object: %#v", invoices[0]["raw_payload"])
	}
	raw, ok := rawPayload["tax_breakdown"]
	if !ok || raw == nil {
		t.Fatalf("invoice raw_payload missing tax_breakdown; got %#v", rawPayload)
	}
	// Re-marshal the stored value and decode into the canonical type to assert it
	// holds the per-component rate/amount, not just the single Tax float.
	encoded, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var items []plugincaps.TaxBreakdownItem
	if err := json.Unmarshal(encoded, &items); err != nil {
		t.Fatalf("tax_breakdown not a []TaxBreakdownItem: %v (%s)", err, encoded)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 tax breakdown item, got %d", len(items))
	}
	if items[0].Rate != 8.25 {
		t.Fatalf("breakdown rate = %v, want 8.25", items[0].Rate)
	}
	if items[0].Amount != 8.25 {
		t.Fatalf("breakdown amount = %v, want 8.25", items[0].Amount)
	}
}
