package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type recordingInvoiceCreator struct {
	got   map[string]any
	err   error
	calls int
}

func (r *recordingInvoiceCreator) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	r.calls++
	r.got = data
	if r.err != nil {
		return nil, r.err
	}
	return map[string]any{"id": "inv-new", "invoice_number": "INV-00000042", "status": "sent"}, nil
}

func invoiceOrderFixture(t *testing.T) (*DefaultService, *testutil.MockEntityRepository, *recordingInvoiceCreator, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SalesOrder", map[string]any{
		"id": "so-1", "tenant_id": "t1", "company_id": "c1", "status": "confirmed",
		"order_number": "SO-00000007", "customer_id": "cust-1", "customer_name": "Ada",
		"currency": "EUR", "discount_amount": 12.5, "notes": "deliver Friday",
		"items": []any{
			map[string]any{
				"product_id": "p1", "product_variant_id": "v1", "product_name": "Bolt",
				"quantity": 2.0, "unit_price": 10.0, "discount": 1.0, "discount_type": "fixed",
				"subtotal": 19.0, "tax_amount": 1.0,
			},
		},
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-1", "tenant_id": "t1", "company_id": "c1", "is_active": true, "name": "Main",
	})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "track_inventory": true})
	port := crud.NewCRUDPort(repo)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     port,
		Registry: salesTestRegistry(port),
		EventBus: events.NewBus(),
		TxMgr:    &stubTxManager{},
	}), newMockSaleStore(repo))
	creator := &recordingInvoiceCreator{}
	svc.orderInvoiceCreator = creator
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	return svc, repo, creator, ctx
}

func TestInvoiceSalesOrderCopiesDiscountAndIssues(t *testing.T) {
	svc, _, creator, ctx := invoiceOrderFixture(t)
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.InvoiceID != "inv-new" || out.InvoiceNumber != "INV-00000042" || out.OrderNumber != "SO-00000007" {
		t.Fatalf("result = %+v", out)
	}
	if creator.calls != 1 {
		t.Fatalf("creates = %d, want 1", creator.calls)
	}
	got := creator.got
	if got["status"] != "sent" || got["invoice_type"] != "sales" || got["sales_order_id"] != "so-1" {
		t.Fatalf("header = %+v", got)
	}
	if got["discount"] != 12.5 || got["currency"] != "EUR" || got["warehouse_id"] != "wh-1" {
		t.Fatalf("discount/currency/warehouse = %v/%v/%v", got["discount"], got["currency"], got["warehouse_id"])
	}
	if _, priced := got["subtotal"]; priced {
		t.Fatal("client totals must not be copied")
	}
	lines := got["items"].([]map[string]any)
	if lines[0]["variant_id"] != "v1" || lines[0]["product_variant_id"] != nil || lines[0]["warehouse_id"] != "wh-1" {
		t.Fatalf("line = %+v", lines[0])
	}
	if lines[0]["discount"] != 1.0 || lines[0]["subtotal"] != nil {
		t.Fatalf("line prices = %+v", lines[0])
	}
}

func TestInvoiceSalesOrderRequiresWarehouseWhenSeveral(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("Warehouse", map[string]any{
		"id": "wh-2", "tenant_id": "t1", "company_id": "c1", "is_active": true, "name": "Dock",
	})
	_, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("err = %v, want a warehouse choice", err)
	}
	if creator.calls != 0 {
		t.Fatal("created an invoice without a warehouse")
	}
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1", WarehouseID: "wh-2"})
	if err != nil {
		t.Fatal(err)
	}
	if out.InvoiceID != "inv-new" || creator.got["warehouse_id"] != "wh-2" {
		t.Fatalf("warehouse = %v result = %+v", creator.got["warehouse_id"], out)
	}
}

func TestInvoiceSalesOrderSkipsWarehouseForNonStockProducts(t *testing.T) {
	for name, product := range map[string]map[string]any{
		"service":   {"product_type": "service", "track_inventory": true},
		"digital":   {"product_type": "digital", "track_inventory": true},
		"untracked": {"product_type": "standard", "track_inventory": false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, creator, ctx := invoiceOrderFixture(t)
			if _, err := svc.Repo().Update(ctx, "Product", "p1", product); err != nil {
				t.Fatal(err)
			}
			repo.Seed("Warehouse", map[string]any{
				"id": "wh-2", "tenant_id": "t1", "company_id": "c1", "is_active": true, "name": "Dock",
			})
			if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
				t.Fatal(err)
			}
			lines := creator.got["items"].([]map[string]any)
			if creator.got["warehouse_id"] != nil || lines[0]["warehouse_id"] != nil || lines[0]["product_id"] != "p1" {
				t.Fatalf("invoice should keep the catalog product without a warehouse: %+v", creator.got)
			}
		})
	}
}

func TestInvoiceSalesOrderRefusesASecondOpenInvoice(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("Invoice", map[string]any{
		"id": "inv-draft", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"status": "draft", "invoice_type": "sales",
	})
	_, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err == nil || !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want a conflict for the draft", err)
	}
	if creator.calls != 0 {
		t.Fatal("created a second invoice")
	}
}

func TestInvoiceSalesOrderReturnsTheIssuedInvoice(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("Invoice", map[string]any{
		"id": "inv-old", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"status": "sent", "invoice_type": "sales", "invoice_number": "INV-00000001",
		"items": []any{map[string]any{"product_id": "p1", "product_variant_id": "v1", "quantity": 2.0, "unit_price": 10.0, "discount": 1.0, "discount_type": "fixed"}},
	})
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.InvoiceID != "inv-old" || out.InvoiceNumber != "INV-00000001" || creator.calls != 0 {
		t.Fatalf("result = %+v calls = %d", out, creator.calls)
	}
	order, err := repo.Get(ctx, "SalesOrder", "so-1")
	if err != nil {
		t.Fatal(err)
	}
	if conv.AsString(order["status"]) != "invoiced" {
		t.Fatalf("status = %v, want invoiced", order["status"])
	}
	again, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil || again.InvoiceID != "inv-old" || creator.calls != 0 {
		t.Fatalf("again = %+v err = %v calls = %d", again, err, creator.calls)
	}
}

func TestInvoiceSalesOrderFindsIssuedInvoiceAfterVoidedPage(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	for i := 0; i < 200; i++ {
		repo.Seed("Invoice", map[string]any{
			"id": fmt.Sprintf("a-void-%03d", i), "tenant_id": "t1", "company_id": "c1",
			"sales_order_id": "so-1", "status": "voided", "invoice_type": "sales",
		})
	}
	repo.Seed("Invoice", map[string]any{
		"id": "z-issued", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"status": "sent", "invoice_type": "sales", "invoice_number": "INV-00000201",
		"items": []any{map[string]any{"product_id": "p1", "product_variant_id": "v1", "quantity": 2.0, "unit_price": 10.0, "discount": 1.0, "discount_type": "fixed"}},
	})
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.InvoiceID != "z-issued" || creator.calls != 0 {
		t.Fatalf("result = %+v calls = %d", out, creator.calls)
	}
}

func TestInvoiceSalesOrderRejectsInvalidStoredDiscount(t *testing.T) {
	for _, tc := range []struct {
		name  string
		patch map[string]any
	}{
		{name: "header", patch: map[string]any{"discount_amount": "not-a-number"}},
		{name: "line", patch: map[string]any{"items": []any{map[string]any{
			"product_id": "p1", "quantity": 2, "unit_price": 10, "discount": "not-a-number",
		}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, creator, ctx := invoiceOrderFixture(t)
			if _, err := repo.Update(ctx, "SalesOrder", "so-1", tc.patch); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); !apperr.IsBadRequest(err) {
				t.Fatalf("err = %v, want invalid discount", err)
			}
			if creator.calls != 0 {
				t.Fatal("created an invoice with an invalid stored discount")
			}
		})
	}
}

func TestInvoiceSalesOrderRefusesAPendingOrder(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	if _, err := repo.Update(ctx, "SalesOrder", "so-1", map[string]any{"status": "pending"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err == nil || !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want a conflict", err)
	}
	if creator.calls != 0 {
		t.Fatal("invoiced a pending order")
	}
}

func TestInvoiceSalesOrderAllowsAVoidedPredecessor(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("Invoice", map[string]any{
		"id": "inv-void", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"status": "voided", "invoice_type": "sales", "invoice_number": "INV-00000001",
	})
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.InvoiceID != "inv-new" || creator.calls != 1 {
		t.Fatalf("result = %+v calls = %d", out, creator.calls)
	}
}

func TestInvoiceSalesOrderPaymentTerms(t *testing.T) {
	// No terms anywhere: Net 30, as the settings page and the invoice form
	// show (it used to be left empty, so the invoice fell due the day it was
	// issued).
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["payment_terms"] != "net_30" {
		t.Fatalf("payment_terms = %v, want net_30", creator.got["payment_terms"])
	}
	// The company's sales default, then the customer's terms, win in that order.
	svc, repo, creator, ctx = invoiceOrderFixture(t)
	repo.Seed("SystemSetting", map[string]any{"id": "set-1", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net_15"`})
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["payment_terms"] != "net_15" {
		t.Fatalf("company default: payment_terms = %v", creator.got["payment_terms"])
	}
	svc, repo, creator, ctx = invoiceOrderFixture(t)
	repo.Seed("SystemSetting", map[string]any{"id": "set-1", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net_15"`})
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "payment_terms": "net_60"})
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["payment_terms"] != "net_60" {
		t.Fatalf("customer terms: payment_terms = %v", creator.got["payment_terms"])
	}
}

func TestInvoiceSalesOrder_StartsAsDraftWhenTheCompanySaysSo(t *testing.T) {
	svc, _, creator, ctx := invoiceOrderFixture(t)
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["status"] != "sent" {
		t.Fatalf("default status = %v, want sent", creator.got["status"])
	}
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("SystemSetting", map[string]any{"id": "set-2", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "order_invoice_status", "setting_value": `"draft"`})
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["status"] != "draft" {
		t.Fatalf("status = %v, want draft", creator.got["status"])
	}
}

func TestInvoiceSalesOrder_ShipsFromTheDefaultWarehouse(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	repo.Seed("Warehouse", map[string]any{"id": "6f1c2c0e-8a39-4a4f-9d38-0d1d0d7a3c11", "tenant_id": "t1", "company_id": "c1", "is_active": true, "name": "Back"})
	// Two warehouses and no default: the user must choose.
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err == nil {
		t.Fatalf("no default: err = %v, want a validation error", err)
	}
	repo.Seed("SystemSetting", map[string]any{"id": "set-3", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "default_warehouse_id", "setting_value": `"6f1c2c0e-8a39-4a4f-9d38-0d1d0d7a3c11"`})
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	if creator.got["warehouse_id"] != "6f1c2c0e-8a39-4a4f-9d38-0d1d0d7a3c11" {
		t.Fatalf("warehouse_id = %v, want the default wh-2", creator.got["warehouse_id"])
	}
}

// An order is invoiced in parts: each invoice bills what was asked within
// what is open, its fixed line discount and the order discount prorated, and
// the invoice that bills the last of it carries the rest of the order
// discount.
func TestInvoiceSalesOrderInParts(t *testing.T) {
	svc, repo, creator, ctx := invoiceOrderFixture(t)
	if _, err := repo.Update(ctx, "SalesOrder", "so-1", map[string]any{"items": []any{map[string]any{
		"product_id": "p1", "product_variant_id": "v1", "product_name": "Bolt",
		"quantity": 4.0, "unit_price": 10.0, "discount": 2.0, "discount_type": "fixed",
	}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1", Lines: []InvoiceSalesOrderLine{{Line: 0, Quantity: 5}}}); !apperr.IsBadRequest(err) {
		t.Fatalf("5 of 4: err = %v, want refused", err)
	}
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1", Lines: []InvoiceSalesOrderLine{{Line: 0, Quantity: 1}}}); err != nil {
		t.Fatal(err)
	}
	line := creator.got["items"].([]map[string]any)[0]
	// Order net 38; 1 unit nets 9.5, so a quarter of the 12.5 order discount.
	if line["quantity"] != 1.0 || line["discount"] != 0.5 || line["sales_order_line"] != 0 || creator.got["discount"] != 3.13 {
		t.Fatalf("first part = %+v discount %v", line, creator.got["discount"])
	}
	repo.Seed("Invoice", map[string]any{
		"id": "inv-part", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1", "status": "sent",
		"invoice_type": "sales", "invoice_number": "INV-1", "discount": 3.13, "issued_at": "2026-12-01T00:00:00Z",
		"items": []any{map[string]any{"product_id": "p1", "product_variant_id": "v1", "quantity": 1.0, "unit_price": 10.0, "discount": 0.5, "sales_order_line": 0}},
	})
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"}); err != nil {
		t.Fatal(err)
	}
	line = creator.got["items"].([]map[string]any)[0]
	if line["quantity"] != 3.0 || line["discount"] != 1.5 || creator.got["discount"] != 9.37 {
		t.Fatalf("the rest = %+v discount %v, want 3 units and the rest of the order discount", line, creator.got["discount"])
	}
	repo.Seed("Invoice", map[string]any{
		"id": "inv-rest", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1", "status": "sent",
		"invoice_type": "sales", "invoice_number": "INV-2", "discount": 9.37, "issued_at": "2026-12-02T00:00:00Z",
		"items": []any{map[string]any{"product_id": "p1", "product_variant_id": "v1", "quantity": 3.0, "unit_price": 10.0, "discount": 1.5, "sales_order_line": 0}},
	})
	if _, err := repo.Update(ctx, "SalesOrder", "so-1", map[string]any{"status": "invoiced"}); err != nil {
		t.Fatal(err)
	}
	calls := creator.calls
	out, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1"})
	if err != nil || out.InvoiceID != "inv-rest" || creator.calls != calls {
		t.Fatalf("fully invoiced: %+v %v, want its latest invoice", out, err)
	}
	if _, err := svc.InvoiceSalesOrder(ctx, InvoiceSalesOrderRequest{SalesOrderID: "so-1", Lines: []InvoiceSalesOrderLine{{Line: 0, Quantity: 1}}}); err == nil {
		t.Fatal("invoiced more of a fully invoiced order")
	}
}
