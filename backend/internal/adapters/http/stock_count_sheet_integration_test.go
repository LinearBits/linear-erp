//go:build integration

package http_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// countRoom is a company with goods to count.
type countRoom struct {
	*buyingApp
	stock inventoryservice.Service
	scope context.Context
}

func newCountRoom(t *testing.T) *countRoom {
	a := newBuyingApp(t)
	return &countRoom{buyingApp: a, stock: inventoryservice.NewService(a.deps),
		scope: tenant.WithScope(a.ctx, tenant.Scope{TenantID: a.tenantID, CompanyID: a.companyID, UserID: "it-goods", Role: "manager"})}
}

func (r *countRoom) item(name string, tracking map[string]bool) string {
	r.t.Helper()
	id := r.product(name)
	r.exec(`UPDATE products SET track_inventory = TRUE, cost_price = 2, track_serial_numbers = $2, track_batches = $3 WHERE id = $1`, id, tracking["serial"], tracking["batch"])
	return id
}

// move books goods the way a receipt or a sale does.
func (r *countRoom) move(kind string, item inventorytypes.StockUpdateItem) {
	r.t.Helper()
	item.WarehouseID = r.warehouseID
	if item.QuantityChange > 0 {
		item.UnitCost = 2
	}
	if _, err := r.stock.AtomicStockUpdate(r.scope, inventorytypes.AtomicStockUpdateRequest{
		MovementType: kind, ReferenceType: kind, ReferenceID: uuid.NewString(), Items: []inventorytypes.StockUpdateItem{item},
	}); err != nil {
		r.t.Fatalf("%s: %v", kind, err)
	}
}

func (r *countRoom) serials(status, product string, serials ...string) {
	for _, serial := range serials {
		r.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, serial, status, warehouse_id)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6)`, r.tenantID, r.companyID, product, serial, status, r.warehouseID)
	}
}

func (r *countRoom) start(by caller, extra map[string]any) string {
	r.t.Helper()
	body := map[string]any{"id": uuid.NewString(), "warehouse_id": r.warehouseID, "count_type": "full_count"}
	for k, v := range extra {
		body[k] = v
	}
	return r.call(http.StatusOK, by, "startStockCount", body)["stock_count_id"].(string)
}

func (r *countRoom) save(by caller, count string, line map[string]any) map[string]any {
	r.t.Helper()
	out := r.call(http.StatusOK, by, "saveStockCountLines", map[string]any{"stock_count_id": count, "lines": []any{line}})
	return out["lines"].([]any)[0].(map[string]any)
}

func (r *countRoom) saved(by caller, count string, line map[string]any) map[string]any {
	r.t.Helper()
	out := r.save(by, count, line)
	if out["status"] != "saved" {
		r.t.Fatalf("save %v = %v", line, out)
	}
	stored, _ := out["line"].(map[string]any)
	return stored
}

func (r *countRoom) sheet(by caller, count string, extra map[string]any) map[string]map[string]any {
	r.t.Helper()
	body := map[string]any{"stock_count_id": count}
	for k, v := range extra {
		body[k] = v
	}
	lines := map[string]map[string]any{}
	for {
		page := r.call(http.StatusOK, by, "getStockCountSheet", body)
		for _, raw := range page["lines"].([]any) {
			line := raw.(map[string]any)
			lines[line["product_id"].(string)] = line
		}
		next, _ := page["next"].(string)
		if next == "" {
			return lines
		}
		body["after"] = next
	}
}

func (r *countRoom) finish(by caller, count string, extra map[string]any) map[string]any {
	r.t.Helper()
	body := map[string]any{"stock_count_id": count}
	for k, v := range extra {
		body[k] = v
	}
	return r.call(http.StatusOK, by, "completeStockCount", body)
}

func (r *countRoom) variance(count, product string) float64 {
	r.t.Helper()
	return r.number(`SELECT variance::float8 FROM stock_count_items WHERE tenant_id = $1 AND stock_count_id = $2 AND product_id = $3`, r.tenantID, count, product)
}

func (r *countRoom) refused(by caller, function string, body map[string]any, want string) {
	r.t.Helper()
	rec, _ := r.send(r.functionsRouter, by, http.MethodPost, "/"+function, body)
	if rec.Code < 400 || rec.Code >= 500 || !strings.Contains(rec.Body.String(), want) {
		r.t.Fatalf("%s %v = %d %s, want a refusal saying %q", function, body, rec.Code, rec.Body.String(), want)
	}
}

func (r *countRoom) wantOnHand(step, product string, want float64) {
	r.t.Helper()
	if got := r.onHand(product, r.warehouseID); got != want {
		r.t.Fatalf("%s: %v on hand, want %v", step, got, want)
	}
}

var (
	counterOne = caller{user: "d2000001-0001-4001-8001-000000000001", role: "manager"}
	counterTwo = caller{user: "d2000001-0001-4001-8001-000000000002", role: "manager"}
)

// Two people count one warehouse, leave it and go on, find something the books
// did not have, and goods are sold all the while. The sales stay sales.
func TestStockCountSheetSharedAndResumed(t *testing.T) {
	r := newCountRoom(t)
	rice, tea, soap, found := r.item("Rice", nil), r.item("Tea", nil), r.item("Soap", nil), r.item("Found", nil)
	for product, quantity := range map[string]float64{rice: 10, tea: 20, soap: 5} {
		r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: quantity})
	}
	id := uuid.NewString()
	begin := map[string]any{"id": id, "warehouse_id": r.warehouseID, "count_type": "full_count"}
	first := r.call(http.StatusOK, counterOne, "startStockCount", begin)
	again := r.call(http.StatusOK, counterOne, "startStockCount", begin)
	if first["lines"] != 3.0 || again["count_number"] != first["count_number"] || again["lines"] != 3.0 {
		t.Fatalf("started %v, started again %v", first, again)
	}
	if n := r.number(`SELECT COUNT(*)::float8 FROM stock_counts WHERE tenant_id = $1`, r.tenantID); n != 1 {
		t.Fatalf("%v counts, want one", n)
	}

	// Rice is counted, then two are sold: the count expects what was there.
	line := r.saved(counterOne, id, map[string]any{"product_id": rice, "counted_quantity": 9})
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: rice, QuantityChange: -2})
	// Tea is counted on a phone without a connection: three are sold after the
	// shelf was counted and before the line arrives.
	countedAt := time.Now()
	time.Sleep(5 * time.Millisecond)
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: tea, QuantityChange: -3})
	r.saved(counterTwo, id, map[string]any{"product_id": tea, "counted_quantity": 20, "counted_at": countedAt.Format(time.RFC3339Nano)})
	r.saved(counterTwo, id, map[string]any{"product_id": found, "counted_quantity": 4, "seen_counted_at": ""})

	r.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name) VALUES ($1::uuid, $2, $1 || '@example.test', 'Ada Counter') ON CONFLICT (id) DO UPDATE SET tenant_id = $2`, counterOne.user, r.tenantID)
	page := r.call(http.StatusOK, counterTwo, "getStockCountSheet", map[string]any{"stock_count_id": id})
	if people := page["people"].(map[string]any); people[counterOne.user] != "Ada Counter" || page["total"] != 4.0 || page["counted"] != 3.0 {
		t.Fatalf("who counted = %v", page)
	}
	seen := page["as_of"].(string)
	resumed := r.sheet(counterTwo, id, map[string]any{"size": 2})
	if len(resumed) != 4 || resumed[rice]["counted_quantity"] != 9.0 || resumed[rice]["counted_by"] != counterOne.user || resumed[rice]["expected"] != 10.0 {
		t.Fatalf("the sheet on another device = %v", resumed)
	}
	if resumed[soap]["counted_quantity"] != nil || resumed[soap]["expected"] != 5.0 || resumed[found]["added"] != true || resumed[tea]["expected"] != 20.0 {
		t.Fatalf("the sheet on another device = %v", resumed)
	}

	// The second counter still sees rice uncounted: the first one's count
	// stays, and the second is told.
	clash := r.save(counterTwo, id, map[string]any{"product_id": rice, "counted_quantity": 7, "seen_counted_at": ""})
	if stored := clash["line"].(map[string]any); clash["status"] != "changed" || stored["counted_quantity"] != 9.0 || stored["counted_by"] != counterOne.user {
		t.Fatalf("a line somebody else counted = %v", clash)
	}
	// The answer to a save was lost and it is sent again.
	repeat := map[string]any{"product_id": rice, "counted_quantity": 9, "seen_counted_at": ""}
	if out := r.saved(counterOne, id, repeat); out["counted_at"] != line["counted_at"] {
		t.Fatalf("the same save again = %v, first %v", out, line)
	}
	r.saved(counterTwo, id, map[string]any{"product_id": rice, "counted_quantity": 7, "seen_counted_at": line["counted_at"], "notes": "recount"})
	if news := r.sheet(counterOne, id, map[string]any{"changed_since": seen}); news[rice] == nil || news[rice]["counted_by"] != counterTwo.user || news[rice]["notes"] != "recount" {
		t.Fatalf("what the others counted since = %v", news)
	}
	r.wantOnHand("while counting", rice, 8)

	r.refused(counterOne, "approveStockCount", map[string]any{"stock_count_id": id}, "in_progress")
	r.refused(counterOne, "completeStockCount", map[string]any{"stock_count_id": id}, "One line is not counted yet")
	done := r.finish(counterOne, id, map[string]any{"blank_lines": "keep"})
	again = r.finish(counterOne, id, map[string]any{"blank_lines": "zero"})
	if done["counted"] != 3.0 || done["not_counted"] != 1.0 || again["counted"] != 3.0 || again["not_counted"] != 1.0 {
		t.Fatalf("finished = %v, finished again = %v", done, again)
	}
	// Rice was recounted after its two were sold: 8 expected, 7 there.
	for product, want := range map[string]float64{rice: -1, tea: 0, found: 4} {
		if got := r.variance(id, product); got != want {
			t.Errorf("variance of %s = %v, want %v", product, got, want)
		}
	}
	r.refused(counterTwo, "saveStockCountLines", map[string]any{"stock_count_id": id, "lines": []any{map[string]any{"product_id": rice, "counted_quantity": 1}}}, "waits for approval")
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": id})
	r.wantOnHand("approved", rice, 7)
	r.wantOnHand("approved", tea, 17)
	r.wantOnHand("approved, not counted", soap, 5)
	r.wantOnHand("approved, found", found, 4)
	r.refused(counterOne, "saveStockCountLines", map[string]any{"stock_count_id": id, "lines": []any{map[string]any{"product_id": rice, "counted_quantity": 1}}}, "was approved")
}

// A sale that happens at any moment of the count is never a difference,
// however often the line is counted and read around it.
func TestSalesDuringACountAreNoDifference(t *testing.T) {
	r := newCountRoom(t)
	product := r.item("Busy", nil)
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 100})
	id := r.start(counterOne, nil)
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: -5})
	r.saved(counterOne, id, map[string]any{"product_id": product, "counted_quantity": 95})
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: -7})
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 30})
	r.finish(counterOne, id, nil)
	if got := r.variance(id, product); got != 0 {
		t.Fatalf("variance = %v, want none: every change was a sale or a receipt", got)
	}
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: -10})
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": id})
	r.wantOnHand("after approval", product, 108)
}

func TestStockCountSheetSerialNumbers(t *testing.T) {
	r := newCountRoom(t)
	phone, other := r.item("Phone", map[string]bool{"serial": true}), r.item("Tablet", map[string]bool{"serial": true})
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: phone, QuantityChange: 4, SerialNumbers: []string{"P1", "P2", "P3", "P4"}})
	r.serials("available", phone, "P1", "P2", "P3", "P4")
	r.serials("sold", phone, "P-SOLD")
	r.serials("available", other, "T1")
	id := r.start(counterOne, map[string]any{"count_type": "cycle_count"})
	units := r.call(http.StatusOK, counterOne, "getStockCountUnits", map[string]any{"stock_count_id": id, "product_id": phone})
	if listed := units["serial_numbers"].([]any); units["tracks_serials"] != true || len(listed) != 4 || listed[0] != "P1" {
		t.Fatalf("the serial numbers to look for = %v", units)
	}
	for serial, want := range map[string]string{"P-SOLD": "recorded as sold", "T1": "belongs to another item"} {
		if out := r.save(counterOne, id, map[string]any{"product_id": phone, "serial_numbers": []any{"P1", serial}}); out["status"] != "refused" || !strings.Contains(out["message"].(string), want) {
			t.Fatalf("counting %s = %v, want %q", serial, out, want)
		}
	}
	if out := r.save(counterOne, id, map[string]any{"product_id": phone, "counted_quantity": 3, "serial_numbers": []any{"P1"}}); out["status"] != "refused" {
		t.Fatalf("a quantity its serial numbers do not come to = %v", out)
	}
	// P2 is missing, P-NEW is found. P4 is sold after the shelf was counted.
	r.saved(counterOne, id, map[string]any{"product_id": phone, "serial_numbers": []any{"P1", "P3", "P4", "P-NEW"}})
	r.exec(`UPDATE serial_numbers SET status = 'sold' WHERE tenant_id = $1 AND serial = 'P4'`, r.tenantID)
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: phone, QuantityChange: -1, SerialNumbers: []string{"P4"}})
	r.finish(counterOne, id, nil)
	if got := r.variance(id, phone); got != 0 {
		t.Fatalf("one missing and one found = %v", got)
	}
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": id})
	r.wantOnHand("approved", phone, 3)
	states := map[string]string{}
	rows, err := r.db.Query(r.ctx, `SELECT serial, status FROM serial_numbers WHERE tenant_id = $1 AND product_id = $2`, r.tenantID, phone)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var serial, status string
		if err := rows.Scan(&serial, &status); err != nil {
			t.Fatal(err)
		}
		states[serial] = status
	}
	want := map[string]string{"P1": "available", "P2": "written_off", "P3": "available", "P4": "sold", "P-NEW": "available", "P-SOLD": "sold"}
	for serial, status := range want {
		if states[serial] != status {
			t.Errorf("%s is %q, want %q", serial, states[serial], status)
		}
	}
	if n := r.number(`SELECT COUNT(*)::float8 FROM stock_movements WHERE tenant_id = $1 AND reference_id = $2 AND serial_number IN ('P2', 'P-NEW')`, r.tenantID, id); n != 2 {
		t.Fatalf("%v movements name the units, want 2", n)
	}

	// The unit written off turns up at the next count.
	next := r.start(counterOne, map[string]any{"count_type": "spot_check"})
	r.saved(counterOne, next, map[string]any{"product_id": phone, "serial_numbers": []any{"P1", "P2", "P3", "P-NEW"}})
	r.finish(counterOne, next, nil)
	// Before it is approved somebody writes P1 off: a missing unit of the
	// count has moved, or a found one, is not booked twice.
	r.exec(`UPDATE serial_numbers SET status = 'available', warehouse_id = $3 WHERE tenant_id = $1 AND product_id = $2 AND serial = 'P2'`, r.tenantID, phone, r.warehouseID)
	r.refused(counterOne, "approveStockCount", map[string]any{"stock_count_id": next}, "P2 was found by this count and has moved since")
	r.exec(`UPDATE serial_numbers SET status = 'written_off' WHERE tenant_id = $1 AND product_id = $2 AND serial = 'P2'`, r.tenantID, phone)
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": next})
	r.wantOnHand("the unit is back", phone, 4)
}

func TestStockCountSheetBatches(t *testing.T) {
	r := newCountRoom(t)
	milk := r.item("Milk", map[string]bool{"batch": true})
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: milk, QuantityChange: 15, Batches: []plugincaps.StockBatch{
		{BatchNumber: "A", Quantity: 10, ExpiryDate: "2030-01-31"}, {BatchNumber: "B", Quantity: 5, ExpiryDate: "2030-02-28"},
	}})
	id := r.start(counterOne, nil)
	// A is two short, B is all there, C was never booked. One of A is sold after.
	r.saved(counterOne, id, map[string]any{"product_id": milk, "batches": []any{
		map[string]any{"batch_number": "A", "quantity": 8}, map[string]any{"batch_number": "B", "quantity": 5},
		map[string]any{"batch_number": "C", "quantity": 3, "expiry_date": "2030-03-31"},
	}})
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: milk, QuantityChange: -1, Batches: []plugincaps.StockBatch{{BatchNumber: "A", Quantity: 1}}})
	r.finish(counterOne, id, nil)
	if got := r.variance(id, milk); got != 1 {
		t.Fatalf("variance = %v, want 1", got)
	}
	r.call(http.StatusOK, counterOne, "approveStockCount", map[string]any{"stock_count_id": id})
	r.wantOnHand("approved", milk, 15)
	units := r.call(http.StatusOK, counterOne, "getStockCountUnits", map[string]any{"stock_count_id": id, "product_id": milk})
	held := map[string]float64{}
	for _, raw := range units["batches"].([]any) {
		batch := raw.(map[string]any)
		held[batch["batch_number"].(string)] = batch["quantity"].(float64)
	}
	if held["A"] != 7 || held["B"] != 5 || held["C"] != 3 || len(held) != 3 {
		t.Fatalf("batches on the shelf = %v", held)
	}
	if total := r.number(`SELECT SUM(quantity)::float8 FROM batches WHERE tenant_id = $1 AND product_id = $2`, r.tenantID, milk); total != 15 {
		t.Fatalf("the batches hold %v, want 15", total)
	}
}

func TestStockCountSheetBlindCount(t *testing.T) {
	r := newCountRoom(t)
	product, milk := r.item("Secret", nil), r.item("Milk", map[string]bool{"batch": true})
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 12})
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: milk, QuantityChange: 6, Batches: []plugincaps.StockBatch{{BatchNumber: "A", Quantity: 6}}})
	r.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES (gen_random_uuid(), $1, $2, 'inventory', 'blind_counts', 'true'::jsonb)`, r.tenantID, r.companyID)
	clerk := caller{user: "it-clerk", role: "inventory_clerk"}
	id := r.start(clerk, nil)
	lines := r.sheet(clerk, id, nil)
	if _, told := lines[product]["expected"]; told {
		t.Fatalf("a blind count tells what the books have: %v", lines[product])
	}
	if out := r.saved(clerk, id, map[string]any{"product_id": product, "counted_quantity": 11}); out["expected"] != nil {
		t.Fatalf("the answer to a blind count tells it: %v", out)
	}
	units := r.call(http.StatusOK, clerk, "getStockCountUnits", map[string]any{"stock_count_id": id, "product_id": milk})
	if batch := units["batches"].([]any)[0].(map[string]any); batch["batch_number"] != "A" || batch["quantity"] != 0.0 {
		t.Fatalf("the batches of a blind count = %v", units)
	}
	if out := r.sheet(counterOne, id, nil)[product]; out["expected"] != 12.0 {
		t.Fatalf("who approves counts sees what the books have: %v", out)
	}
}

// Whoever counted does not decide the count when its approval chain asks for
// somebody, and a count sent back is decided anew.
func TestStockCountSheetApprovalChainAndReopen(t *testing.T) {
	r := newCountRoom(t)
	r.exec(`INSERT INTO approval_chains (id, tenant_id, company_id, name, record_type, is_active, stages, created_at, updated_at, version)
		VALUES ($1, $2, $3, 'Counts', 'stock_count', true, '[{"name":"Stock","approver":{"type":"role","role":"manager"},"required_approvals":1}]', now(), now(), 1)`,
		uuid.NewString(), r.tenantID, r.companyID)
	one, two := r.item("One", nil), r.item("Two", nil)
	for _, product := range []string{one, two} {
		r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 10})
	}
	id := r.start(counterOne, nil)
	r.saved(counterOne, id, map[string]any{"product_id": one, "counted_quantity": 9})
	r.saved(counterTwo, id, map[string]any{"product_id": two, "counted_quantity": 10})
	r.finish(counterOne, id, nil)
	requesters := func() []string {
		var raw string
		if err := r.db.QueryRow(r.ctx, `SELECT concat(chain::text, raw_payload::text) FROM approval_workflows
			WHERE tenant_id = $1 AND entity_id = $2 AND status = 'pending'`, r.tenantID, id).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var named []string
		for _, user := range []string{counterOne.user, counterTwo.user} {
			if strings.Contains(raw, user) {
				named = append(named, user)
			}
		}
		return named
	}
	if named := requesters(); !slices.Equal(named, []string{counterOne.user, counterTwo.user}) {
		t.Fatalf("the request names %v as its requesters, want both counters", named)
	}
	r.refused(counterTwo, "approveStockCount", map[string]any{"stock_count_id": id}, "approv")

	r.call(http.StatusOK, counterTwo, "reopenStockCount", map[string]any{"stock_count_id": id})
	r.call(http.StatusOK, counterTwo, "reopenStockCount", map[string]any{"stock_count_id": id})
	if n := r.number(`SELECT COUNT(*)::float8 FROM approval_workflows WHERE tenant_id = $1 AND entity_id = $2 AND status = 'pending'`, r.tenantID, id); n != 0 {
		t.Fatalf("%v requests still wait for a count that is being counted again", n)
	}
	if line := r.sheet(counterOne, id, nil)[one]; line["counted_quantity"] != 9.0 || line["counted_by"] != counterOne.user {
		t.Fatalf("a count sent back lost its entries: %v", line)
	}
	r.saved(counterTwo, id, map[string]any{"product_id": one, "counted_quantity": 10})
	r.finish(counterTwo, id, nil)
	if got := r.variance(id, one); got != 0 {
		t.Fatalf("counted again = %v, want no difference", got)
	}
	r.call(http.StatusOK, counterOne, "cancelStockCount", map[string]any{"stock_count_id": id})
	r.refused(counterOne, "reopenStockCount", map[string]any{"stock_count_id": id}, "cancelled")
}

// A count recorded in one go can be sent back too: its lines say when they
// were counted.
func TestStockCountRecordedInOneGoIsSentBack(t *testing.T) {
	r := newCountRoom(t)
	product := r.item("Whole", nil)
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 10})
	id := uuid.NewString()
	r.call(http.StatusOK, counterOne, "createStockCount", map[string]any{"id": id, "warehouse_id": r.warehouseID, "items": []any{map[string]any{"product_id": product, "counted_quantity": 8}}})
	r.call(http.StatusOK, counterOne, "reopenStockCount", map[string]any{"stock_count_id": id})
	r.move("sale", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: -1})
	r.finish(counterOne, id, nil)
	if got := r.variance(id, product); got != -2 {
		t.Fatalf("variance = %v, want the -2 it was counted with", got)
	}
	r.exec(`UPDATE stock_count_items SET added = NULL, counted_at = NULL WHERE tenant_id = $1`, r.tenantID)
	r.refused(counterOne, "reopenStockCount", map[string]any{"stock_count_id": id}, "Cancel it and count again")
}

func TestStockCountSheetKeepsToItsCompanyAndBranch(t *testing.T) {
	r := newCountRoom(t)
	product := r.item("Local", nil)
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 3})
	id := r.start(counterOne, nil)
	other := r.warehouse("Elsewhere")
	stranger := newCountRoom(t)
	away := caller{user: "it-away", role: "manager", branches: []string{other}}
	line := map[string]any{"stock_count_id": id, "lines": []any{map[string]any{"product_id": product, "counted_quantity": 1}}}
	for function, body := range map[string]map[string]any{
		"getStockCountSheet": {"stock_count_id": id}, "saveStockCountLines": line,
		"completeStockCount": {"stock_count_id": id}, "reopenStockCount": {"stock_count_id": id},
		"getStockCountUnits": {"stock_count_id": id, "product_id": product},
	} {
		if rec, _ := stranger.send(stranger.functionsRouter, counterOne, http.MethodPost, "/"+function, body); rec.Code != http.StatusNotFound {
			t.Errorf("%s of another tenant's count = %d %s", function, rec.Code, rec.Body.String())
		}
		if rec, _ := r.send(r.functionsRouter, away, http.MethodPost, "/"+function, body); rec.Code != http.StatusForbidden {
			t.Errorf("%s of another branch's count = %d %s", function, rec.Code, rec.Body.String())
		}
		if rec, _ := r.send(r.functionsRouter, caller{role: "cashier"}, http.MethodPost, "/"+function, body); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a cashier = %d %s", function, rec.Code, rec.Body.String())
		}
	}
	r.refused(away, "startStockCount", map[string]any{"warehouse_id": r.warehouseID}, "branch")
	if out := r.save(counterOne, id, map[string]any{"product_id": stranger.item("Theirs", nil), "counted_quantity": 1}); out["status"] != "refused" {
		t.Fatalf("another tenant's item on the sheet = %v", out)
	}
}

func TestStockCountOfAPart(t *testing.T) {
	r := newCountRoom(t)
	food, dry := uuid.NewString(), uuid.NewString()
	r.exec(`INSERT INTO categories (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Food')`, food, r.tenantID, r.companyID)
	r.exec(`INSERT INTO categories (id, tenant_id, company_id, name, parent_id) VALUES ($1, $2, $3, 'Dry', $4)`, dry, r.tenantID, r.companyID, food)
	rice, bread, soap := r.item("Rice", nil), r.item("Bread", nil), r.item("Soap", nil)
	r.exec(`UPDATE products SET category_id = $2 WHERE id = $1`, rice, dry)
	r.exec(`UPDATE products SET category_id = $2 WHERE id = $1`, bread, food)
	for _, product := range []string{rice, bread, soap} {
		r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 3})
	}
	for product, bin := range map[string]string{rice: "A-01", bread: "B-01", soap: "a-02"} {
		r.exec(`INSERT INTO product_warehouse_settings (id, tenant_id, company_id, product_id, warehouse_id, bin_location) VALUES (gen_random_uuid(), $1, $2, $3, $4, $5)`,
			r.tenantID, r.companyID, product, r.warehouseID, bin)
	}
	for _, tc := range []struct {
		part map[string]any
		want []string
	}{
		{map[string]any{"category_id": food}, []string{rice, bread}},
		{map[string]any{"bin_prefix": "A"}, []string{rice, soap}},
		{map[string]any{"category_id": food, "bin_prefix": "A"}, []string{rice}},
	} {
		lines := r.sheet(counterOne, r.start(counterOne, tc.part), nil)
		if len(lines) != len(tc.want) {
			t.Fatalf("%v counts %v", tc.part, lines)
		}
		for _, product := range tc.want {
			if lines[product] == nil {
				t.Errorf("%v leaves out %s", tc.part, product)
			}
		}
	}
	r.refused(counterOne, "startStockCount", map[string]any{"warehouse_id": r.warehouseID, "bin_prefix": "Z"}, "Nothing in this warehouse")
}

// Ten people save at once while one finishes: every line that was answered as
// saved is in the count, and one that came too late is refused, not lost.
func TestStockCountSheetSavesAndFinishTogether(t *testing.T) {
	r := newCountRoom(t)
	const people = 10
	products := make([]string, people)
	for i := range products {
		products[i] = r.item(fmt.Sprintf("Item %d", i), nil)
		r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: products[i], QuantityChange: 5})
	}
	id := r.start(counterOne, map[string]any{"count_type": "cycle_count"})
	r.saved(counterOne, id, map[string]any{"product_id": products[0], "counted_quantity": 5})
	answers, answered := make([]int, people), make(chan bool, people)
	var wg sync.WaitGroup
	for i, product := range products {
		wg.Go(func() {
			by := caller{user: fmt.Sprintf("it-person-%d", i), role: "manager"}
			rec, _ := r.send(r.functionsRouter, by, http.MethodPost, "/saveStockCountLines", map[string]any{
				"stock_count_id": id, "lines": []any{map[string]any{"product_id": product, "counted_quantity": 4}},
			})
			answers[i] = rec.Code
			answered <- true
		})
	}
	wg.Go(func() {
		for range people / 3 {
			<-answered
		}
		if rec, _ := r.send(r.functionsRouter, counterOne, http.MethodPost, "/completeStockCount", map[string]any{"stock_count_id": id}); rec.Code != http.StatusOK {
			t.Errorf("finish = %d %s", rec.Code, rec.Body.String())
		}
	})
	wg.Wait()
	for i, product := range products {
		counted := r.number(`SELECT COALESCE(MAX(counted_quantity), -1)::float8 FROM stock_count_items
			WHERE tenant_id = $1 AND stock_count_id = $2 AND product_id = $3 AND counted_at IS NOT NULL AND expected_quantity IS NOT NULL AND variance IS NOT NULL`, r.tenantID, id, product)
		switch {
		case answers[i] == http.StatusOK && counted != 4:
			t.Errorf("person %d was told the line is saved, the count has %v", i, counted)
		case answers[i] != http.StatusOK && answers[i] != http.StatusConflict:
			t.Errorf("person %d = %d", i, answers[i])
		case answers[i] == http.StatusConflict && i > 0 && counted != -1:
			t.Errorf("person %d was refused, the count has %v", i, counted)
		}
	}
}

// Two people save the same line at the same moment: one of them is told that
// the other counted it.
func TestStockCountSheetSameLineTogether(t *testing.T) {
	r := newCountRoom(t)
	product, added := r.item("Same", nil), r.item("Added", nil)
	r.move("goods_receipt", inventorytypes.StockUpdateItem{ProductID: product, QuantityChange: 5})
	id := r.start(counterOne, nil)
	for _, item := range []string{product, added} {
		statuses := make([]string, 2)
		var wg sync.WaitGroup
		for i, by := range []caller{counterOne, counterTwo} {
			wg.Go(func() {
				_, data := r.send(r.functionsRouter, by, http.MethodPost, "/saveStockCountLines", map[string]any{
					"stock_count_id": id, "lines": []any{map[string]any{"product_id": item, "counted_quantity": 3 + i, "seen_counted_at": ""}},
				})
				if lines, _ := data["lines"].([]any); len(lines) == 1 {
					statuses[i], _ = lines[0].(map[string]any)["status"].(string)
				}
			})
		}
		wg.Wait()
		slices.Sort(statuses)
		if !slices.Equal(statuses, []string{"changed", "saved"}) {
			t.Fatalf("both counting %s = %v", item, statuses)
		}
	}
	// Taking the found item off again removes its line; the books' own line
	// goes back to not counted.
	for _, item := range []string{product, added} {
		seen := r.sheet(counterOne, id, nil)[item]["counted_at"]
		r.saved(counterOne, id, map[string]any{"product_id": item, "seen_counted_at": seen})
	}
	lines := r.sheet(counterOne, id, nil)
	if len(lines) != 1 || lines[product]["counted_quantity"] != nil {
		t.Fatalf("emptied lines = %v", lines)
	}
	r.refused(counterOne, "completeStockCount", map[string]any{"stock_count_id": id, "blank_lines": "keep"}, "Count at least one line")
	r.finish(counterOne, id, map[string]any{"blank_lines": "zero"})
	if got := r.variance(id, product); got != -5 {
		t.Fatalf("a line counted as nothing found = %v, want -5", got)
	}
}
