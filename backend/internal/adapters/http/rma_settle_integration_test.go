//go:build integration

package http_test

import (
	"math"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Four of five lamps come back: two can be sold again, one is scrapped and one
// goes back to the supplier. The customer had paid, so their money goes back
// less the restocking fee, and the request closes with links to all of it.
func TestReturnRequestIsReceivedAndRefunded(t *testing.T) {
	f := newRmaFixture(t, "RmaRefund")
	lamp := f.product("lamp", 4, 10, nil)
	invoice := f.invoiceOf(true, orderLine(lamp, 5, 20))
	clerk := f.as(f.clerk)

	source := clerk.run("read what can come back", "getRmaSource", m{"invoice_id": invoice})
	if line := source["lines"].([]any)[0].(map[string]any); line["returnable"] != 5.0 || line["name"] != "lamp" {
		t.Fatalf("source = %v", source)
	}
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 4})
	request := f.row("RmaRequest", id)
	if request["request_number"] != "RMA-000001" || request["customer_id"] != f.customer || conv.AsString(request["invoice_id"]) != invoice {
		t.Fatalf("request = %v", request)
	}
	clerk.refused("ask for more than is left", "createRmaFromDocument", m{"invoice_id": invoice, "reason": "x", "lines": []any{m{"line": 0, "quantity": 2}}}, "only 1 of lamp is left to return")
	settle := m{"id": id, "outcome": "refund", "restocking_fee_percent": 10, "payment_account_id": f.bank}
	clerk.refused("settle before anything came", "settleRmaRequest", settle, "record what arrived")
	clerk.refused("receive more than approved", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(5, "new", "restock", nil))}}, "4 of lamp was approved")

	receive := m{"id": id, "lines": []any{arrived(items[0], rmaPart(2, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil), rmaPart(1, "defective", "return_to_vendor", nil))}}
	clerk.run("receive", "receiveRmaRequest", receive)
	if again := clerk.run("receive again", "receiveRmaRequest", receive); again["status"] != "received" {
		t.Fatalf("received = %v", again)
	}
	f.wantStock("received, not settled", lamp, 5, 0)

	bank := f.accountNet("1010")
	done := clerk.run("settle", "settleRmaRequest", settle)
	closed := done["request"].(map[string]any)
	if closed["status"] != "closed" || closed["resolution"] != "refund" || conv.ToFloat64(closed["restocking_fee"]) != 8 || conv.ToFloat64(closed["credited_total"]) != 72 ||
		closed["credit_note_id"] == nil || closed["refund_payment_id"] == nil || closed["return_id"] != nil {
		t.Fatalf("closed = %v", closed)
	}
	f.wantStock("settled", lamp, 7, 0)
	f.books("settled", -12, 0, 4)
	if scrapped, supplier := f.accountNet("5200"), f.accountNet("6900"); scrapped != 4 || supplier != 4 {
		t.Fatalf("scrapped %v and %v for the supplier, want 4 and 4", scrapped, supplier)
	}
	if paid := bank - f.accountNet("1010"); paid != 72 {
		t.Fatalf("paid back %v, want 72", paid)
	}
	parts := conv.ExtractItems(f.items(id)[0].(map[string]any)["received"])
	if len(conv.ExtractItems(parts[0].(map[string]any)["adjustments"])) != 0 || len(conv.ExtractItems(parts[1].(map[string]any)["adjustments"])) != 1 {
		t.Fatalf("parts = %v", parts)
	}
	if again := clerk.run("settle again", "settleRmaRequest", settle); again["already_settled"] != true {
		t.Fatalf("settled again = %v", again)
	}
	clerk.refused("settle another way", "settleRmaRequest", m{"id": id, "outcome": "credit_note"}, "is closed")
	clerk.refused("receive a closed one", "receiveRmaRequest", receive, "is closed")
	clerk.refused("reopen what was paid", "reopenRmaRequest", m{"id": id, "reason": "mistake"}, "void credit note")
	f.wantStock("after the repeats", lamp, 7, 0)
}

// A void of the credit note takes back everything the settlement did, the
// scrapped goods too, and the request can be settled again.
func TestVoidedReturnRequestIsSettledAgain(t *testing.T) {
	f := newRmaFixture(t, "RmaVoid")
	lamp := f.product("lamp", 4, 10, nil)
	invoice := f.invoiceOf(false, orderLine(lamp, 5, 20))
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 3})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "opened", "refurbish", nil), rmaPart(2, "damaged", "scrap", nil))}})
	clerk.refused("refund what was never paid", "settleRmaRequest", m{"id": id, "outcome": "refund", "payment_account_id": f.bank}, "choose a credit note")
	f.wantStock("after the refusal", lamp, 5, 0)
	clerk.refused("store credit on an invoice", "settleRmaRequest", m{"id": id, "outcome": "store_credit"}, "till sale")

	first := clerk.run("credit it", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})["request"].(map[string]any)
	f.wantStock("credited", lamp, 6, 0)
	f.books("credited", -16, 0, 8)
	if f.accountNet("5200") != 8 {
		t.Fatalf("scrapped = %v, want 8", f.accountNet("5200"))
	}
	f.voidInvoice(first["credit_note_id"])
	f.wantStock("voided", lamp, 5, 0)
	f.books("voided", -20, 0, 20)
	if f.accountNet("5200") != 0 {
		t.Fatalf("scrapped after the void = %v, want 0", f.accountNet("5200"))
	}
	clerk.refused("reopen without a reason", "reopenRmaRequest", m{"id": id}, "reason")
	again := clerk.run("reopen", "reopenRmaRequest", m{"id": id, "reason": "credited too much"})
	if again["status"] != "received" || again["credit_note_id"] != nil || again["resolution"] != nil {
		t.Fatalf("reopened = %v", again)
	}
	clerk.run("correct what came", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(3, "new", "restock", nil))}})
	second := clerk.run("credit it again", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})["request"].(map[string]any)
	if second["credit_note_id"] == first["credit_note_id"] || conv.ToFloat64(second["credited_total"]) != 60 {
		t.Fatalf("settled again = %v", second)
	}
	f.wantStock("credited again", lamp, 8, 0)
	f.books("credited again", -8, 0, 8)
}

// A replacement credits the goods and orders the same again at the price the
// customer paid.
func TestReturnRequestEndsInAReplacement(t *testing.T) {
	f := newRmaFixture(t, "RmaReplace")
	lamp := f.product("lamp", 4, 10, nil)
	desk := f.product("desk", 30, 3, nil)
	invoice := f.invoiceOf(true, orderLine(lamp, 2, 20), orderLine(desk, 1, 90))
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 1, "quantity": 1})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "defective", "return_to_vendor", nil))}})
	closed := clerk.run("replace it", "settleRmaRequest", m{"id": id, "outcome": "replacement"})["request"].(map[string]any)
	order := f.row("SalesOrder", conv.AsString(closed["replacement_order_id"]))
	line := conv.ExtractItems(order["items"])[0].(map[string]any)
	if order["status"] != "pending" || line["product_id"] != desk || conv.ToFloat64(line["quantity"]) != 1 || conv.ToFloat64(order["total"]) != 90 || order["order_number"] != closed["replacement_order_number"] {
		t.Fatalf("replacement = %v %v %v %v, closed with %v", order["status"], order["total"], order["order_number"], line, closed["replacement_order_number"])
	}
	f.wantStock("the broken desk is gone again", desk, 2, 0)
	f.voidInvoice(closed["credit_note_id"])
	clerk.refused("reopen while the new order stands", "reopenRmaRequest", m{"id": id, "reason": "keep it"}, "cancel replacement order")
	_, err := f.sales.SalesOrders().Update(f.scope, conv.AsString(order["id"]), m{"status": "cancelled"})
	f.must("cancel the replacement", err)
	clerk.run("reopen", "reopenRmaRequest", m{"id": id, "reason": "keep it"})
	if ended := clerk.run("close it", "closeRmaRequest", m{"id": id, "reason": "the customer keeps it"}); ended["status"] != "closed" || ended["resolution"] != "none" {
		t.Fatalf("closed = %v", ended)
	}
}

// Serial numbers and batches named when the goods arrive are the ones that
// come back, and the ones scrapped.
func TestReturnRequestOfTrackedGoods(t *testing.T) {
	f := newRmaFixture(t, "RmaTracked")
	phone := f.product("phone", 5, 0, m{"track_serial_numbers": true})
	milk := f.product("milk", 1, 0, m{"track_batches": true})
	f.receive(phone, f.warehouse, 3, 5)
	f.receiveBatches(milk, 1, map[string]float64{"M1": 4, "M2": 5})
	for _, sn := range []string{"P1", "P2", "P3"} {
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": f.warehouse, "serial": sn, "status": "available"})
	}
	order := f.order(true, nil, orderLine(phone, 2, 100), orderLine(milk, 5, 2))
	invoice := conv.AsString(f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{
		m{"line": 0, "quantity": 2, "serial_numbers": []string{"P1", "P2"}},
		m{"line": 1, "quantity": 5, "batches": []any{m{"batch_number": "M1", "quantity": 3}, m{"batch_number": "M2", "quantity": 2}}},
	}})["invoice_id"])
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 2}, m{"line": 1, "quantity": 3})
	clerk := f.as(f.clerk)
	clerk.refused("one serial for two units", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(2, "new", "restock", m{"serial_numbers": []string{"P1"}}))}}, "choose the 2 serial number(s)")
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{
		arrived(items[0], rmaPart(1, "new", "restock", m{"serial_numbers": []string{"P2"}}), rmaPart(1, "damaged", "scrap", m{"serial_numbers": []string{"P1"}})),
		arrived(items[1], rmaPart(1, "new", "restock", m{"batches": []any{m{"batch_number": "M1", "quantity": 1}}}), rmaPart(2, "defective", "scrap", m{"batches": []any{m{"batch_number": "M2", "quantity": 2}}})),
	}})
	note := clerk.run("credit it", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})["request"].(map[string]any)["credit_note_id"]
	check := func(step string, p1, p2 string, m1, m2 float64) {
		t.Helper()
		var one, two string
		var first, second float64
		f.must(step, f.db.QueryRow(f.ctx, `SELECT (SELECT status FROM serial_numbers WHERE product_id = $1 AND serial = 'P1'), (SELECT status FROM serial_numbers WHERE product_id = $1 AND serial = 'P2'),
			(SELECT quantity::float8 FROM batches WHERE product_id = $2 AND batch_number = 'M1'), (SELECT quantity::float8 FROM batches WHERE product_id = $2 AND batch_number = 'M2')`, phone, milk).
			Scan(&one, &two, &first, &second))
		if one != p1 || two != p2 || first != m1 || second != m2 {
			t.Fatalf("%s: P1 %s, P2 %s, M1 %v, M2 %v; want %s, %s, %v and %v", step, one, two, first, second, p1, p2, m1, m2)
		}
	}
	var scrapped string
	f.must("read P1", f.db.QueryRow(f.ctx, `SELECT status FROM serial_numbers WHERE product_id = $1 AND serial = 'P1'`, phone).Scan(&scrapped))
	if scrapped == "available" || scrapped == "sold" {
		t.Fatalf("the scrapped phone is %s", scrapped)
	}
	check("credited", scrapped, "available", 2, 3)
	f.wantStock("credited", phone, 2, 0)
	f.voidInvoice(note)
	check("voided", "sold", "sold", 1, 3)
	f.wantStock("voided", phone, 1, 0)
}

// A bundle comes back as its parts, and the parts are what is scrapped.
func TestReturnRequestOfABundle(t *testing.T) {
	f := newRmaFixture(t, "RmaBundle")
	cup, tray := f.product("cup", 2, 20, nil), f.product("tray", 5, 10, nil)
	set := f.create("Product", m{"name": "tea set", "sku": "SET", "product_type": "bundle", "price": 40})
	f.madeOf(set, map[string]float64{cup: 4, tray: 1})
	invoice := f.invoiceOf(false, orderLine(set, 2, 40))
	f.wantStock("sold", cup, 12, 0)
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 2})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil))}})
	clerk.run("credit it", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})
	f.wantStock("one set back", cup, 16, 0)
	f.wantStock("one set back", tray, 9, 0)
	if f.accountNet("5200") != 13 {
		t.Fatalf("scrapped = %v, want the 13 one set cost", f.accountNet("5200"))
	}
}

// Goods sold by the case come back piece by piece. A piece costs a seventh of
// a case here, and the requests together credit what was paid, to the cent.
func TestReturnRequestOfGoodsSoldInPacks(t *testing.T) {
	f := newRmaFixture(t, "RmaPacks")
	pen := f.product("pen", 1, 50, m{"price": 2, "packaging": m{"additional_packages": []any{m{"package_name": "Case", "units_per_package": 7, "package_price": 10}}}})
	invoice := f.invoiceOf(true, m{"product_id": pen, "unit_of_measure": "case", "pack_quantity": 3})
	clerk := f.as(f.clerk)
	credited := 0.0
	for _, quantity := range []float64{5, 9, 7} {
		id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": quantity})
		clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(quantity-1, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil))}})
		closed := clerk.run("refund", "settleRmaRequest", m{"id": id, "outcome": "refund", "payment_account_id": f.bank})["request"].(m)
		credited += conv.ToFloat64(closed["credited_total"])
	}
	if math.Abs(credited-30) > 0.001 {
		t.Fatalf("credited %v, want the 30 that was paid", credited)
	}
	f.wantStock("all back but the broken ones", pen, 47, 0)
	clerk.refused("one more", "createRmaFromDocument", m{"invoice_id": invoice, "reason": "again", "lines": []any{m{"line": 0, "quantity": 1}}}, "only 0 of pen is left to return")
}

// Two people act on the same goods at once: one request gets the last units,
// and one settlement goes through.
func TestReturnRequestsAtOnce(t *testing.T) {
	f := newRmaFixture(t, "RmaRace")
	lamp := f.product("lamp", 4, 10, nil)
	invoice := f.invoiceOf(false, orderLine(lamp, 3, 20))
	together := func(n int, call func(i int) int) (ok int) {
		var wg sync.WaitGroup
		codes := make([]int, n)
		for i := range n {
			wg.Go(func() { codes[i] = call(i) })
		}
		wg.Wait()
		for _, code := range codes {
			if code == http.StatusOK {
				ok++
			}
		}
		return ok
	}
	clerk, manager := f.as(f.clerk), f.as(f.manager)
	ask := func(i int) int {
		code, _ := []*tradeFixture{clerk, manager}[i%2].post("createRmaFromDocument", m{"invoice_id": invoice, "reason": "broken", "lines": []any{m{"line": 0, "quantity": 2}}})
		return code
	}
	if ok := together(4, ask); ok != 1 {
		t.Fatalf("%d requests for 2 of 3 lamps went through, want 1", ok)
	}
	_, err := f.db.Exec(f.ctx, `DELETE FROM rma_items WHERE tenant_id = $1`, f.tenantID)
	f.must("forget them", err)
	id, items := f.approved(m{"invoice_id": invoice}, m{"line": 0, "quantity": 2})
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil))}})
	if ok := together(4, func(i int) int {
		code, _ := []*tradeFixture{clerk, manager}[i%2].post("settleRmaRequest", m{"id": id, "outcome": "credit_note"})
		return code
	}); ok != 4 {
		t.Fatalf("%d of 4 people settling at once got an answer", ok)
	}
	var notes, adjustments int
	f.must("count", f.db.QueryRow(f.ctx, `SELECT (SELECT COUNT(*) FROM invoices WHERE tenant_id = $1 AND invoice_type = 'credit_note'), (SELECT COUNT(*) FROM stock_adjustments WHERE tenant_id = $1)`, f.tenantID).Scan(&notes, &adjustments))
	if notes != 1 || adjustments != 1 {
		t.Fatalf("%d credit notes and %d adjustments, want 1 and 1", notes, adjustments)
	}
	f.wantStock("settled once", lamp, 8, 0)
	// A retry of a request whose answer was lost is the first one.
	own := uuid.NewString()
	body := m{"id": own, "invoice_id": invoice, "reason": "broken", "lines": []any{m{"line": 0, "quantity": 1}}}
	if first, again := clerk.run("ask", "createRmaFromDocument", body), clerk.run("ask again", "createRmaFromDocument", body); first["id"] != own || again["id"] != own || first["request_number"] != again["request_number"] {
		t.Fatalf("asked twice: %v and %v", first, again)
	}
}

// A request belongs to its company: another tenant neither sees nor moves it,
// and its own person cannot approve it.
func TestReturnRequestStaysInItsCompany(t *testing.T) {
	f := newRmaFixture(t, "RmaOwn")
	lamp := f.product("lamp", 4, 10, nil)
	invoice := f.invoiceOf(false, orderLine(lamp, 3, 20))
	clerk, other := f.as(f.clerk), f.as(f.other)
	id := conv.AsString(clerk.run("ask", "createRmaFromDocument", m{"invoice_id": invoice, "reason": "broken", "lines": []any{m{"line": 0, "quantity": 1}}})["id"])
	clerk.run("submit", "submitRmaRequest", m{"id": id})
	clerk.refused("approve my own", "approveRmaRequest", m{"id": id}, "you raised this")
	f.as(f.manager).run("approve", "approveRmaRequest", m{"id": id})
	line := f.items(id)[0]
	for name, body := range map[string]m{
		"getRmaSource":          {"id": id},
		"createRmaFromDocument": {"invoice_id": invoice, "reason": "mine", "lines": []any{m{"line": 0, "quantity": 1}}},
		"linkRmaDocument":       {"id": id, "invoice_id": invoice},
		"receiveRmaRequest":     {"id": id, "lines": []any{arrived(line, rmaPart(1, "new", "restock", nil))}},
		"settleRmaRequest":      {"id": id, "outcome": "credit_note"},
		"closeRmaRequest":       {"id": id, "reason": "mine"},
		"reopenRmaRequest":      {"id": id, "reason": "mine"},
	} {
		if code, out := other.post(name, body); code != http.StatusNotFound {
			t.Errorf("another tenant's %s = %d %v, want 404", name, code, out)
		}
	}
	if status := f.row("RmaRequest", id)["status"]; status != "approved" {
		t.Fatalf("status = %v", status)
	}
}

// A request written by hand is linked to the invoice later: its lines find
// theirs, and another customer's invoice is refused.
func TestReturnRequestLinkedLater(t *testing.T) {
	f := newRmaFixture(t, "RmaLink")
	lamp, desk := f.product("lamp", 4, 10, nil), f.product("desk", 30, 3, nil)
	invoice := f.invoiceOf(false, orderLine(desk, 1, 90), orderLine(lamp, 3, 20))
	id := f.create("RmaRequest", m{"reason": "too bright", "status": "approved", "customer_id": f.customer})
	f.create("RmaItem", m{"rma_request_id": id, "product_id": lamp, "product_name": "lamp", "quantity": 2})
	clerk := f.as(f.clerk)
	line := func() map[string]any {
		rows, err := f.port.ListData(f.scope, "RmaItem", m{"rma_request_id": id}, 10, 0)
		f.must("read the line", err)
		return rows[0]
	}
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(line(), rmaPart(2, "opened", "restock", nil))}})
	clerk.refused("settle without a document", "settleRmaRequest", m{"id": id, "outcome": "credit_note"}, "link the sale or invoice")
	mine := f.customer
	f.customer = f.create("Customer", m{"full_name": "Somebody else"})
	theirs := f.invoiceOf(false, orderLine(lamp, 2, 20))
	f.customer = mine
	clerk.refused("link another customer's", "linkRmaDocument", m{"id": id, "invoice_id": theirs}, "another customer's")
	linked := clerk.run("link it", "linkRmaDocument", m{"id": id, "invoice_id": invoice})
	if conv.AsString(linked["invoice_id"]) != invoice || conv.ToFloat64(line()["source_line"]) != 1 {
		t.Fatalf("linked = %v, line %v", linked, line())
	}
	clerk.run("settle", "settleRmaRequest", m{"id": id, "outcome": "credit_note"})
	f.wantStock("settled", lamp, 7, 0)
}
