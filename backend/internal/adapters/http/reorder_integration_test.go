//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	purchasingservice "github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type reorderRow map[string]any

func rowsOf(t *testing.T, data map[string]any, key string) []reorderRow {
	t.Helper()
	list, ok := data[key].([]any)
	if !ok {
		t.Fatalf("%s is missing from %v", key, data)
	}
	out := make([]reorderRow, len(list))
	for i, row := range list {
		out[i] = row.(map[string]any)
	}
	return out
}

func (a *buyingApp) levels(productID string, levels ...map[string]any) {
	a.t.Helper()
	a.call(http.StatusOK, caller{}, "saveWarehouseLevels", map[string]any{"product_id": productID, "levels": levels})
}

func (a *buyingApp) supplied(productID, vendorID string) {
	a.exec(`UPDATE products SET supplier_id = $2, cost_price = 2 WHERE id = $1`, productID, vendorID)
}

func (a *buyingApp) draftOrders() float64 {
	return a.number(`SELECT count(*)::float8 FROM purchase_orders WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`, a.tenantID, a.companyID)
}

func TestWarehouseLevels(t *testing.T) {
	a := newBuyingApp(t)
	cola, north := a.product("Cola"), a.warehouse("North")
	a.levels(cola, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10, "max_stock_level": 40, "bin_location": " A-3 "},
		map[string]any{"warehouse_id": north, "reorder_level": 5})
	count := func() float64 {
		return a.number(`SELECT count(*)::float8 FROM product_warehouse_settings WHERE tenant_id = $1 AND product_id = $2`, a.tenantID, cola)
	}
	if count() != 2 {
		t.Fatalf("saved %v rows, want 2", count())
	}
	if n := a.number(`SELECT count(*)::float8 FROM product_warehouse_settings WHERE warehouse_id = $1 AND bin_location = 'A-3' AND max_stock_level = 40`, a.warehouseID); n != 1 {
		t.Fatal("the bin or the maximum was not saved")
	}
	// Saved again it changes the row; emptied, the row goes; the warehouse not
	// named stays.
	a.levels(cola, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 12})
	if n := a.number(`SELECT reorder_level::float8 FROM product_warehouse_settings WHERE warehouse_id = $1`, a.warehouseID); n != 12 || count() != 2 {
		t.Fatalf("level = %v in %v rows", n, count())
	}
	a.levels(cola, map[string]any{"warehouse_id": a.warehouseID})
	if count() != 1 {
		t.Fatalf("an emptied level stayed: %v rows", count())
	}

	bad := func(level map[string]any) {
		t.Helper()
		a.call(http.StatusUnprocessableEntity, caller{}, "saveWarehouseLevels", map[string]any{"product_id": cola, "levels": []any{level}})
	}
	bad(map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10, "max_stock_level": 5})
	bad(map[string]any{"warehouse_id": a.warehouseID, "reorder_level": -1})
	bad(map[string]any{"warehouse_id": uuid.NewString(), "reorder_level": 1})

	// The entity API keeps one row for an item and warehouse.
	a.entity(http.StatusConflict, caller{role: "inventory_staff"}, http.MethodPost, "/ProductWarehouseSetting", map[string]any{"warehouse_id": north, "product_id": cola, "reorder_level": 3})
	a.call(http.StatusForbidden, caller{role: "cashier"}, "saveWarehouseLevels", map[string]any{"product_id": cola, "levels": []any{map[string]any{"warehouse_id": north, "reorder_level": 1}}})
	a.call(http.StatusForbidden, caller{branches: []string{north}}, "saveWarehouseLevels", map[string]any{"product_id": cola, "levels": []any{map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 1}}})
	a.call(http.StatusOK, caller{branches: []string{north}}, "saveWarehouseLevels", map[string]any{"product_id": cola, "levels": []any{map[string]any{"warehouse_id": north, "reorder_level": 6}}})

	// Two people saving the same warehouse at once leave one row.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			a.send(a.functionsRouter, caller{}, http.MethodPost, "/saveWarehouseLevels", map[string]any{
				"product_id": cola, "levels": []any{map[string]any{"warehouse_id": a.warehouseID, "reorder_level": i + 1}},
			})
		})
	}
	wg.Wait()
	if count() != 2 {
		t.Fatalf("%v rows after saving at once, want 2", count())
	}
	other := newBuyingApp(t)
	assertTenantSeesNothing(t, a, other.tenantID, "product_warehouse_settings")
}

func TestReorderPlanMovesBeforeItBuys(t *testing.T) {
	a := newBuyingApp(t)
	cola, north := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 12}), a.warehouse("North")
	a.supplied(cola, a.vendorID)
	a.entity(http.StatusCreated, caller{}, http.MethodPost, "/VendorItem", map[string]any{
		"vendor_id": a.vendorID, "product_id": cola, "unit_price": 25, "unit_of_measure": "Case", "lead_time_days": 4,
	})
	a.stock(cola, a.warehouseID, 2)
	a.stock(cola, north, 30)

	plan := func(by caller) (moves, buys []reorderRow) {
		t.Helper()
		data := a.call(http.StatusOK, by, "getReorderPlan", map[string]any{})
		return rowsOf(t, data, "transfers"), rowsOf(t, data, "purchases")
	}
	// The company holds 32: one empty shop is hidden until it has a level.
	if moves, buys := plan(caller{}); len(moves)+len(buys) != 0 {
		t.Fatalf("planned without levels: %v %v", moves, buys)
	}
	a.levels(cola, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10, "max_stock_level": 40}, map[string]any{"warehouse_id": north, "reorder_level": 5})
	moves, buys := plan(caller{})
	if len(moves) != 1 || moves[0]["from_warehouse_id"] != north || moves[0]["to_warehouse_id"] != a.warehouseID || moves[0]["quantity"] != 20.0 {
		t.Fatalf("moves = %v", moves)
	}
	// 38 are wanted, 20 move, and 18 are two cases of 12.
	if len(buys) != 1 || buys[0]["warehouse_id"] != a.warehouseID || buys[0]["pack_quantity"] != 2.0 || buys[0]["quantity"] != 24.0 || buys[0]["pack_price"] != 25.0 || buys[0]["supplier_id"] != a.vendorID {
		t.Fatalf("buys = %v", buys)
	}

	// Someone held to one branch plans that branch alone.
	if moves, buys = plan(caller{branches: []string{a.warehouseID}}); len(moves) != 0 || len(buys) != 1 || buys[0]["quantity"] != 48.0 {
		t.Fatalf("one branch: %v %v", moves, buys)
	}
	if moves, buys = plan(caller{branches: []string{north}}); len(moves)+len(buys) != 0 {
		t.Fatalf("the other branch: %v %v", moves, buys)
	}
	a.call(http.StatusForbidden, caller{role: "cashier"}, "getReorderPlan", map[string]any{})

	// What was drafted counts as coming, so a second look has nothing to buy.
	a.call(http.StatusOK, caller{}, "draftReorderOrders", map[string]any{"request_id": uuid.NewString()})
	if moves, buys = plan(caller{}); len(moves) != 1 || moves[0]["quantity"] != 14.0 || len(buys) != 0 {
		t.Fatalf("after ordering: %v %v", moves, buys)
	}
}

func TestDraftReorderOrders(t *testing.T) {
	a := newBuyingApp(t)
	cola, tape, loose, north, second := a.product("Cola"), a.product("Tape"), a.product("Loose"), a.warehouse("North"), a.vendor("Paper Co")
	a.supplied(cola, a.vendorID)
	a.supplied(tape, second)
	for _, id := range []string{cola, tape, loose} {
		a.levels(id, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10})
	}
	a.levels(cola, map[string]any{"warehouse_id": north, "reorder_level": 4})
	a.exec(`UPDATE warehouses SET address = '4 Dock Road', city = 'Giza' WHERE id = $1`, north)
	a.exec(`UPDATE products SET lead_time_days = 3 WHERE id = $1`, cola)

	request := map[string]any{"request_id": uuid.NewString()}
	a.call(http.StatusForbidden, caller{role: "sales_rep"}, "draftReorderOrders", request)
	first := a.call(http.StatusOK, caller{}, "draftReorderOrders", request)
	orders := rowsOf(t, first, "orders")
	if len(orders) != 3 {
		t.Fatalf("orders = %v, want one for each supplier and warehouse", orders)
	}
	if skipped := rowsOf(t, first, "skipped"); len(skipped) != 1 || skipped[0]["items"] != 1.0 {
		t.Fatalf("skipped = %v, want the product without a supplier", skipped)
	}
	if n := a.number(`SELECT count(*)::float8 FROM purchase_orders WHERE company_id = $1 AND status = 'draft' AND warehouse_id = $2 AND supplier_id = $3
		AND shipping_address ->> 'city' = 'Giza' AND expected_at::date = issued_at::date + 3`, a.companyID, north, a.vendorID); n != 1 {
		t.Fatal("the order for North does not name its warehouse, address and day")
	}
	if n := a.number(`SELECT SUM(i.quantity)::float8 FROM purchase_order_items i JOIN purchase_orders p ON p.id = i.purchase_order_id
		WHERE p.company_id = $1 AND p.warehouse_id = $2 AND i.product_id = $3 AND i.unit_price = 2`, a.companyID, a.warehouseID, cola); n != 20 {
		t.Fatalf("ordered %v of cola for Main, want 20", n)
	}
	// The same click again, and once more after an order was deleted, drafts none.
	if again := rowsOf(t, a.call(http.StatusOK, caller{}, "draftReorderOrders", request), "orders"); len(again) != 3 || a.draftOrders() != 3 {
		t.Fatalf("a repeat drafted again: %v", again)
	}
	a.exec(`UPDATE purchase_orders SET deleted_at = now() WHERE company_id = $1`, a.companyID)
	if again := rowsOf(t, a.call(http.StatusOK, caller{}, "draftReorderOrders", request), "orders"); len(again) != 0 || a.draftOrders() != 0 {
		t.Fatalf("a repeat brought deleted orders back: %v", again)
	}

	// Two people at once: the second finds what the first one ordered.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			a.send(a.functionsRouter, caller{}, http.MethodPost, "/draftReorderOrders", map[string]any{"request_id": uuid.NewString()})
		})
	}
	wg.Wait()
	if a.draftOrders() != 3 {
		t.Fatalf("%v orders after four people drafted at once, want 3", a.draftOrders())
	}
}

func TestDraftReorderOrdersOfGivenLines(t *testing.T) {
	a := newBuyingApp(t)
	cola, north := a.product("Cola", map[string]any{"package_name": "Case", "units_per_package": 12}), a.warehouse("North")
	a.supplied(cola, a.vendorID)
	line := func(more map[string]any) map[string]any {
		out := map[string]any{"product_id": cola, "supplier_id": a.vendorID, "warehouse_id": north}
		for key, value := range more {
			out[key] = value
		}
		return out
	}
	draft := func(want int, by caller, lines ...any) map[string]any {
		t.Helper()
		return a.call(want, by, "draftReorderOrders", map[string]any{"request_id": uuid.NewString(), "lines": lines})
	}
	orders := rowsOf(t, draft(http.StatusOK, caller{}, line(map[string]any{"pack_quantity": 3, "unit_of_measure": "Case", "pack_price": 25}), line(map[string]any{"quantity": 5})), "orders")
	if len(orders) != 1 || orders[0]["lines"] != 2.0 {
		t.Fatalf("orders = %v", orders)
	}
	if total := a.number(`SELECT total::float8 FROM purchase_orders WHERE id = $1`, orders[0]["id"]); total != 3*25+5*2 {
		t.Fatalf("total = %v, want 85", total)
	}
	draft(http.StatusUnprocessableEntity, caller{}, line(map[string]any{"quantity": 0}))
	draft(http.StatusUnprocessableEntity, caller{}, map[string]any{"product_id": cola, "supplier_id": a.vendorID, "warehouse_id": uuid.NewString(), "quantity": 1})
	draft(http.StatusForbidden, caller{branches: []string{a.warehouseID}}, line(map[string]any{"quantity": 5}))
	draft(http.StatusOK, caller{branches: []string{north}}, line(map[string]any{"quantity": 5}))
	a.exec(`UPDATE vendors SET status = 'inactive' WHERE id = $1`, a.vendorID)
	out := draft(http.StatusOK, caller{}, line(map[string]any{"quantity": 5}))
	if len(rowsOf(t, out, "orders")) != 0 || rowsOf(t, out, "skipped")[0]["supplier_id"] != a.vendorID {
		t.Fatalf("an inactive supplier was ordered from: %v", out)
	}
}

func TestDailyReorderDraftsAreOffUntilAskedFor(t *testing.T) {
	a := newBuyingApp(t)
	cola := a.product("Cola")
	a.supplied(cola, a.vendorID)
	a.levels(cola, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10})
	job := purchasingservice.NewReorderJob(a.purchasing, func(_ context.Context, tenantID, _ string) bool { return tenantID == a.tenantID })
	run := func() {
		t.Helper()
		if err := job.RunDaily(a.ctx); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if a.draftOrders() != 0 {
		t.Fatal("orders were drafted for a company that did not ask")
	}
	set := func(value string) {
		a.exec(`DELETE FROM system_settings WHERE tenant_id = $1`, a.tenantID)
		a.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES (gen_random_uuid(),$1,$2,'purchasing','auto_draft_purchase_orders',$3::jsonb)`,
			a.tenantID, a.companyID, value)
	}
	set("false")
	run()
	if a.draftOrders() != 0 {
		t.Fatal("orders were drafted with the setting off")
	}
	set("true")
	run()
	run()
	if a.draftOrders() != 1 {
		t.Fatalf("%v orders after running the day twice, want 1", a.draftOrders())
	}
	if n := a.number(`SELECT count(*)::float8 FROM purchase_orders WHERE company_id = $1 AND status = 'draft'`, a.companyID); n != 1 {
		t.Fatal("the order did not stay a draft")
	}
}

// A product that cannot be ordered costs its own supplier's order alone: the
// others are drafted, on the page and by the daily job.
func TestReorderDraftsPastAnItemThatCannotBeOrdered(t *testing.T) {
	a := newBuyingApp(t)
	cola, tape, paperCo := a.product("Cola"), a.product("Tape"), a.vendor("Paper Co")
	a.supplied(cola, a.vendorID)
	a.supplied(tape, paperCo)
	for _, id := range []string{cola, tape} {
		a.levels(id, map[string]any{"warehouse_id": a.warehouseID, "reorder_level": 10})
	}
	a.exec(`UPDATE products SET is_purchasable = false WHERE id = $1`, tape)

	out := a.call(http.StatusOK, caller{}, "draftReorderOrders", map[string]any{"request_id": uuid.NewString()})
	orders, skipped := rowsOf(t, out, "orders"), rowsOf(t, out, "skipped")
	if len(orders) != 1 || orders[0]["supplier_id"] != a.vendorID || a.draftOrders() != 1 {
		t.Fatalf("orders = %v, want the other supplier's", orders)
	}
	if len(skipped) != 1 || skipped[0]["supplier_id"] != paperCo || skipped[0]["items"] != 1.0 || !strings.Contains(skipped[0]["reason"].(string), "Tape") {
		t.Fatalf("skipped = %v, want Paper Co and the product", skipped)
	}

	a.exec(`UPDATE purchase_orders SET deleted_at = now() WHERE company_id = $1`, a.companyID)
	a.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES (gen_random_uuid(),$1,$2,'purchasing','auto_draft_purchase_orders','true'::jsonb)`,
		a.tenantID, a.companyID)
	job := purchasingservice.NewReorderJob(a.purchasing, func(_ context.Context, tenantID, _ string) bool { return tenantID == a.tenantID })
	if err := job.RunDaily(a.ctx); err != nil {
		t.Fatal(err)
	}
	if a.draftOrders() != 1 {
		t.Fatalf("%v orders from the daily job, want 1", a.draftOrders())
	}
}

// A product whose variants are all switched off is stocked, sold and planned
// as itself, so it is ordered as itself too.
func TestProductWithOnlyInactiveVariantsIsOrderedAsItself(t *testing.T) {
	a := newBuyingApp(t)
	shirt := a.product("Shirt")
	a.supplied(shirt, a.vendorID)
	variant := uuid.NewString()
	a.exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active) VALUES ($1,$2,$3,$4,'Red',$1,true)`, variant, a.tenantID, a.companyID, shirt)
	order := func(want int) {
		t.Helper()
		a.entity(want, caller{}, http.MethodPost, "/PurchaseOrder", map[string]any{
			"supplier_id": a.vendorID, "items": []any{map[string]any{"product_id": shirt, "quantity": 1, "unit_price": 2}},
		})
	}
	order(http.StatusUnprocessableEntity)
	a.exec(`UPDATE product_variants SET is_active = false WHERE id = $1`, variant)
	order(http.StatusCreated)
}

func TestOrderReceivedIntoTheWarehouseItIsFor(t *testing.T) {
	a := newBuyingApp(t)
	cola, north := a.product("Cola"), a.warehouse("North")
	po := a.entity(http.StatusCreated, caller{role: "tenant_admin"}, http.MethodPost, "/PurchaseOrder", map[string]any{
		"supplier_id": a.vendorID, "warehouse_id": north, "items": []any{map[string]any{"product_id": cola, "quantity": 4, "unit_price": 2}},
	})
	id := po["id"].(string)
	a.entity(http.StatusUnprocessableEntity, caller{}, http.MethodPut, "/PurchaseOrder/"+id, map[string]any{"warehouse_id": uuid.NewString()})
	// The order is delivered to its warehouse; moved to one without an address
	// it goes back to the company's.
	at := func(warehouseID, address string) {
		t.Helper()
		a.entity(http.StatusOK, caller{}, http.MethodPut, "/PurchaseOrder/"+id, map[string]any{"warehouse_id": warehouseID})
		if n := a.number(`SELECT count(*)::float8 FROM purchase_orders WHERE id = $1 AND warehouse_id = $2 AND COALESCE(shipping_address ->> 'address', '') = $3`, id, warehouseID, address); n != 1 {
			t.Fatalf("the order is not delivered to %q", address)
		}
	}
	a.exec(`UPDATE warehouses SET address = '4 Dock Road' WHERE id = $1`, north)
	at(a.warehouseID, "")
	at(north, "4 Dock Road")
	a.exec(`UPDATE purchase_orders SET status = 'approved' WHERE id = $1`, id)
	line := ""
	if err := a.db.QueryRow(a.ctx, `SELECT id FROM purchase_order_items WHERE purchase_order_id = $1`, id).Scan(&line); err != nil {
		t.Fatal(err)
	}
	a.call(http.StatusOK, caller{role: "tenant_admin"}, "receivePurchaseOrder", map[string]any{
		"receipt_id": uuid.NewString(), "purchase_order_id": id, "lines": []any{map[string]any{"po_line_id": line, "quantity": 4}},
	})
	if a.onHand(cola, north) != 4 || a.onHand(cola, a.warehouseID) != 0 {
		t.Fatalf("received into the wrong warehouse: north %v, main %v", a.onHand(cola, north), a.onHand(cola, a.warehouseID))
	}
}

// assertTenantSeesNothing reads a table as the application's own database role,
// which row security holds: the owner's tenant sees its rows, another none.
func assertTenantSeesNothing(t *testing.T, a *buyingApp, otherTenant, table string) {
	t.Helper()
	testutil.EnsureIntegrationRLSRole(t, a.db)
	url, err := testutil.IntegrationRLSDatabaseURL()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	db.ApplyDefaultRuntimeParams(cfg.RuntimeParams, 0)
	conn, err := pgx.ConnectConfig(a.ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(a.ctx) }()
	for tenantID, visible := range map[string]bool{a.tenantID: true, otherTenant: false} {
		var rows int
		if _, err := conn.Exec(a.ctx, `SELECT set_config('app.tenant_id', $1, false)`, tenantID); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRow(a.ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if (rows > 0) != visible {
			t.Fatalf("%s shows %d rows to tenant %s", table, rows, tenantID)
		}
	}
}
