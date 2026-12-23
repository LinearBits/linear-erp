//go:build integration

package http_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

type m = map[string]any

// books are what the company's accounts hold of its goods: in stock, with
// customers but not invoiced, and sold.
func (f *tradeFixture) books(step string, inventory, delivered, cost float64) {
	f.t.Helper()
	var got [3]float64
	f.must(step, f.db.QueryRow(f.ctx, `SELECT
			COALESCE(SUM(l.debit - l.credit) FILTER (WHERE a.account_code = '1200'), 0)::float8,
			COALESCE(SUM(l.debit - l.credit) FILTER (WHERE a.account_code = '1230'), 0)::float8,
			COALESCE(SUM(l.debit - l.credit) FILTER (WHERE a.account_code = '5000'), 0)::float8
		FROM transaction_ledgers l
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.tenant_id = $1`, f.tenantID).Scan(&got[0], &got[1], &got[2]))
	if want := [3]float64{inventory, delivered, cost}; got != want {
		f.t.Fatalf("%s: inventory, delivered and cost of goods sold moved by %v, want %v", step, got, want)
	}
	var uneven int
	f.must(step, f.db.QueryRow(f.ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM transaction_ledgers WHERE tenant_id = $1
		GROUP BY journal_id HAVING ABS(SUM(debit) - SUM(credit)) > 0.00001) x`, f.tenantID).Scan(&uneven))
	if uneven > 0 {
		f.t.Fatalf("%s: %d journals do not balance", step, uneven)
	}
}

func (f *tradeFixture) wantOrder(step, id, status string, delivered, invoiced float64) {
	f.t.Helper()
	order := f.row("SalesOrder", id)
	line := conv.ExtractItems(order["items"])[0].(map[string]any)
	if conv.AsString(order["status"]) != status || conv.ToFloat64(line["delivered_quantity"]) != delivered || conv.ToFloat64(line["invoiced_quantity"]) != invoiced {
		f.t.Fatalf("%s: order %v with %v delivered and %v invoiced, want %s, %v and %v",
			step, order["status"], line["delivered_quantity"], line["invoiced_quantity"], status, delivered, invoiced)
	}
}

func (f *tradeFixture) fulfilment(order string) map[string]any {
	f.t.Helper()
	return f.run("read fulfilment", "getSalesOrderFulfilment", m{"sales_order_id": order})
}

func fulfilmentLine(out map[string]any, i int) map[string]any {
	return out["lines"].([]any)[i].(map[string]any)
}

func (f *tradeFixture) setting(key, value string) {
	f.t.Helper()
	f.create("SystemSetting", map[string]any{"category": "sales", "setting_key": key, "setting_value": value})
}

func (f *tradeFixture) voidInvoice(id any) {
	f.t.Helper()
	_, err := f.finance.Invoices().Update(f.scope, conv.AsString(id), map[string]any{"status": "voided"})
	f.must("void the invoice", err)
}

// An order is delivered in two parts and then invoiced: the goods leave stock
// with the deliveries only, their cost waits on goods delivered, not invoiced
// and moves to cost of goods sold with the invoice; the voided invoice moves it
// back, and a cancelled delivery puts its goods back.
func TestOrderDeliveredInPartsThenInvoiced(t *testing.T) {
	f := newTradeFixture(t, "Deliver")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, m{"discount_amount": 6}, orderLine(crate, 6, 10))
	f.wantStock("confirmed", crate, 10, 6)

	draft := f.run("pick 2", "createSalesDelivery", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 2}}, "carrier": "Bosta"})
	if draft["status"] != "draft" || draft["delivery_number"] != "DN-000001" {
		t.Fatalf("pick list = %v", draft)
	}
	f.wantStock("picked", crate, 10, 6)
	line := fulfilmentLine(f.fulfilment(order), 0)
	if line["picking"] != 2.0 || line["to_deliver"] != 4.0 || line["set_aside"] != 6.0 || line["waiting"] != 0.0 {
		t.Fatalf("while picking = %v", line)
	}
	f.refused("more than is left", "createSalesDelivery", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 5}}}, "only 4 left to deliver")

	first := draft["delivery_id"]
	f.run("send it", "dispatchSalesDelivery", m{"delivery_id": first})
	f.run("send it again", "dispatchSalesDelivery", m{"delivery_id": first})
	f.wantStock("sent 2", crate, 8, 4)
	f.wantOrder("sent 2", order, "processing", 2, 0)
	f.books("sent 2", -6, 6, 0)
	f.refused("change what was sent", "updateSalesDelivery", m{"delivery_id": first, "lines": []any{m{"line": 0, "quantity": 1}}}, "can no longer change")
	f.run("add its tracking number", "updateSalesDelivery", m{"delivery_id": first, "tracking_number": "TR-9"})
	f.run("received", "confirmSalesDelivery", m{"delivery_id": first, "received_by": "Mona"})
	if row := f.row("SalesDelivery", conv.AsString(first)); row["status"] != "delivered" || row["received_by"] != "Mona" || row["tracking_number"] != "TR-9" || row["carrier"] != "Bosta" {
		t.Fatalf("received delivery = %v", row)
	}
	if _, err := f.sales.SalesOrders().Update(f.scope, order, m{"status": "cancelled"}); err == nil {
		t.Fatal("an order with a sent delivery was cancelled")
	}

	id := uuid.NewString()
	second := f.run("send 3 more", "createSalesDelivery", m{"id": id, "sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 3}}})
	repeated := f.run("the same request again", "createSalesDelivery", m{"id": id, "sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 3}}})
	if second["delivery_number"] != repeated["delivery_number"] || repeated["status"] != "dispatched" {
		t.Fatalf("repeated request made %v, first %v", repeated, second)
	}
	f.wantStock("sent 5", crate, 5, 1)
	f.books("sent 5", -15, 15, 0)

	// The invoice bills 4: goods of the first delivery and 2 of the second.
	four := f.run("invoice 4", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 4}}})
	f.wantStock("invoiced 4 of the 5 sent", crate, 5, 1)
	f.wantOrder("invoiced 4", order, "processing", 5, 4)
	f.books("invoiced 4", -15, 3, 12)
	billed := conv.ExtractItems(f.row("Invoice", conv.AsString(four["invoice_id"]))["items"])[0].(map[string]any)
	if conv.ToFloat64(billed["delivered_quantity"]) != 4 {
		t.Fatalf("invoice line = %v, want 4 delivered", billed)
	}
	f.refused("cancel a billed delivery", "cancelSalesDelivery", m{"delivery_id": first, "reason": "oops"}, "void that invoice")

	// The rest bills the last one sent and ships the one that never was.
	rest := f.run("invoice the rest", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantStock("invoiced all", crate, 4, 0)
	f.wantOrder("invoiced all", order, "invoiced", 5, 6)
	f.books("invoiced all", -18, 0, 18)
	f.refused("deliver an invoiced order", "createSalesDelivery", m{"sales_order_id": order}, "fully invoiced")

	f.voidInvoice(rest["invoice_id"])
	f.wantStock("rest voided", crate, 5, 1)
	f.wantOrder("rest voided", order, "processing", 5, 4)
	f.books("rest voided", -15, 3, 12)
	f.voidInvoice(four["invoice_id"])
	f.wantOrder("both voided", order, "processing", 5, 0)
	f.books("both voided", -15, 15, 0)
	report, err := f.inventory.GetCOGSReport(f.scope, inventorytypes.GetCOGSReportRequest{})
	f.must("cost of goods sold report", err)
	if report.TotalCOGS != 0 {
		t.Fatalf("cost of goods sold with everything voided = %+v", report)
	}

	f.refused("cancel without saying why", "cancelSalesDelivery", m{"delivery_id": first}, "say why")
	for _, d := range []any{first, second["delivery_id"]} {
		f.run("cancel", "cancelSalesDelivery", m{"delivery_id": d, "reason": "wrong goods"})
		f.run("cancel again", "cancelSalesDelivery", m{"delivery_id": d, "reason": "wrong goods"})
	}
	f.wantStock("deliveries cancelled", crate, 10, 6)
	f.wantOrder("deliveries cancelled", order, "confirmed", 0, 0)
	f.books("deliveries cancelled", 0, 0, 0)
}

// An order that is invoiced first ships with its invoice as before: nothing is
// left to deliver, and nothing goes through the delivered goods account.
func TestOrderInvoicedFirstHasNothingToDeliver(t *testing.T) {
	f := newTradeFixture(t, "InvoiceFirst")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	part := f.run("invoice 2", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 2}}})
	f.wantStock("invoiced 2", crate, 8, 4)
	f.books("invoiced 2", -6, 0, 6)
	f.refused("deliver what the invoice shipped", "createSalesDelivery", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 5}}}, "only 4 left to deliver")
	f.run("deliver the rest", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true})
	f.wantStock("delivered the rest", crate, 4, 0)
	f.voidInvoice(part["invoice_id"])
	f.wantStock("invoice voided", crate, 6, 2)
	f.wantOrder("invoice voided", order, "processing", 4, 0)
	f.books("invoice voided", -12, 12, 0)
	f.run("invoice it all", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantStock("invoiced all", crate, 4, 0)
	f.wantOrder("invoiced all", order, "invoiced", 4, 6)
	f.books("invoiced all", -18, 0, 18)
}

// A client cannot say its goods were delivered: an invoice line that claims it
// still takes them out of stock.
func TestInvoiceLineCannotClaimADelivery(t *testing.T) {
	f := newTradeFixture(t, "Claim")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	claimed := orderLine(crate, 6, 10)
	claimed["deliveries"] = []any{m{"delivery_id": uuid.NewString(), "line": 0, "quantity": 6}}
	claimed["delivered_quantity"] = 6
	_, err := f.finance.Invoices().Create(f.scope, m{
		"invoice_type": "sales", "status": "sent", "customer_id": f.customer, "sales_order_id": order,
		"warehouse_id": f.warehouse, "items": []any{claimed},
	})
	f.must("invoice the order", err)
	f.wantStock("claimed", crate, 4, 0)

	line := orderLine(crate, 1, 10)
	line["delivered_quantity"], line["invoiced_quantity"] = 1, 1
	other := f.order(true, nil, line)
	if left := fulfilmentLine(f.fulfilment(other), 0); left["to_deliver"] != 1.0 {
		t.Fatalf("an order drafted as delivered has %v to deliver, want 1", left["to_deliver"])
	}
}

// Two people send the same goods at once: one delivery goes, the other finds
// nothing left, and stock moves once.
func TestTwoDeliveriesOfTheSameGoodsAtOnce(t *testing.T) {
	f := newTradeFixture(t, "Race")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	codes := make([]int, 4)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i], _ = f.post("createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 6}}})
		})
	}
	wg.Wait()
	slices.Sort(codes)
	if codes[0] != http.StatusOK || codes[1] == http.StatusOK {
		t.Fatalf("answers = %v, want one success", codes)
	}
	f.wantStock("sent once", crate, 4, 0)
	f.wantOrder("sent once", order, "processing", 6, 0)
	f.books("sent once", -18, 18, 0)
}

// Serial numbers and batches leave on the delivery, are named on the invoice
// that bills them, come back on its credit note, and go back to the shelf when
// the delivery is cancelled.
func TestTrackedGoodsAreDeliveredThenInvoiced(t *testing.T) {
	f := newTradeFixture(t, "TrackedDelivery")
	phone := f.product("phone", 5, 0, m{"track_serial_numbers": true})
	milk := f.product("milk", 1, 0, m{"track_batches": true})
	f.receive(phone, f.warehouse, 3, 5)
	f.receiveBatches(milk, 1, map[string]float64{"M1": 4, "M2": 5})
	for _, sn := range []string{"P1", "P2", "P3"} {
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": f.warehouse, "serial": sn, "status": "available"})
	}
	order := f.order(true, nil, orderLine(phone, 2, 100), orderLine(milk, 5, 2))
	serial := func(step, sn, status string, delivery, invoice any) {
		t.Helper()
		var gotStatus, gotDelivery, gotInvoice string
		f.must(step, f.db.QueryRow(f.ctx, `SELECT status, COALESCE(delivery_id, ''), COALESCE(invoice_id, '') FROM serial_numbers WHERE product_id = $1 AND serial = $2`, phone, sn).Scan(&gotStatus, &gotDelivery, &gotInvoice))
		if gotStatus != status || gotDelivery != conv.AsString(delivery) || gotInvoice != conv.AsString(invoice) {
			t.Fatalf("%s: %s is %s on delivery %q and invoice %q, want %s, %q and %q", step, sn, gotStatus, gotDelivery, gotInvoice, status, delivery, invoice)
		}
	}
	batch := func(step, number string, want float64) {
		t.Helper()
		var got float64
		f.must(step, f.db.QueryRow(f.ctx, `SELECT quantity::float8 FROM batches WHERE product_id = $1 AND batch_number = $2`, milk, number).Scan(&got))
		if got != want {
			t.Fatalf("%s: batch %s holds %v, want %v", step, number, got, want)
		}
	}
	pick := f.run("pick without the units", "createSalesDelivery", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 1}, m{"line": 1, "quantity": 3}}})
	d := pick["delivery_id"]
	f.refused("send without the units", "dispatchSalesDelivery", m{"delivery_id": d}, "choose 1 serial number(s)")
	f.run("name the units", "updateSalesDelivery", m{"delivery_id": d, "lines": []any{
		m{"line": 0, "quantity": 1, "serial_numbers": []string{"P1"}}, m{"line": 1, "quantity": 3, "batches": []any{m{"batch_number": "M1", "quantity": 3}}},
	}})
	f.run("send them", "dispatchSalesDelivery", m{"delivery_id": d})
	serial("sent", "P1", "sold", d, nil)
	batch("sent", "M1", 1)

	// Another delivery cannot send the phone again.
	f.refused("send P1 twice", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 1, "serial_numbers": []string{"P1"}}}}, "P1")

	// The invoice of all of it names the units sent and those it ships itself.
	invoiced := f.run("invoice it all", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{
		m{"line": 0, "quantity": 2, "serial_numbers": []string{"P2"}}, m{"line": 1, "quantity": 5, "batches": []any{m{"batch_number": "M2", "quantity": 2}}},
	}})
	invoice := invoiced["invoice_id"]
	serial("invoiced", "P1", "sold", d, invoice)
	serial("invoiced", "P2", "sold", nil, invoice)
	batch("invoiced", "M1", 1)
	batch("invoiced", "M2", 3)
	f.wantStock("invoiced", phone, 1, 0)
	f.wantStock("invoiced", milk, 4, 0)
	f.books("invoiced", -15, 0, 15)

	note := f.run("credit the delivered phone", "issueCreditNote", m{"invoice_id": invoice, "reason": "came back", "lines": []any{
		m{"line": 0, "quantity": 1, "restock": true, "serial_numbers": []string{"P1"}},
	}})
	f.wantStock("credited", phone, 2, 0)
	f.books("credited", -10, 0, 10)
	f.voidInvoice(note["credit_note_id"])
	f.voidInvoice(invoice)
	serial("voided", "P1", "sold", d, nil)
	serial("voided", "P2", "available", nil, nil)
	f.books("voided", -8, 8, 0)
	f.run("cancel the delivery", "cancelSalesDelivery", m{"delivery_id": d, "reason": "refused at the door"})
	serial("cancelled", "P1", "available", nil, nil)
	batch("cancelled", "M1", 4)
	batch("cancelled", "M2", 5)
	f.books("cancelled", 0, 0, 0)
}

// A company that lets orders wait confirms one that is short of stock. The
// order shows what it waits for, delivers what there is, and is topped up,
// oldest order first, when goods arrive.
func TestOrderWaitsForStock(t *testing.T) {
	f := newTradeFixture(t, "Backorder")
	crate := f.product("crate", 3, 4, m{"allow_negative_stock": false})
	short := f.order(false, m{"order_date": "2026-01-05T10:00:00Z"}, orderLine(crate, 6, 10))
	if _, err := f.sales.SalesOrders().Update(f.scope, short, m{"status": "confirmed"}); err == nil {
		t.Fatal("an order short of stock was confirmed with the setting off")
	}
	f.setting("allow_backorders", "true")
	_, err := f.sales.SalesOrders().Update(f.scope, short, m{"status": "confirmed"})
	f.must("confirm short", err)
	later := f.order(true, m{"order_date": "2026-02-05T10:00:00Z"}, orderLine(crate, 3, 10))
	f.wantStock("confirmed short", crate, 4, 4)
	waits := func(step, order string, waiting float64) {
		t.Helper()
		out := f.fulfilment(order)
		if line := fulfilmentLine(out, 0); line["waiting"] != waiting || out["has_backorder"] != (waiting > 0) {
			t.Fatalf("%s: waiting %v, flagged %v, want %v", step, line["waiting"], out["has_backorder"], waiting)
		}
	}
	waits("first", short, 2)
	waits("second", later, 3)
	f.run("send what there is", "createSalesDelivery", m{"sales_order_id": short, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 4}}})
	waits("sent 4", short, 2)

	topUp := func() {
		t.Helper()
		f.must("top up", f.sales.(interface {
			TopUpBackorders(ctx context.Context, companyID, productID string) error
		}).TopUpBackorders(f.scope, f.companyID, crate))
	}
	f.receive(crate, f.warehouse, 3, 3)
	topUp()
	topUp()
	waits("3 arrived", short, 0)
	waits("3 arrived", later, 2)
	f.wantStock("3 arrived", crate, 3, 3)
	f.run("send the rest", "createSalesDelivery", m{"sales_order_id": short, "dispatch_now": true})
	f.wantOrder("all sent", short, "processing", 6, 0)
	_, err = f.sales.SalesOrders().Update(f.scope, later, m{"status": "cancelled"})
	f.must("cancel the other", err)
	f.wantStock("other cancelled", crate, 1, 0)
	if row := f.row("SalesOrder", later); row["has_backorder"] != false {
		t.Fatalf("a cancelled order still waits: %v", row["has_backorder"])
	}
}

// Goods leave from the warehouse the delivery names, and what the order had
// set aside elsewhere for them is freed.
func TestDeliveryFromAnotherWarehouse(t *testing.T) {
	f := newTradeFixture(t, "OtherWarehouse")
	crate := f.product("crate", 3, 6, nil)
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 5, 3)
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 6, 10))
	f.run("send from the depot", "createSalesDelivery", m{"sales_order_id": order, "warehouse_id": depot, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 5}}})
	f.wantStock("sent from the depot", crate, 6, 1)
	f.run("send the last", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true})
	f.wantStock("sent the last", crate, 5, 0)
	f.run("invoice without a warehouse", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantStock("invoiced", crate, 5, 0)
}

// An invoice that ships from another warehouse than the order's frees what the
// order had set aside for it. Voided, its goods come back to where they left;
// the order holds what its own warehouse still has free.
func TestInvoiceFromAnotherWarehouse(t *testing.T) {
	f := newTradeFixture(t, "InvoiceWarehouse")
	crate := f.product("crate", 3, 10, m{"allow_negative_stock": false})
	depot := f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	f.receive(crate, depot, 5, 3)
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 10, 10))
	part := f.run("invoice 4 from the depot", "invoiceSalesOrder", m{"sales_order_id": order, "warehouse_id": depot, "lines": []any{m{"line": 0, "quantity": 4}}})
	f.wantStock("invoiced 4 from the depot", crate, 11, 6)
	other := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(crate, 3, 10))
	f.wantStock("the freed crates promised to another order", crate, 11, 9)
	f.voidInvoice(part["invoice_id"])
	f.wantOrder("voided", order, "confirmed", 0, 0)
	f.wantStock("voided", crate, 15, 10)
	_, err := f.sales.SalesOrders().Update(f.scope, other, m{"status": "cancelled"})
	f.must("cancel the other", err)
	f.wantStock("other cancelled", crate, 15, 7)
}

// Another company's user can neither see nor move a delivery.
func TestDeliveryStaysInItsCompany(t *testing.T) {
	f := newTradeFixture(t, "Tenant")
	crate := f.product("crate", 3, 6, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	d := f.run("deliver", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true})
	other := newTradeFixture(t, "Stranger")
	other.refused("read", "getSalesOrderFulfilment", m{"sales_order_id": order}, "not found")
	other.refused("cancel", "cancelSalesDelivery", m{"delivery_id": d["delivery_id"], "reason": "mine"}, "not found")
	other.refused("deliver", "createSalesDelivery", m{"sales_order_id": order}, "not found")
	rows, total, err := other.port.List(other.scope, "SalesDelivery", m{}, 10, 0)
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("a stranger lists %d deliveries, %v", total, err)
	}
	f.wantStock("untouched", crate, 0, 0)
}

// Goods delivered after an invoice was drafted are billed by it without
// leaving stock again; a draft that chose other units than the ones delivered
// has to be made again.
func TestDraftInvoiceIssuedAfterTheDelivery(t *testing.T) {
	f := newTradeFixture(t, "DraftInvoice")
	f.setting("order_invoice_status", `"draft"`)
	issue := func(id any) error {
		_, err := f.finance.Invoices().Update(f.scope, conv.AsString(id), m{"status": "sent"})
		return err
	}
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	draft := f.run("draft the invoice", "invoiceSalesOrder", m{"sales_order_id": order})
	f.run("deliver 4", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 4}}})
	f.must("issue the draft", issue(draft["invoice_id"]))
	f.wantStock("issued", crate, 4, 0)
	f.wantOrder("issued", order, "invoiced", 4, 6)
	f.books("issued", -18, 0, 18)

	phone := f.product("phone", 5, 2, m{"track_serial_numbers": true})
	for _, sn := range []string{"P1", "P2"} {
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": f.warehouse, "serial": sn, "status": "available"})
	}
	one := f.order(true, nil, orderLine(phone, 1, 100))
	draft = f.run("draft with P2", "invoiceSalesOrder", m{"sales_order_id": one, "lines": []any{m{"line": 0, "quantity": 1, "serial_numbers": []string{"P2"}}}})
	f.run("deliver P1", "createSalesDelivery", m{"sales_order_id": one, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 1, "serial_numbers": []string{"P1"}}}})
	if err := issue(draft["invoice_id"]); err == nil || !strings.Contains(err.Error(), "cancel this draft and invoice the order again") {
		t.Fatalf("a draft naming P2 for the delivered P1 = %v", err)
	}
	f.wantStock("refused", phone, 1, 0)
}

// Voiding an invoice waits for whoever is delivering its order before it
// touches the stock that delivery needs next.
func TestVoidLocksTheOrderBeforeItsStock(t *testing.T) {
	f := newTradeFixture(t, "VoidOrder")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 6, 10))
	invoice := f.run("invoice 2", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 2}}})
	delivery, err := f.db.Begin(f.ctx)
	f.must("open a delivery", err)
	defer func() { _ = delivery.Rollback(f.ctx) }()
	_, err = delivery.Exec(f.ctx, `SELECT 1 FROM sales_orders WHERE id = $1 FOR UPDATE`, order)
	f.must("lock the order", err)
	done := make(chan error, 1)
	go func() {
		_, err := f.finance.Invoices().Update(f.scope, conv.AsString(invoice["invoice_id"]), map[string]any{"status": "voided"})
		done <- err
	}()
	for deadline, waiting := time.Now().Add(10*time.Second), 0; waiting == 0; {
		f.must("wait for the void", f.db.QueryRow(f.ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting))
		if time.Now().After(deadline) {
			t.Fatal("the void did not wait for the order")
		}
	}
	if _, err := delivery.Exec(f.ctx, `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE NOWAIT`, crate); err != nil {
		t.Errorf("the void holds the stock while it waits for the order: %v", err)
	}
	f.must("let go of the order", delivery.Rollback(f.ctx))
	f.must("void", <-done)
	f.wantStock("voided", crate, 10, 6)
}
