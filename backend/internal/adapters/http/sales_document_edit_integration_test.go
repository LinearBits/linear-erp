//go:build integration

package http_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// TestSalesDraftsAreEdited changes a draft quotation and a pending order after
// they were saved: the server reprices each, a save made from an outdated copy
// is refused, and a document past its draft is fixed.
func TestSalesDraftsAreEdited(t *testing.T) {
	f := newTradeFixture(t, "Edit")
	bolt := f.product("bolt", 4, 50, nil)
	nut := f.product("nut", 1, 50, nil)
	rep := f.create("Employee", map[string]any{"first_name": "Rana", "last_name": "Adel", "full_name": "Rana Adel"})
	saved := func(step, entity, id string, patch map[string]any) map[string]any {
		t.Helper()
		code, out := f.save(entity, id, f.row(entity, id)["updated_at"], patch)
		if code != http.StatusOK {
			t.Fatalf("%s = %d %v", step, code, out)
		}
		return out
	}
	refused := func(step, entity, id string, patch map[string]any, want string) {
		t.Helper()
		if code, out := f.save(entity, id, f.row(entity, id)["updated_at"], patch); code == http.StatusOK || !strings.Contains(conv.AsString(out["error"]), want) {
			t.Fatalf("%s = %d %v, want a refusal saying %q", step, code, out, want)
		}
	}

	quote, err := f.sales.Quotations().Create(f.scope, map[string]any{"customer_id": f.customer, "items": []any{orderLine(bolt, 2, 10)}})
	f.must("draft quotation", err)
	quoteID := conv.AsString(quote["id"])
	stale := f.row("Quotation", quoteID)["updated_at"]
	edited := saved("edit quotation", "Quotation", quoteID, map[string]any{
		"items":       []any{map[string]any{"product_id": bolt, "quantity": 3, "unit_price": 10, "discount": 10, "discount_type": "percent"}, orderLine(nut, 4, 2)},
		"valid_until": "2030-01-31", "terms": "Cash on delivery",
	})
	if got := conv.ToFloat64(edited["total"]); got != 35 || conv.AsString(edited["terms"]) != "Cash on delivery" {
		t.Fatalf("edited quotation = %v with terms %v, want 35 (27 + 8)", got, edited["terms"])
	}
	if code, out := f.save("Quotation", quoteID, stale, map[string]any{"notes": "from an old copy"}); code != http.StatusPreconditionFailed {
		t.Fatalf("a save from an outdated copy = %d %v, want 412", code, out)
	}
	saved("send quotation", "Quotation", quoteID, map[string]any{"status": "sent"})
	refused("changing a sent quotation", "Quotation", quoteID, map[string]any{"items": []any{orderLine(bolt, 1, 10)}}, "can no longer change")

	second := f.create("Warehouse", map[string]any{"name": "Branch", "code": "BR", "is_active": true})
	f.receive(bolt, second, 20, 4)
	order := f.order(false, nil, orderLine(bolt, 2, 10))
	changed := saved("edit order", "SalesOrder", order, map[string]any{
		"items": []any{orderLine(bolt, 5, 10)}, "warehouse_id": second, "sales_rep_id": rep, "payment_terms": "net_15", "delivery_date": "2030-02-01",
	})
	if conv.ToFloat64(changed["total"]) != 50 || conv.AsString(changed["warehouse_id"]) != second || conv.AsString(changed["sales_rep_id"]) != rep {
		t.Fatalf("edited order = %v", changed)
	}
	refused("an unknown warehouse", "SalesOrder", order, map[string]any{"warehouse_id": uuid.NewString()}, "active warehouse")
	refused("an unknown sales rep", "SalesOrder", order, map[string]any{"sales_rep_id": uuid.NewString()}, "employee of this company")
	refused("unknown terms", "SalesOrder", order, map[string]any{"payment_terms": "sometime"}, "payment terms must be")
	saved("confirm", "SalesOrder", order, map[string]any{"status": "confirmed"})
	var held float64
	f.must("held", f.db.QueryRow(f.ctx, `SELECT quantity_reserved::float8 FROM stock_levels WHERE tenant_id = $1 AND product_id = $2 AND warehouse_id = $3`, f.tenantID, bolt, second).Scan(&held))
	if held != 5 {
		t.Fatalf("%v set aside in the order's warehouse, want 5", held)
	}
	refused("moving a confirmed order", "SalesOrder", order, map[string]any{"warehouse_id": f.warehouse}, "can no longer change")
	refused("changing a confirmed order's lines", "SalesOrder", order, map[string]any{"items": []any{orderLine(bolt, 1, 10)}}, "can no longer change")
	out := f.run("invoice the order", "invoiceSalesOrder", map[string]any{"sales_order_id": order})
	invoice := f.row("Invoice", conv.AsString(out["invoice_id"]))
	if conv.AsString(invoice["warehouse_id"]) != second || conv.AsString(invoice["payment_terms"]) != "net_15" {
		t.Fatalf("the order's invoice ships from %v on %v, want its own warehouse and terms", invoice["warehouse_id"], invoice["payment_terms"])
	}
}

// TestDirectInvoiceShipsFromTheDefaultWarehouse writes an invoice without an
// order in a company with two warehouses and names neither.
func TestDirectInvoiceShipsFromTheDefaultWarehouse(t *testing.T) {
	f := newTradeFixture(t, "Direct")
	second := f.create("Warehouse", map[string]any{"name": "Branch", "code": "BR", "is_active": true})
	bolt := f.product("bolt", 4, 50, nil)
	f.receive(bolt, second, 20, 4)
	exempt := f.create("Customer", map[string]any{"full_name": "Second Customer"})
	at := func(warehouse string) float64 {
		var q float64
		f.must("stock", f.db.QueryRow(f.ctx, `SELECT quantity_on_hand::float8 FROM stock_levels WHERE tenant_id = $1 AND product_id = $2 AND warehouse_id = $3`, f.tenantID, bolt, warehouse).Scan(&q))
		return q
	}
	draft := func(extra map[string]any) string {
		row := map[string]any{"customer_id": f.customer, "invoice_type": "sales", "status": "draft", "items": []any{orderLine(bolt, 3, 10)}}
		for k, v := range extra {
			row[k] = v
		}
		invoice, err := f.finance.Invoices().Create(f.scope, row)
		f.must("draft invoice", err)
		return conv.AsString(invoice["id"])
	}
	issue := func(id string) {
		_, err := f.finance.Invoices().Update(f.scope, id, map[string]any{"status": "sent"})
		f.must("issue", err)
	}

	first := draft(nil)
	edited, err := f.finance.Invoices().Update(f.scope, first, map[string]any{"customer_id": exempt, "items": []any{orderLine(bolt, 4, 10)}})
	f.must("edit the draft", err)
	if conv.AsString(edited["customer_name"]) != "Second Customer" || conv.ToFloat64(edited["total"]) != 40 {
		t.Fatalf("edited invoice is for %v at %v, want Second Customer at 40", edited["customer_name"], edited["total"])
	}
	issue(first)
	if at(f.warehouse) != 46 || at(second) != 20 {
		t.Fatalf("without a sales default it took %v and left %v, want the oldest warehouse", 50-at(f.warehouse), at(second))
	}

	f.create("SystemSetting", map[string]any{"category": "sales", "setting_key": "default_warehouse_id", "setting_value": `"` + second + `"`})
	issue(draft(nil))
	if at(f.warehouse) != 46 || at(second) != 17 {
		t.Fatalf("with a sales default: %v and %v left, want 46 and 17", at(f.warehouse), at(second))
	}
	issue(draft(map[string]any{"warehouse_id": f.warehouse}))
	if at(f.warehouse) != 43 || at(second) != 17 {
		t.Fatalf("with a warehouse named: %v and %v left, want 43 and 17", at(f.warehouse), at(second))
	}
}
