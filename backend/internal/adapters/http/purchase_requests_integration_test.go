//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func (a *buyingApp) request(by caller, lines ...any) string {
	a.t.Helper()
	made := a.entity(http.StatusCreated, by, http.MethodPost, "/PurchaseRequest", map[string]any{
		"warehouse_id": a.warehouseID, "needed_by": "2027-01-15", "notes": "For the new shelf", "items": lines,
	})
	return made["id"].(string)
}

func (a *buyingApp) requestStatus(id string) string {
	a.t.Helper()
	var status string
	if err := a.db.QueryRow(a.ctx, `SELECT status FROM purchase_requests WHERE id = $1`, id).Scan(&status); err != nil {
		a.t.Fatal(err)
	}
	return status
}

func TestPurchaseRequestBecomesOrders(t *testing.T) {
	a := newBuyingApp(t)
	cola, rolls, paperCo := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 12}), a.product("Till rolls"), a.vendor("Paper Co")
	a.entity(http.StatusCreated, caller{}, http.MethodPost, "/VendorItem", map[string]any{
		"vendor_id": a.vendorID, "product_id": cola, "unit_price": 25, "unit_of_measure": "Case",
	})
	asker, buyer := caller{role: "sales_rep"}, caller{role: "inventory_staff"}
	id := a.request(asker, map[string]any{"product_id": cola, "quantity": 30, "purchase_order_id": "forged"}, map[string]any{"product_id": rolls, "quantity": 5})
	if n := a.number(`SELECT count(*)::float8 FROM purchase_requests WHERE id = $1 AND request_number = 'PR-000001' AND status = 'submitted'
		AND items -> 0 ->> 'description' = 'Cola' AND items::text NOT LIKE '%forged%'`, id); n != 1 {
		t.Fatal("the request was not stored as asked")
	}
	lines := []any{map[string]any{"line": 0, "supplier_id": a.vendorID}, map[string]any{"line": 1, "supplier_id": paperCo, "quantity": 6}}
	order := map[string]any{"purchase_request_id": id, "lines": lines}
	a.call(http.StatusForbidden, asker, "orderPurchaseRequest", order)

	// One line first: the request stays open for the rest.
	part := a.call(http.StatusOK, buyer, "orderPurchaseRequest", map[string]any{"purchase_request_id": id, "lines": lines[:1]})
	if part["status"] != "submitted" || len(rowsOf(t, part, "orders")) != 1 {
		t.Fatalf("part = %v", part)
	}
	// 30 pieces are three cases of 12 at the listed 25.
	if n := a.number(`SELECT count(*)::float8 FROM purchase_orders p JOIN purchase_order_items i ON i.purchase_order_id = p.id
		WHERE p.company_id = $1 AND p.status = 'draft' AND p.warehouse_id = $2 AND p.expected_at::date = '2027-01-15' AND p.notes LIKE 'From request PR-000001%'
		AND i.pack_quantity = 3 AND i.quantity = 36 AND i.line_total = 75`, a.companyID, a.warehouseID); n != 1 {
		t.Fatal("the order does not carry the request")
	}
	a.call(http.StatusConflict, buyer, "orderPurchaseRequest", order)
	a.exec(`UPDATE purchase_requests SET items = items #- '{0,order_number}' WHERE id = $1`, id)
	a.call(http.StatusConflict, buyer, "orderPurchaseRequest", order)
	if n := a.draftOrders(); n != 1 {
		t.Fatalf("retry with a missing order number left %v draft orders, want 1", n)
	}
	a.entity(http.StatusConflict, asker, http.MethodPut, "/PurchaseRequest/"+id, map[string]any{"items": []any{map[string]any{"product_id": cola, "quantity": 1}}})
	a.call(http.StatusConflict, asker, "decidePurchaseRequest", map[string]any{"purchase_request_id": id, "action": "cancel"})

	rest := a.call(http.StatusOK, buyer, "orderPurchaseRequest", map[string]any{"purchase_request_id": id, "lines": lines[1:]})
	if rest["status"] != "ordered" || a.requestStatus(id) != "ordered" {
		t.Fatalf("rest = %v", rest)
	}
	again := a.call(http.StatusOK, buyer, "orderPurchaseRequest", order)
	if len(rowsOf(t, again, "orders")) != 2 || a.draftOrders() != 2 {
		t.Fatalf("a repeat ordered again: %v", again)
	}
	a.entity(http.StatusConflict, asker, http.MethodPut, "/PurchaseRequest/"+id, map[string]any{"notes": "More"})

	// Reopening takes an order that will not come.
	reopen := map[string]any{"purchase_request_id": id, "action": "reopen"}
	a.call(http.StatusConflict, buyer, "decidePurchaseRequest", reopen)
	a.exec(`UPDATE purchase_orders SET status = 'cancelled' WHERE company_id = $1 AND supplier_id = $2`, a.companyID, paperCo)
	a.call(http.StatusForbidden, asker, "decidePurchaseRequest", reopen)
	a.call(http.StatusOK, buyer, "decidePurchaseRequest", reopen)
	if n := a.number(`SELECT count(*)::float8 FROM purchase_requests WHERE id = $1 AND status = 'submitted' AND decided_by IS NULL
		AND items -> 0 ? 'purchase_order_id' AND NOT items -> 1 ? 'purchase_order_id'`, id); n != 1 {
		t.Fatal("reopening did not free only the cancelled line")
	}
	assertTenantSeesNothing(t, a, uuid.NewString(), "purchase_requests")
}

func TestPurchaseRequestRules(t *testing.T) {
	a := newBuyingApp(t)
	cola, north := a.product("Cola"), a.warehouse("North")
	asker, buyer := caller{role: "sales_rep"}, caller{role: "inventory_staff"}
	refused := func(body map[string]any) {
		t.Helper()
		a.entity(http.StatusUnprocessableEntity, asker, http.MethodPost, "/PurchaseRequest", body)
	}
	refused(map[string]any{"items": []any{}})
	refused(map[string]any{"items": []any{map[string]any{"description": "Something", "quantity": 1}}})
	refused(map[string]any{"items": []any{map[string]any{"product_id": cola, "quantity": 0}}})
	refused(map[string]any{"items": []any{map[string]any{"product_id": uuid.NewString(), "quantity": 1}}})
	refused(map[string]any{"warehouse_id": uuid.NewString(), "items": []any{map[string]any{"product_id": cola, "quantity": 1}}})
	refused(map[string]any{"needed_by": "soon", "items": []any{map[string]any{"product_id": cola, "quantity": 1}}})

	line := map[string]any{"product_id": cola, "quantity": 2}
	id := a.request(asker, line)
	a.entity(http.StatusOK, asker, http.MethodPut, "/PurchaseRequest/"+id, map[string]any{"items": []any{map[string]any{"product_id": cola, "quantity": 7}}})
	a.entity(http.StatusForbidden, asker, http.MethodPut, "/PurchaseRequest/"+id, map[string]any{"status": "ordered"})
	decide := func(want int, by caller, id, action, reason string) {
		t.Helper()
		a.call(want, by, "decidePurchaseRequest", map[string]any{"purchase_request_id": id, "action": action, "reason": reason})
	}
	decide(http.StatusForbidden, asker, id, "decline", "No")
	decide(http.StatusForbidden, caller{role: "sales_rep", user: "someone-else"}, id, "cancel", "")
	decide(http.StatusUnprocessableEntity, buyer, id, "decline", "")
	decide(http.StatusForbidden, caller{role: "inventory_staff", branches: []string{north}}, id, "decline", "Not ours")
	decide(http.StatusOK, buyer, id, "decline", "Enough in stock")
	if n := a.number(`SELECT count(*)::float8 FROM purchase_requests WHERE id = $1 AND status = 'declined' AND decided_by = 'it-inventory_staff'
		AND decided_at IS NOT NULL AND decision_reason = 'Enough in stock'`, id); n != 1 {
		t.Fatal("the decision was not recorded")
	}
	a.call(http.StatusConflict, buyer, "orderPurchaseRequest", map[string]any{"purchase_request_id": id, "lines": []any{map[string]any{"line": 0, "supplier_id": a.vendorID}}})
	decide(http.StatusConflict, buyer, id, "decline", "Again")

	own := a.request(asker, line)
	decide(http.StatusOK, asker, own, "cancel", "")
	if a.requestStatus(own) != "cancelled" {
		t.Fatal("one's own request was not cancelled")
	}

	// Another branch's buyer does not order it, or see that it exists.
	open := a.request(asker, line)
	order := map[string]any{"purchase_request_id": open, "lines": []any{map[string]any{"line": 0, "supplier_id": a.vendorID}}}
	a.call(http.StatusNotFound, caller{role: "inventory_staff", branches: []string{north}}, "orderPurchaseRequest", order)

	// Two buyers at once: one order.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { a.send(a.functionsRouter, buyer, http.MethodPost, "/orderPurchaseRequest", order) })
	}
	wg.Wait()
	if a.draftOrders() != 1 || a.requestStatus(open) != "ordered" {
		t.Fatalf("%v orders, request %s; want one order", a.draftOrders(), a.requestStatus(open))
	}
}
