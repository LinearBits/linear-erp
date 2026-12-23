//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (a *buyingApp) orderLine(orderID string) map[string]any {
	a.t.Helper()
	row := map[string]any{}
	var unit *string
	var size, count, price *float64
	var quantity, unitPrice, total, received float64
	var id string
	if err := a.db.QueryRow(a.ctx, `SELECT id, unit_of_measure, units_per_pack::float8, pack_quantity::float8, pack_price::float8,
		quantity::float8, unit_price::float8, line_total::float8, COALESCE(received_quantity, 0)::float8 FROM purchase_order_items WHERE purchase_order_id=$1`, orderID).
		Scan(&id, &unit, &size, &count, &price, &quantity, &unitPrice, &total, &received); err != nil {
		a.t.Fatal(err)
	}
	row["id"], row["quantity"], row["unit_price"], row["line_total"], row["received"] = id, quantity, unitPrice, total, received
	if unit != nil {
		row["unit"] = *unit
	}
	if size != nil && count != nil && price != nil {
		row["size"], row["packs"], row["price"] = *size, *count, *price
	}
	return row
}

// A case of 7 at 10.00 is bought by the case and held by the piece: every
// document says cases, stock says pieces, and the money is cases times the
// price of one, never a rounded price per piece.
func TestBuyingInPacks(t *testing.T) {
	a := newBuyingApp(t)
	buyer := caller{role: "tenant_admin"}
	product := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 7, "package_barcode": "CASE-7"})

	units := a.call(http.StatusOK, buyer, "getItemUnits", map[string]any{"items": []any{map[string]any{"product_id": product}}})
	listed, _ := units["items"].([]any)
	if len(listed) != 1 {
		t.Fatalf("units = %v", units)
	}
	names := map[string]any{}
	for _, u := range listed[0].(map[string]any)["units"].([]any) {
		unit := u.(map[string]any)
		names[unit["name"].(string)] = unit["units"]
	}
	if names["Case"] != 7.0 || names["Dozen"] != 12.0 {
		t.Fatalf("a product is entered in its own packs and the system's units: %v", names)
	}
	if found := a.call(http.StatusOK, buyer, "lookupBarcode", map[string]any{"barcode": "CASE-7"}); found["matches"].([]any)[0].(map[string]any)["pack_units"] != 7.0 {
		t.Fatalf("scanning the case = %v", found)
	}

	price := a.entity(http.StatusCreated, buyer, http.MethodPost, "/VendorItem/", map[string]any{
		"vendor_id": a.vendorID, "product_id": product, "unit_price": 10, "currency": "USD", "unit_of_measure": "case",
	})
	if price["unit_of_measure"] != "Case" || price["units_per_pack"] != 7.0 {
		t.Fatalf("price per case = %v", price)
	}
	a.entity(http.StatusConflict, buyer, http.MethodPost, "/VendorItem/", map[string]any{
		"vendor_id": a.vendorID, "product_id": product, "unit_price": 11, "currency": "USD", "unit_of_measure": "Case",
	})
	a.entity(http.StatusCreated, buyer, http.MethodPost, "/VendorItem/", map[string]any{
		"vendor_id": a.vendorID, "product_id": product, "unit_price": 2, "currency": "USD",
	})

	order := uuid.NewString()
	a.entity(http.StatusCreated, buyer, http.MethodPost, "/PurchaseOrder/", map[string]any{
		"id": order, "supplier_id": a.vendorID, "currency": "USD",
		"items": []any{map[string]any{"product_id": product, "unit_of_measure": "Case", "pack_quantity": 100}},
	})
	line := a.orderLine(order)
	if line["quantity"] != 700.0 || line["packs"] != 100.0 || line["price"] != 10.0 || line["line_total"] != 1000.0 {
		t.Fatalf("100 cases of 7 at 10 = %v", line)
	}
	if total := a.number(`SELECT total::float8 FROM purchase_orders WHERE id=$1`, order); total != 1000 {
		t.Fatalf("order total = %v", total)
	}
	lineID := line["id"].(string)
	a.entity(http.StatusUnprocessableEntity, buyer, http.MethodPatch, "/PurchaseOrderItem/"+lineID, map[string]any{"quantity": 3})
	a.entity(http.StatusOK, buyer, http.MethodPatch, "/PurchaseOrderItem/"+lineID, map[string]any{"pack_quantity": 50})
	if line = a.orderLine(order); line["quantity"] != 350.0 || line["line_total"] != 500.0 {
		t.Fatalf("50 cases = %v", line)
	}
	a.entity(http.StatusOK, buyer, http.MethodPatch, "/PurchaseOrderItem/"+lineID, map[string]any{"pack_quantity": 100})
	a.exec(`UPDATE purchase_orders SET status='approved', approved_at=now() WHERE id=$1`, order)

	// The case becomes one of 8: what was ordered stays in cases of 7.
	a.exec(`UPDATE products SET packaging = jsonb_set(packaging, '{additional_packages,0,units_per_package}', '8') WHERE id=$1`, product)
	receive := func(want int, receipt string, line map[string]any) map[string]any {
		t.Helper()
		line["po_line_id"] = lineID
		return a.call(want, buyer, "receivePurchaseOrder", map[string]any{
			"purchase_order_id": order, "receipt_id": receipt, "warehouse_id": a.warehouseID, "lines": []any{line},
		})
	}
	first := uuid.NewString()
	forty := func() map[string]any {
		return map[string]any{"unit_of_measure": "Case", "pack_quantity": 40, "quantity": 280}
	}
	receive(http.StatusConflict, first, map[string]any{"unit_of_measure": "Case", "pack_quantity": 40, "quantity": 320})
	if out := receive(http.StatusOK, first, forty()); out["total"] != 400.0 {
		t.Fatalf("40 cases = %v", out)
	}
	if again := receive(http.StatusOK, first, forty()); again["already_received"] != true {
		t.Fatalf("the same receipt again = %v", again)
	}
	if got := a.onHand(product, a.warehouseID); got != 280 {
		t.Fatalf("stock after 40 cases = %v pieces", got)
	}

	// The last 60 cases can only arrive once.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() {
			rec, _ := a.send(a.functionsRouter, buyer, http.MethodPost, "/receivePurchaseOrder", map[string]any{
				"purchase_order_id": order, "receipt_id": uuid.NewString(), "warehouse_id": a.warehouseID,
				"lines": []any{map[string]any{"po_line_id": lineID, "unit_of_measure": "Case", "pack_quantity": 60}},
			})
			codes[i] = rec.Code
		})
	}
	wg.Wait()
	if (codes[0] == http.StatusOK) == (codes[1] == http.StatusOK) {
		t.Fatalf("two receipts of the last 60 cases = %v, want one", codes)
	}
	if got := a.onHand(product, a.warehouseID); got != 700 {
		t.Fatalf("stock = %v, want 700 pieces", got)
	}
	if billed := a.number(`SELECT SUM(total)::float8 FROM invoices WHERE goods_receipt_id IN (SELECT id FROM goods_receipts WHERE purchase_order_id=$1)`, order); billed != 1000 {
		t.Fatalf("bills add up to %v, want 1000", billed)
	}
	if packed := a.number(`SELECT SUM((items->0->>'pack_quantity')::numeric * (items->0->>'pack_price')::numeric)::float8 FROM invoices WHERE goods_receipt_id IN (SELECT id FROM goods_receipts WHERE purchase_order_id=$1)`, order); packed != 1000 {
		t.Fatalf("the bills say cases: %v", packed)
	}
	// Stock is carried at 1.4286 a piece; what the supplier is owed is not.
	if posted := a.number(`SELECT SUM(l.credit)::float8 FROM journals j JOIN transaction_ledgers l ON l.journal_id=j.id JOIN chart_of_accounts c ON c.id=l.account_id
		WHERE j.tenant_id=$1 AND c.account_code='2010' AND j.status='posted'`, a.tenantID); posted != 1000 {
		t.Fatalf("goods received not invoiced = %v, want 1000", posted)
	}

	// Sending 7 pieces back takes 10.00 off the first bill.
	a.call(http.StatusOK, buyer, "returnToSupplier", map[string]any{
		"receipt_id": first, "return_id": uuid.NewString(), "reason": "Damaged",
		"lines": []any{map[string]any{"po_line_id": lineID, "quantity": 7}},
	})
	if got := a.onHand(product, a.warehouseID); got != 693 {
		t.Fatalf("stock after the return = %v", got)
	}
	if billed := a.number(`SELECT total::float8 FROM invoices WHERE goods_receipt_id=$1`, first); billed != 390 {
		t.Fatalf("the bill after the return = %v, want 390", billed)
	}
	if left := a.number(`SELECT (items->0->>'pack_quantity')::float8 FROM invoices WHERE goods_receipt_id=$1`, first); left != 39 {
		t.Fatalf("the bill says %v cases, want 39", left)
	}
}

// Another company neither sees a product's packs nor buys in them.
func TestPacksStayInTheirCompany(t *testing.T) {
	a := newBuyingApp(t)
	product := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 7})
	b := newBuyingApp(t)
	if out := b.call(http.StatusOK, caller{}, "getItemUnits", map[string]any{"items": []any{map[string]any{"product_id": product}}}); len(out["items"].([]any)) != 0 {
		t.Fatalf("another tenant sees the packs: %v", out)
	}
	rec, _ := b.send(b.entities, caller{}, http.MethodPost, "/PurchaseOrder/", map[string]any{
		"supplier_id": b.vendorID, "currency": "USD", "items": []any{map[string]any{"product_id": product, "unit_of_measure": "Case", "pack_quantity": 1}},
	})
	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("ordering another tenant's product = %d %s", rec.Code, rec.Body.String())
	}
}

// A delivery without an order is entered by the case, and a count adds loose
// pieces to the cases counted.
func TestQuickReceiveAndCountInPacks(t *testing.T) {
	a := newBuyingApp(t)
	manager := caller{}
	product := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 7})
	receipt := uuid.NewString()
	delivery := map[string]any{
		"receipt_id": receipt, "supplier_id": a.vendorID, "warehouse_id": a.warehouseID,
		"lines": []any{map[string]any{"product_id": product, "unit_of_measure": "Case", "pack_quantity": 3, "pack_cost": 10}},
	}
	if out := a.call(http.StatusOK, manager, "quickReceive", delivery); out["total"] != 30.0 {
		t.Fatalf("3 cases at 10 = %v", out)
	}
	if again := a.call(http.StatusOK, manager, "quickReceive", delivery); again["already_received"] != true || a.onHand(product, a.warehouseID) != 21 {
		t.Fatalf("the same delivery again = %v, stock %v", again, a.onHand(product, a.warehouseID))
	}
	changed := map[string]any{"receipt_id": receipt, "supplier_id": a.vendorID, "warehouse_id": a.warehouseID,
		"lines": []any{map[string]any{"product_id": product, "unit_of_measure": "Case", "pack_quantity": 3, "pack_cost": 11}}}
	if rec, _ := a.send(a.functionsRouter, manager, http.MethodPost, "/quickReceive", changed); rec.Code != http.StatusConflict {
		t.Fatalf("another cost under the same receipt = %d %s", rec.Code, rec.Body.String())
	}

	count := func(want int, line map[string]any) {
		t.Helper()
		line["product_id"] = product
		a.call(want, manager, "createStockCount", map[string]any{
			"id": uuid.NewString(), "warehouse_id": a.warehouseID, "items": []any{line},
		})
	}
	count(http.StatusConflict, map[string]any{"unit_of_measure": "Case", "pack_quantity": 2, "loose_quantity": 3, "counted_quantity": 14})
	count(http.StatusOK, map[string]any{"unit_of_measure": "Case", "pack_quantity": 2, "loose_quantity": 3})
	if counted := a.number(`SELECT counted_quantity::float8 FROM stock_count_items WHERE tenant_id=$1 AND product_id=$2 AND pack_quantity=2 AND units_per_pack=7`, a.tenantID, product); counted != 17 {
		t.Fatalf("2 cases and 3 pieces = %v", counted)
	}
}

// Goods entered in packs and all sent back leave nothing owed for them: the
// return takes off what the receipt posted, to the cent.
func TestPacksSentBackClearWhatTheReceiptPosted(t *testing.T) {
	a := newBuyingApp(t)
	product := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 3})
	receipt := uuid.NewString()
	a.call(http.StatusOK, caller{}, "quickReceive", map[string]any{
		"receipt_id": receipt, "supplier_id": a.vendorID, "warehouse_id": a.warehouseID,
		"lines": []any{map[string]any{"product_id": product, "unit_of_measure": "Case", "pack_quantity": 5, "pack_cost": 0.051}},
	})
	a.call(http.StatusOK, caller{role: "tenant_admin"}, "returnToSupplier", map[string]any{
		"receipt_id": receipt, "return_id": uuid.NewString(), "reason": "Damaged",
		"lines": []any{map[string]any{"line": 0, "product_id": product, "quantity": 15}},
	})
	if owed := a.number(`SELECT SUM(l.credit - l.debit)::float8 FROM journals j JOIN transaction_ledgers l ON l.journal_id=j.id JOIN chart_of_accounts c ON c.id=l.account_id
		WHERE j.tenant_id=$1 AND c.account_code='2010' AND j.status='posted'`, a.tenantID); owed != 0 {
		t.Fatalf("goods received not invoiced after everything went back = %v, want 0", owed)
	}
}
