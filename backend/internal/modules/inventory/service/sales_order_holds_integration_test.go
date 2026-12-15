//go:build integration

package service_test

import (
	"testing"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (f *invoiceStockFixture) stock() (available, reserved float64) {
	f.t.Helper()
	if err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_available), 0)::float8, COALESCE(SUM(quantity_reserved), 0)::float8
		FROM stock_levels WHERE tenant_id = $1 AND product_id = $2`, f.tenantID, f.product).Scan(&available, &reserved); err != nil {
		f.t.Fatal(err)
	}
	return available, reserved
}

func (f *invoiceStockFixture) order(qty float64) map[string]any {
	id := uuid.NewString()
	return map[string]any{
		"id": id, "tenant_id": f.tenantID, "company_id": f.companyID, "order_number": "SO-" + id[:6],
		"status": "confirmed", "items": []any{map[string]any{"product_id": f.product, "quantity": qty, "unit_price": 20}},
	}
}

// A confirmed sales order sets its stock aside until its invoice ships it or
// the order is cancelled, so the till cannot sell what the order promised.
func TestSalesOrderHoldsItsStock(t *testing.T) {
	f := newInvoiceStockFixture(t)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(t.Context(), `DELETE FROM supply.stock_reservations WHERE tenant_id = $1`, f.tenantID)
	})
	startAvailable, _ := f.stock()

	order := f.order(30)
	for range 2 {
		if err := f.svc.HoldSalesOrderStock(f.ctx, order, f.warehouse); err != nil {
			t.Fatalf("hold: %v", err)
		}
	}
	if available, reserved := f.stock(); available != startAvailable-30 || reserved != 30 {
		t.Fatalf("after confirming: available %v reserved %v, want %v and 30", available, reserved, startAvailable-30)
	}

	invoice := f.document("sales", "sent")
	invoice["sales_order_id"] = order["id"]
	invoice["items"] = []any{map[string]any{"product_id": f.product, "quantity": 30, "unit_price": 20}}
	if err := f.svc.IssueInvoiceStock(f.ctx, invoice); err != nil {
		t.Fatalf("issue the order's invoice: %v", err)
	}
	if available, reserved := f.stock(); available != startAvailable-30 || reserved != 0 {
		t.Fatalf("after invoicing: available %v reserved %v, want %v and 0 (the hold shipped, not stock twice)", available, reserved, startAvailable-30)
	}
	afterInvoice, _ := f.stock()

	cancelled := f.order(10)
	if err := f.svc.HoldSalesOrderStock(f.ctx, cancelled, f.warehouse); err != nil {
		t.Fatalf("hold: %v", err)
	}
	if err := f.svc.ReleaseSalesOrderStock(f.ctx, cancelled["id"].(string)); err != nil {
		t.Fatalf("release: %v", err)
	}
	if available, reserved := f.stock(); available != afterInvoice || reserved != 0 {
		t.Fatalf("after cancelling: available %v reserved %v, want %v and 0", available, reserved, afterInvoice)
	}

	// Short of stock: held up to what is there when the item may go below
	// zero, refused when it may not.
	short := f.order(afterInvoice + 5)
	if err := f.svc.HoldSalesOrderStock(f.ctx, short, f.warehouse); err != nil {
		t.Fatalf("hold a backordered line: %v", err)
	}
	if available, reserved := f.stock(); available != 0 || reserved != afterInvoice {
		t.Fatalf("backordered: available %v reserved %v, want 0 and %v", available, reserved, afterInvoice)
	}
	if err := f.svc.ReleaseSalesOrderStock(f.ctx, short["id"].(string)); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE products SET allow_negative_stock = false WHERE id = $1`, f.product); err != nil {
		t.Fatal(err)
	}
	err := f.svc.HoldSalesOrderStock(f.ctx, f.order(afterInvoice+5), f.warehouse)
	if apperr.ToErrorCode(err) != apperr.ErrCodeInsufficientStock {
		t.Fatalf("an order beyond stock that may not go negative: err = %v, want insufficient stock", err)
	}
	if available, reserved := f.stock(); available != afterInvoice || reserved != 0 {
		t.Fatalf("a refused order held stock: available %v reserved %v", available, reserved)
	}
}
