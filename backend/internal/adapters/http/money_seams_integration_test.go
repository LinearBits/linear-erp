//go:build integration

package http_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// byAccount is what every account moved by.
func (f *tradeFixture) byAccount(step string) map[string]float64 {
	f.t.Helper()
	rows, err := f.db.Query(f.ctx, `SELECT a.account_code, SUM(l.debit - l.credit)::float8 FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.tenant_id = $1 GROUP BY 1`, f.tenantID)
	f.must(step, err)
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var code string
		var net float64
		f.must(step, rows.Scan(&code, &net))
		if net != 0 {
			out[code] = net
		}
	}
	f.must(step, rows.Err())
	return out
}

// An order in packs is delivered in part, billed from the delivery, credited
// in part and undone: goods delivered not invoiced always ends at zero, the
// order bills its price to the cent, and everything undone leaves nothing.
func TestPackedOrderDeliveredBilledCreditedAndUndone(t *testing.T) {
	f := newTradeFixture(t, "PackedSeam")
	cola := f.product("cola", 0.3333, 100, m{
		"packaging": m{"additional_packages": []any{m{"package_name": "Case", "units_per_package": 7, "package_price": 10}}},
	})
	order := f.order(true, m{"discount_amount": 1}, m{"product_id": cola, "unit_of_measure": "case", "pack_quantity": 6, "discount": 10, "discount_type": "percent"})
	f.run("send 10", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 10}}})
	f.run("send 11", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 11}}})
	first := f.run("bill 14", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 14}}})
	second := f.run("bill 3", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 3}}})
	third := f.run("bill the rest", "invoiceSalesOrder", m{"sales_order_id": order})
	total := 0.0
	for _, inv := range []m{first, second, third} {
		row := f.row("Invoice", conv.AsString(inv["invoice_id"]))
		total += conv.ToFloat64(row["subtotal"])
	}
	require.InDelta(t, 53, total, 1e-9, "60 less 10% less 1")
	got := f.byAccount("billed all")
	require.Zero(t, got["1230"], "goods delivered not invoiced")
	require.InDelta(t, 14, got["5000"], 0.011)

	note := f.run("credit a case", "issueCreditNote", m{"invoice_id": first["invoice_id"], "reason": "came back", "lines": []any{m{"line": 0, "quantity": 7, "restock": true}}})
	rest := f.run("credit the rest", "issueCreditNote", m{"invoice_id": first["invoice_id"], "reason": "came back"})
	credited := f.byAccount("credited all of it")
	require.InDelta(t, 53-17.67, credited["1100"], 1e-9)
	require.InDelta(t, 17.67, credited["4300"], 1e-9)
	for _, n := range []m{rest, note} {
		f.voidInvoice(n["credit_note_id"])
	}
	require.Equal(t, got, f.byAccount("credits voided"))
	for _, inv := range []m{third, second, first} {
		f.voidInvoice(inv["invoice_id"])
	}
	undone := f.byAccount("all voided")
	require.Equal(t, 0.0, undone["5000"])
	require.InDelta(t, 0, undone["1200"]+undone["1230"], 1e-9)
	delete(undone, "1200")
	delete(undone, "1230")
	require.Empty(t, undone)
	f.wantStock("voided", cola, 79, 21)
}

// An invoice for goods that already left with a delivery is booked to the cost
// center of the warehouse they left from, like one that ships them itself.
func TestDeliveredGoodsKeepTheirWarehousesCostCenter(t *testing.T) {
	f := newTradeFixture(t, "CenterSeam")
	center := f.create("CostCenter", m{"code": "MAIN", "name": "Main branch", "kind": "branch", "status": "active"})
	_, err := f.db.Exec(f.ctx, `INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id) VALUES ($1, $2, 'warehouse', $3, $4)`, f.tenantID, f.companyID, f.warehouse, center)
	f.must("default", err)
	crate := f.product("crate", 3, 20, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	other := f.order(true, nil, orderLine(crate, 6, 10))
	f.run("send", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true})
	delivered := f.run("bill", "invoiceSalesOrder", m{"sales_order_id": order})
	shipped := f.run("bill the other", "invoiceSalesOrder", m{"sales_order_id": other})
	require.Equal(t, center, conv.AsString(f.row("Invoice", conv.AsString(shipped["invoice_id"]))["cost_center_id"]))
	require.Equal(t, center, conv.AsString(f.row("Invoice", conv.AsString(delivered["invoice_id"]))["cost_center_id"]), "billed from a delivery")
}

// Goods delivered from another warehouse than the company's default come back
// to the one they left, whether the invoice was drafted before the delivery or
// raised after it.
func TestCreditedDeliveryComesBackWhereItLeft(t *testing.T) {
	f := newTradeFixture(t, "ReturnSeam")
	crate := f.product("crate", 3, 20, nil)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 12, 3)
	f.setting("default_warehouse_id", `"`+f.warehouse+`"`)
	at := func(warehouse string) (onHand float64) {
		t.Helper()
		f.must("stock", f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2`, crate, warehouse).Scan(&onHand))
		return onHand
	}
	order := f.order(true, m{"warehouse_id": depot}, orderLine(crate, 6, 10))
	f.run("send", "createSalesDelivery", m{"sales_order_id": order, "warehouse_id": depot, "dispatch_now": true})
	bill := f.run("bill", "invoiceSalesOrder", m{"sales_order_id": order})
	require.Equal(t, []float64{20, 6}, []float64{at(f.warehouse), at(depot)}, "delivered")
	note := f.run("credit", "issueCreditNote", m{"invoice_id": bill["invoice_id"], "reason": "came back", "lines": []any{m{"line": 0, "quantity": 4, "restock": true}}})
	require.Equal(t, []float64{20, 10}, []float64{at(f.warehouse), at(depot)}, "came back")
	f.voidInvoice(note["credit_note_id"])
	f.voidInvoice(bill["invoice_id"])
	require.Equal(t, []float64{20, 6}, []float64{at(f.warehouse), at(depot)}, "voided")
	f.books("voided", -18, 18, 0)

	f.setting("order_invoice_status", `"draft"`)
	early := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 6, 10))
	draft := f.run("draft first", "invoiceSalesOrder", m{"sales_order_id": early, "warehouse_id": f.warehouse})
	f.run("send from the depot", "createSalesDelivery", m{"sales_order_id": early, "warehouse_id": depot, "dispatch_now": true})
	_, err := f.finance.Invoices().Update(f.scope, conv.AsString(draft["invoice_id"]), m{"status": "sent"})
	f.must("issue the draft", err)
	require.Equal(t, []float64{20, 0}, []float64{at(f.warehouse), at(depot)}, "delivered after the draft")
	f.run("credit it", "issueCreditNote", m{"invoice_id": draft["invoice_id"], "reason": "came back", "lines": []any{m{"line": 0, "quantity": 6, "restock": true}}})
	require.Equal(t, []float64{20, 6}, []float64{at(f.warehouse), at(depot)}, "came back to the depot")
}
