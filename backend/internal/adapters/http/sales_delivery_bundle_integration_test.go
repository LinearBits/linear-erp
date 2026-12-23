//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// madeOf lists what a product is made of, in place of what it was.
func (f *tradeFixture) madeOf(product string, parts map[string]float64) {
	f.t.Helper()
	_, err := f.db.Exec(f.ctx, `DELETE FROM product_components WHERE product_id = $1`, product)
	f.must("clear the parts", err)
	for part, quantity := range parts {
		_, err := f.db.Exec(f.ctx, `INSERT INTO product_components (tenant_id, company_id, product_id, component_product_id, quantity)
			VALUES ($1::uuid, $2, $3, $4, $5)`, f.tenantID, f.companyID, product, part, quantity)
		f.must("add a part", err)
	}
}

// A box made of other goods is delivered, invoiced and credited by its parts,
// as they were when it was sent, whatever the box is made of since.
func TestABundleIsDeliveredByItsParts(t *testing.T) {
	f := newTradeFixture(t, "BundleDelivery")
	crate := f.product("crate", 3, 10, nil)
	milk := f.product("milk", 1, 0, m{"track_batches": true})
	f.receiveBatches(milk, 1, map[string]float64{"M1": 4, "M2": 5})
	box := f.product("box", 0, 0, m{"product_type": "bundle"})
	parts := map[string]float64{crate: 2, milk: 1.5}
	f.madeOf(box, parts)
	batches := func(step string, m1, m2 float64) {
		t.Helper()
		var got [2]float64
		f.must(step, f.db.QueryRow(f.ctx, `SELECT SUM(quantity) FILTER (WHERE batch_number = 'M1')::float8, SUM(quantity) FILTER (WHERE batch_number = 'M2')::float8
			FROM batches WHERE product_id = $1`, milk).Scan(&got[0], &got[1]))
		if got != [2]float64{m1, m2} {
			t.Fatalf("%s: batches hold %v, want %v and %v", step, got, m1, m2)
		}
	}
	holds := func(step string, crates, crateHeld, milks, milkHeld float64) {
		t.Helper()
		f.wantStock(step, crate, crates, crateHeld)
		f.wantStock(step, milk, milks, milkHeld)
	}
	order := f.order(true, nil, orderLine(box, 3, 20), orderLine(crate, 1, 10))
	holds("confirmed", 10, 7, 9, 4.5)
	if line := fulfilmentLine(f.fulfilment(order), 0); line["set_aside"] != 3.0 || line["waiting"] != 0.0 {
		t.Fatalf("confirmed = %v, want 3 boxes set aside", line)
	}

	one := func(step string) any {
		t.Helper()
		return f.run(step, "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 1}}})["delivery_id"]
	}
	first := one("send a box")
	holds("sent a box", 8, 5, 7.5, 3)
	batches("sent a box", 2.5, 5)
	f.books("sent a box", -7.5, 7.5, 0)
	billed := f.run("invoice it", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 1}}})
	holds("invoiced a box", 8, 5, 7.5, 3)
	f.books("invoiced a box", -7.5, 0, 7.5)

	second := one("send another")
	f.books("sent another", -15, 7.5, 7.5)
	rest := f.run("invoice the rest", "invoiceSalesOrder", m{"sales_order_id": order})
	holds("invoiced all", 3, 0, 4.5, 0)
	batches("invoiced all", 0, 4.5)
	f.books("invoiced all", -25.5, 0, 25.5)

	f.madeOf(box, map[string]float64{crate: 5})
	note := f.run("credit two boxes", "issueCreditNote", m{"invoice_id": rest["invoice_id"], "reason": "came back", "lines": []any{
		m{"line": 0, "quantity": 2, "restock": true},
	}})
	holds("credited", 7, 0, 7.5, 0)
	batches("credited", 2.5, 5)
	f.books("credited", -10.5, 0, 10.5)

	f.madeOf(box, parts)
	f.voidInvoice(note["credit_note_id"])
	f.voidInvoice(rest["invoice_id"])
	f.voidInvoice(billed["invoice_id"])
	f.books("voided", -15, 15, 0)
	for _, delivery := range []any{first, second} {
		f.run("cancel", "cancelSalesDelivery", m{"delivery_id": delivery, "reason": "wrong boxes"})
	}
	holds("cancelled", 10, 7, 9, 4.5)
	batches("cancelled", 4, 5)
	f.books("cancelled", 0, 0, 0)
}

// An order of boxes waits for the part there is least of, in whole boxes, and
// is topped up when that part arrives. A box leaves from its order's warehouse.
func TestABundleWaitsForItsScarcestPart(t *testing.T) {
	f := newTradeFixture(t, "BundleBackorder")
	f.create("Warehouse", m{"name": "Depot", "code": "DEPOT", "is_active": true})
	crate := f.product("crate", 3, 3, m{"allow_negative_stock": false})
	lid := f.product("lid", 1, 1, m{"allow_negative_stock": false})
	box := f.product("box", 0, 0, m{"product_type": "bundle"})
	f.madeOf(box, map[string]float64{crate: 2, lid: 1})
	f.setting("allow_backorders", "true")
	order := f.order(true, m{"warehouse_id": f.warehouse}, orderLine(box, 2, 20))
	waits := func(step string, waiting float64) {
		t.Helper()
		out := f.fulfilment(order)
		if line := fulfilmentLine(out, 0); line["waiting"] != waiting || out["has_backorder"] != (waiting > 0) {
			t.Fatalf("%s: waiting %v, flagged %v, want %v", step, line["waiting"], out["has_backorder"], waiting)
		}
	}
	arrives := func(part string, quantity float64) {
		t.Helper()
		f.receive(part, f.warehouse, quantity, 1)
		f.must("top up", f.sales.(interface {
			TopUpBackorders(ctx context.Context, companyID, productID string) error
		}).TopUpBackorders(f.scope, f.companyID, part))
	}
	waits("confirmed short", 1)
	arrives(lid, 1)
	waits("crates still short", 1)
	arrives(crate, 1)
	waits("everything arrived", 0)
	f.run("send them", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true})
	f.wantStock("sent", crate, 0, 0)
	f.wantStock("sent", lid, 0, 0)
}

// The pick list of a delivery names the parts of its boxes: as the box is made
// now until it is sent, and as it was sent after that.
func TestDeliveryListsTheBundlesParts(t *testing.T) {
	f := newTradeFixture(t, "BundleParts")
	crate := f.product("crate", 3, 20, m{"sku": "CR-1"})
	lid := f.product("lid", 1, 20, nil)
	box := f.product("box", 0, 0, m{"product_type": "bundle"})
	f.madeOf(box, map[string]float64{crate: 2})
	order := f.order(true, nil, orderLine(crate, 4, 10), orderLine(box, 3, 20))
	d := f.run("pick", "createSalesDelivery", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 4}, m{"line": 1, "quantity": 2}}})["delivery_id"]
	parts := func(step string, want ...m) {
		t.Helper()
		got := conv.ExtractItems(f.run(step, "getSalesDeliveryParts", m{"delivery_id": d})["parts"])
		if len(got) != len(want) {
			t.Fatalf("%s: parts = %v, want %v", step, got, want)
		}
		for i, row := range got {
			for key, value := range want[i] {
				if part := row.(map[string]any); part[key] != value {
					t.Fatalf("%s: part %d has %s %v, want %v", step, i, key, part[key], value)
				}
			}
		}
	}
	parts("picking", m{"line": 1.0, "product_id": crate, "name": "crate", "sku": "CR-1", "quantity": 4.0})
	f.madeOf(box, map[string]float64{lid: 3})
	parts("the box changed", m{"line": 1.0, "product_id": lid, "name": "lid", "quantity": 6.0})
	f.run("send", "dispatchSalesDelivery", m{"delivery_id": d})
	f.madeOf(box, map[string]float64{crate: 9})
	parts("sent", m{"line": 1.0, "product_id": lid, "name": "lid", "quantity": 6.0})
	f.wantStock("sent", lid, 14, 0)
	newTradeFixture(t, "Stranger").refused("read", "getSalesDeliveryParts", m{"delivery_id": d}, "not found")
}

// An order in cases is delivered and invoiced in single units. The delivery
// says how many cases that is when it is a whole number of them, never what a
// case sells for, and the invoice keeps the price of the case.
func TestAnOrderInPacksIsDeliveredInUnits(t *testing.T) {
	f := newTradeFixture(t, "PackDelivery")
	cola := f.product("cola", 1, 100, nil)
	line := orderLine(cola, 24, 0)
	delete(line, "unit_price")
	line["unit_of_measure"], line["units_per_pack"], line["pack_quantity"], line["pack_price"] = "Case", 12, 2, 25
	order := f.order(true, nil, line)
	f.wantStock("confirmed", cola, 100, 24)
	if got := fulfilmentLine(f.fulfilment(order), 0); got["ordered"] != 24.0 || got["unit_of_measure"] != "" {
		t.Fatalf("fulfilment = %v, want 24 of the product's own unit", got)
	}
	deliver := func(quantity float64) m {
		t.Helper()
		id := f.run("deliver", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": quantity}}})["delivery_id"]
		return conv.ExtractItems(f.row("SalesDelivery", conv.AsString(id))["items"])[0].(map[string]any)
	}
	if got := deliver(12); got["quantity"] != 12.0 || got["pack_quantity"] != 1.0 || got["unit_of_measure"] != "Case" || got["pack_price"] != nil || got["unit_price"] != nil {
		t.Fatalf("one case = %v", got)
	}
	if got := deliver(5); got["quantity"] != 5.0 || got["pack_quantity"] != nil || got["unit_of_measure"] != nil {
		t.Fatalf("five cans = %v, want no case named", got)
	}
	invoice := f.row("Invoice", conv.AsString(f.run("invoice", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]))
	billed := conv.ExtractItems(invoice["items"])[0].(map[string]any)
	if conv.ToFloat64(billed["pack_quantity"]) != 2 || conv.ToFloat64(billed["pack_price"]) != 25 || conv.ToFloat64(invoice["subtotal"]) != 50 {
		t.Fatalf("invoice = %v with %v, want 2 cases at 25", invoice["subtotal"], billed)
	}
	f.wantStock("invoiced", cola, 76, 0)
}

// A box whose parts changed between two deliveries and the invoice comes back
// as what each unit was made of, never twice, whichever note brings it back.
func TestABundleChangedBetweenDeliveriesComesBackAsItLeft(t *testing.T) {
	f := newTradeFixture(t, "BundleRecipes")
	crate := f.product("crate", 3, 20, nil)
	lid := f.product("lid", 1, 20, nil)
	box := f.product("box", 0, 0, m{"product_type": "bundle"})
	f.madeOf(box, map[string]float64{crate: 2})
	order := f.order(true, nil, orderLine(box, 3, 20))
	send := func(step string) {
		t.Helper()
		f.run(step, "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 1}}})
	}
	holds := func(step string, crates, lids float64) {
		t.Helper()
		f.wantStock(step, crate, crates, 0)
		f.wantStock(step, lid, lids, 0)
	}
	send("two crates")
	f.madeOf(box, map[string]float64{crate: 1, lid: 1})
	send("a crate and a lid")
	f.madeOf(box, map[string]float64{lid: 4})
	invoice := f.run("invoice, shipping four lids", "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
	holds("invoiced", 17, 15)
	f.books("invoiced", -14, 0, 14)

	f.madeOf(box, map[string]float64{crate: 9})
	credit := func(step string, quantity float64) any {
		t.Helper()
		return f.run(step, "issueCreditNote", m{"invoice_id": invoice, "reason": "came back", "lines": []any{m{"line": 0, "quantity": quantity, "restock": true}}})["credit_note_id"]
	}
	credit("one box back", 1)
	two := credit("the other two", 2)
	holds("all back", 20, 20)
	f.books("all back", 0, 0, 0)
	f.voidInvoice(two)
	credit("the other two again", 2)
	holds("all back again", 20, 20)
	f.books("all back again", 0, 0, 0)
}
