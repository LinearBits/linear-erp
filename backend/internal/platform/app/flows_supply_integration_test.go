//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// What the company's own rules say about its stock and its purchases is what
// happens on every route that decides it, from the moment a rule is published
// until it is turned off. Without one everything is as it always was.
func TestFlowsSupply(t *testing.T) {
	f := newSupplyFlow(t)
	// While the owner is the only one who approves orders, approving a draft
	// approves it.
	t.Run("an order approved by the owner", func(t *testing.T) { f.in(t).orderRule() })
	t.Run("an order that needs quotations", func(t *testing.T) { f.in(t).quotationRule() })
	t.Run("a change of stock", func(t *testing.T) { f.in(t).adjustmentRule() })
	t.Run("a stock count", func(t *testing.T) { f.in(t).countRule() })
	t.Run("a transfer that arrives short", func(t *testing.T) { f.in(t).transferRule() })
	t.Run("a delivery that differs from its order", func(t *testing.T) { f.in(t).varianceRule() })
	t.Run("what to reorder", func(t *testing.T) { f.in(t).reorderRule() })
	t.Run("who approves", func(t *testing.T) { f.in(t).approvalRule() })
	t.Run("more than an order holds", func(t *testing.T) { f.in(t).longOrder() })
}

// supplyFlow is a shop with one warehouse and one supplier. Its owner is the
// test's own person; clerk is the inventory manager.
type supplyFlow struct {
	*flowCompany
	clerk               *flowCompany
	warehouse, supplier any
}

func newSupplyFlow(t *testing.T) supplyFlow {
	c := newFlowCompany(t, 1)
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "state_code": "CA", "is_default": true}), http.StatusCreated)
	f := supplyFlow{flowCompany: c, clerk: c.as("inventory_manager")}
	f.warehouse = f.store("Main")
	f.supplier = f.vendor()
	return f
}

func (f supplyFlow) in(t *testing.T) supplyFlow {
	clerk := f.clerk.in(t)
	return supplyFlow{f.flowCompany.in(t), clerk, f.warehouse, f.supplier}
}

func (f supplyFlow) store(name string) any {
	f.t.Helper()
	return f.must("a warehouse", f.create(f.first, "Warehouse", map[string]any{"name": name, "code": uuid.NewString()[:8]}), http.StatusCreated).data["id"]
}

func (f supplyFlow) vendor() any {
	f.t.Helper()
	return f.must("a supplier", f.create(f.first, "Vendor", map[string]any{"name": "Mill " + uuid.NewString()[:8], "currency": "USD"}), http.StatusCreated).data["id"]
}

// item is a product that costs 5, with stock of it in the warehouse.
func (f supplyFlow) item(stock int, fields map[string]any) any {
	f.t.Helper()
	name := "Bolt " + uuid.NewString()[:8]
	row := map[string]any{"name": name, "sku": name, "price": 9, "cost_price": 5, "supplier_id": f.supplier}
	maps.Copy(row, fields)
	id := f.must("a product", f.create(f.first, "Product", row), http.StatusCreated).data["id"]
	if stock > 0 {
		f.adjusted("add", id, stock, "Opening stock", "posted")
	}
	return id
}

func (f supplyFlow) onHand(product any) float64 {
	f.t.Helper()
	var out float64
	if err := f.pool.QueryRow(f.t.Context(), `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels WHERE product_id = $1`, fmt.Sprint(product)).Scan(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f supplyFlow) holds(what string, product any, want float64) {
	f.t.Helper()
	if got := f.onHand(product); got != want {
		f.t.Fatalf("%s: %v on hand, want %v", what, got, want)
	}
}

func (f supplyFlow) adjust(by *flowCompany, kind string, product any, quantity int, reason string) answer {
	f.t.Helper()
	return by.do(f.first, "adjustStock", map[string]any{
		"product_id": product, "warehouse_id": f.warehouse, "adjustment_type": kind, "quantity": quantity, "reason": reason,
	})
}

// adjusted is the clerk's change of stock, which has to end up in status.
func (f supplyFlow) adjusted(kind string, product any, quantity int, reason, status string) map[string]any {
	f.t.Helper()
	got := f.must("adjust stock", f.adjust(f.clerk, kind, product, quantity, reason), http.StatusOK).data
	if got["status"] != status {
		f.t.Fatalf("%s of %d is %v, want %s: %v", kind, quantity, got["status"], status, got)
	}
	return got
}

// says fails unless the answer is a refusal in these words.
func (f supplyFlow) says(what string, got answer, status int, words string) {
	f.t.Helper()
	if got.status != status || !strings.Contains(got.message, words) {
		f.t.Fatalf("%s: answered %d %q, want %d and %q\n%s", what, got.status, got.message, status, words, got.body)
	}
}

func (f supplyFlow) is(what, entity string, id any, status string) map[string]any {
	f.t.Helper()
	row := f.read(entity, id)
	if row["status"] != status {
		f.t.Fatalf("%s is %v, want %s", what, row["status"], status)
	}
	return row
}

// request is the open approval request of a record with the name its approvers
// read, "" when it waits for nobody.
func (f supplyFlow) request(record any) (id, title string) {
	f.t.Helper()
	rows, err := f.pool.Query(f.t.Context(), `SELECT id::text, COALESCE(raw_payload->>'reference', '') FROM approval_workflows WHERE entity_id = $1 AND status = 'pending'`, fmt.Sprint(record))
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	open := 0
	for ; rows.Next(); open++ {
		if err := rows.Scan(&id, &title); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil || open > 1 {
		f.t.Fatalf("%d open requests for one record, err %v", open, err)
	}
	return id, title
}

func (f supplyFlow) unasked(what string, record any) {
	f.t.Helper()
	if id, title := f.request(record); id != "" {
		f.t.Fatalf("%s waits for approval as %q", what, title)
	}
}

// waits fails unless the record waits for an approval whose name says why.
func (f supplyFlow) waits(what string, record any, why string) {
	f.t.Helper()
	if id, title := f.request(record); id == "" || !strings.Contains(title, why) {
		f.t.Fatalf("%s waits as request %q named %q, want one that says %q", what, id, title, why)
	}
}

func (f supplyFlow) decide(by *flowCompany, record any, decision string) answer {
	f.t.Helper()
	id, _ := f.request(record)
	return by.do(f.first, "decideApprovalRequest", map[string]any{"approval_id": id, "decision": decision, "reason": "Checked"})
}

func (f supplyFlow) order(product any, quantity, price float64) any {
	f.t.Helper()
	return f.must("a purchase order", f.create(f.first, "PurchaseOrder", map[string]any{
		"supplier_id": f.supplier, "currency": "USD",
		"items": []map[string]any{{"product_id": product, "quantity": quantity, "unit_price": price}},
	}), http.StatusCreated).data["id"]
}

func (f supplyFlow) act(by *flowCompany, order any, action string) answer {
	f.t.Helper()
	return by.do(f.first, "approvePurchaseOrder", map[string]any{"purchase_order_id": order, "action": action})
}

func (f supplyFlow) orderRule() {
	const key = "purchasing.po_policy"
	item := f.item(0, nil)
	before := f.order(item, 10, 300)
	f.must("approve a draft without a rule", f.act(f.flowCompany, before, "approve"), http.StatusOK)
	f.is("a draft approved without a rule", "PurchaseOrder", before, "approved")

	f.put(key, rule{reads: []string{"total_amount", "vendor_id"}, answers: []string{"allowed", "auto_approve", "reason"}, rows: [][]string{
		{`> 2000`, ``, `false`, `false`, `"over_the_budget_of_a_season"`},
		{`< 100`, ``, `true`, `true`, `"small_order"`},
		{``, ``, `true`, `false`, `"The owner looks at every order"`},
	}})
	over := f.order(item, 10, 300)
	for _, action := range []string{"approve", "submit"} {
		f.says(action+" what the rule refuses", f.act(f.flowCompany, over, action), http.StatusUnprocessableEntity, "over the budget of a season")
	}
	f.is("the refused order", "PurchaseOrder", over, "draft")

	small := f.order(item, 1, 50)
	if got := f.must("submit a small order", f.act(f.clerk, small, "submit"), http.StatusOK); !strings.Contains(fmt.Sprint(got.data["message"]), "small order") {
		f.t.Fatalf("a small order says %v", got.data["message"])
	}
	if row := f.is("a small order", "PurchaseOrder", small, "approved"); !decidedBy(row, key) {
		f.t.Fatalf("the order does not keep the rule that approved it: %v", row["raw_payload"])
	}

	large := f.order(item, 1, 500)
	if got := f.must("submit an order for its approver", f.act(f.clerk, large, "submit"), http.StatusOK); !strings.Contains(fmt.Sprint(got.data["message"]), "The owner looks at every order") {
		f.t.Fatalf("an order that waits says %v", got.data["message"])
	}
	f.is("an order for its approver", "PurchaseOrder", large, "submitted")
	f.waits("an order for its approver", large, "The owner looks at every order")

	f.turnOff(key)
	f.must("approve the refused order once the rule is off", f.act(f.flowCompany, over, "approve"), http.StatusOK)
	f.is("the refused order without the rule", "PurchaseOrder", over, "approved")
}

func (f supplyFlow) quotationRule() {
	const key = "purchasing.po_policy"
	item := f.item(0, nil)
	f.put(key, rule{reads: []string{"total_amount"}, answers: []string{"allowed", "requires_rfq", "auto_approve", "reason"}, rows: [][]string{
		{`>= 1000`, `true`, `true`, `true`, `"three_quotations"`},
		{``, `true`, `false`, `true`, `""`},
	}})
	typed := f.order(item, 10, 200)
	for _, action := range []string{"submit", "approve"} {
		f.says(action+" an order without quotations", f.act(f.flowCompany, typed, action), http.StatusUnprocessableEntity, "asks for quotations before this order (three quotations)")
	}

	rfq := f.must("a request for quotation", f.create(f.first, "RFQ", map[string]any{
		"title": "Bolts", "status": "sent", "supplier_ids": []any{f.supplier}, "items": []map[string]any{{"product_id": item, "quantity": 10}},
	}), http.StatusCreated).data["id"]
	quote := f.must("the supplier's quotation", f.create(f.first, "VendorQuotation", map[string]any{
		"rfq_id": rfq, "supplier_id": f.supplier, "items": []map[string]any{{"product_id": item, "quantity": 10, "unit_price": 200}},
	}), http.StatusCreated).data["id"]
	awarded := f.must("award it", f.do(f.first, "awardRfq", map[string]any{"rfq_id": rfq, "quotation_id": quote}), http.StatusOK).data["purchase_order_id"]
	f.must("submit the awarded order", f.act(f.flowCompany, awarded, "submit"), http.StatusOK)
	f.is("the awarded order", "PurchaseOrder", awarded, "approved")

	f.turnOff(key)
	f.must("submit an order without quotations once the rule is off", f.act(f.clerk, typed, "submit"), http.StatusOK)
	f.is("the order without quotations", "PurchaseOrder", typed, "submitted")
}

func (f supplyFlow) adjustmentRule() {
	const key = "inventory.adjustment_policy"
	item := f.item(500, nil)
	f.adjusted("remove", item, 40, "Broken", "posted")
	f.holds("without a rule", item, 460)

	f.put(key, rule{reads: []string{"quantity_change", "adjustment_type"}, answers: []string{"allowed", "requires_approval", "max_qty", "reason"}, rows: [][]string{
		{`< -100`, ``, `false`, `false`, `null`, `"ask_the_owner_first"`},
		{`< -10`, ``, `true`, `true`, `null`, `"Losses over ten need the owner"`},
		{``, `"stolen"`, `true`, `false`, `0`, `"Every theft is looked into"`},
		{``, ``, `true`, `false`, `null`, `""`},
	}})
	f.adjusted("add", item, 40, "Found", "posted")
	f.adjusted("remove", item, 10, "Broken", "posted")
	f.says("a loss the rule refuses", f.adjust(f.clerk, "remove", item, 101, "Broken"), http.StatusUnprocessableEntity, "ask the owner first")
	f.holds("while nothing waits", item, 490)

	loss := f.adjusted("remove", item, 40, "Broken", "pending_approval")
	if loss["approval_note"] != "Losses over ten need the owner" {
		f.t.Fatalf("the clerk reads %v", loss["approval_note"])
	}
	f.waits("a loss", loss["id"], "Losses over ten need the owner")
	f.holds("while a loss waits", item, 490)
	f.must("approve the loss", f.decide(f.flowCompany, loss["id"], "approved"), http.StatusOK)
	f.holds("once the loss is approved", item, 450)

	theft := f.adjusted("stolen", item, 1, "Missing", "pending_approval")
	f.waits("a theft", theft["id"], "Every theft is looked into")
	f.must("reject the theft", f.decide(f.flowCompany, theft["id"], "rejected"), http.StatusOK)
	f.holds("once the theft is rejected", item, 450)

	f.turnOff(key)
	f.adjusted("stolen", item, 1, "Missing", "posted")
	f.adjusted("remove", item, 101, "Broken", "posted")
	f.holds("once the rule is off", item, 348)
}

// count hands in what was counted of one product.
func (f supplyFlow) count(by *flowCompany, product any, counted float64) map[string]any {
	f.t.Helper()
	return f.must("count stock", by.do(f.first, "createStockCount", map[string]any{
		"id": uuid.NewString(), "warehouse_id": f.warehouse, "items": []map[string]any{{"product_id": product, "counted_quantity": counted}},
	}), http.StatusOK).data
}

func (f supplyFlow) approveCount(by *flowCompany, count any) answer {
	f.t.Helper()
	return by.do(f.first, "approveStockCount", map[string]any{"stock_count_id": count})
}

func (f supplyFlow) countRule() {
	const key = "inventory.adjustment_policy"
	item := f.item(200, nil)
	counted := func(quantity float64) any {
		f.t.Helper()
		got := f.count(f.clerk, item, quantity)
		if got["approval_note"] != nil {
			f.t.Fatalf("counting %v is sent for approval: %v", quantity, got)
		}
		f.unasked("the count", got["stock_count_id"])
		return got["stock_count_id"]
	}
	f.must("approve a count without a rule", f.approveCount(f.clerk, counted(180)), http.StatusOK)
	f.holds("without a rule", item, 180)
	early := counted(160)

	f.put(key, rule{reads: []string{"quantity_change", "adjustment_type"}, answers: []string{"allowed", "requires_approval", "reason"}, rows: [][]string{
		{`< -10`, `"stock_count"`, `true`, `true`, `"Losses over ten need the owner"`},
		{``, ``, `true`, `false`, `""`},
	}})
	if got := f.must("the counter approves a count from before the rule", f.approveCount(f.clerk, early), http.StatusOK).data; got["status"] != "pending_approval" || got["approval_note"] != "Losses over ten need the owner" {
		f.t.Fatalf("a count from before the rule = %v", got)
	}
	f.waits("a count from before the rule", early, "Losses over ten need the owner")
	f.must("reject it", f.decide(f.flowCompany, early, "rejected"), http.StatusOK)
	f.is("the rejected count", "StockCount", early, "cancelled")
	f.holds("once the count is rejected", item, 180)

	short := f.count(f.clerk, item, 160)
	if short["approval_note"] != "Losses over ten need the owner" {
		f.t.Fatalf("a short count says %v", short)
	}
	f.waits("a short count", short["stock_count_id"], "Losses over ten need the owner")
	f.says("approve it past its request", f.approveCount(f.flowCompany, short["stock_count_id"]), http.StatusConflict, "waiting for approval")
	f.must("approve its request", f.decide(f.flowCompany, short["stock_count_id"], "approved"), http.StatusOK)
	if row := f.is("the approved count", "StockCount", short["stock_count_id"], "approved"); !decidedBy(row, key) {
		f.t.Fatalf("the count does not keep the rule that held it: %v", row["raw_payload"])
	}
	f.holds("once the count is approved", item, 160)
	f.must("approve a small loss", f.approveCount(f.clerk, counted(155)), http.StatusOK)
	f.must("approve a gain", f.approveCount(f.clerk, counted(195)), http.StatusOK)
	f.holds("counts the rule lets through", item, 195)

	f.turnOff(key)
	f.must("approve a count once the rule is off", f.approveCount(f.clerk, counted(100)), http.StatusOK)
	f.holds("once the rule is off", item, 100)
}

func (f supplyFlow) transferRule() {
	const key = "inventory.adjustment_policy"
	item, branch := f.item(300, nil), f.store("Branch "+uuid.NewString()[:8])
	// receive ships 50 and brings arrived of them.
	receive := func(by *flowCompany, arrived float64) (any, answer) {
		f.t.Helper()
		id := f.must("a transfer", f.clerk.do(f.first, "createStockTransfer", map[string]any{
			"from_warehouse_id": f.warehouse, "to_warehouse_id": branch, "items": []map[string]any{{"product_id": item, "quantity": 50}},
		}), http.StatusOK).data["transfer_id"]
		f.must("ship it", f.clerk.do(f.first, "shipStockTransfer", map[string]any{"transfer_id": id}), http.StatusOK)
		var line string
		if err := f.pool.QueryRow(f.t.Context(), `SELECT id FROM stock_transfer_items WHERE stock_transfer_id = $1`, id).Scan(&line); err != nil {
			f.t.Fatal(err)
		}
		return id, by.do(f.first, "receiveStockTransfer", map[string]any{
			"transfer_id": id, "items": []map[string]any{{"item_id": line, "received_quantity": arrived}},
		})
	}
	_, got := receive(f.clerk, 30)
	f.must("a transfer 20 short without a rule", got, http.StatusOK)
	f.holds("without a rule", item, 280)

	f.put(key, rule{reads: []string{"adjustment_type", "quantity_change"}, answers: []string{"allowed", "requires_approval", "reason"}, rows: [][]string{
		{`"transfer_loss"`, `< -30`, `false`, `false`, `"count_the_van_again"`},
		{`"transfer_loss"`, `< -10`, `true`, `true`, `"Losses over ten need the owner"`},
		{``, ``, `true`, `false`, `""`},
	}})
	_, got = receive(f.clerk, 10)
	f.says("a transfer the rule refuses", got, http.StatusUnprocessableEntity, "count the van again")
	id, got := receive(f.clerk, 30)
	f.says("a loss the clerk may not approve", got, http.StatusForbidden, "Losses over ten need the owner")
	f.is("the refused transfer", "StockTransfer", id, "in_transit")
	_, got = receive(f.clerk, 45)
	f.must("a loss the rule lets through", got, http.StatusOK)
	_, got = receive(f.flowCompany, 30)
	f.must("a loss the owner receives", got, http.StatusOK)

	f.turnOff(key)
	_, got = receive(f.clerk, 10)
	f.must("a transfer 40 short once the rule is off", got, http.StatusOK)
}

func (f supplyFlow) varianceRule() {
	const key = "receiving.variance_policy"
	item := f.item(0, nil)
	// receiver may receive orders and not approve them.
	receiver := peopleFlow{f.flowCompany}.clerk(map[string]string{"purchaseorder": "receive"}).flowCompany
	receive := func(by *flowCompany, quantity float64) (any, answer) {
		f.t.Helper()
		order := f.order(item, 100, 5)
		f.must("approve an order", f.act(f.flowCompany, order, "approve"), http.StatusOK)
		if id, _ := f.request(order); id != "" {
			f.must("approve its request", f.decide(f.flowCompany, order, "approved"), http.StatusOK)
		}
		return order, by.do(f.first, "receivePurchaseOrder", map[string]any{
			"purchase_order_id": order, "receipt_id": uuid.NewString(), "warehouse_id": f.warehouse,
			"lines": []map[string]any{{"product_id": item, "quantity": quantity}},
		})
	}
	warned := func(got answer) string { return fmt.Sprint(got.data["warnings"]) }
	_, got := receive(receiver, 40)
	if f.must("60 short without a rule", got, http.StatusOK); !strings.Contains(warned(got), "flagged for supervisor review") {
		f.t.Fatalf("60 short without a rule warns %s", warned(got))
	}
	_, got = receive(receiver, 105)
	f.says("5 more than ordered without a rule", got, http.StatusConflict, "")

	f.put(key, rule{reads: []string{"signed_variance_pct"}, answers: []string{"allowed", "action", "reason"}, rows: [][]string{
		{`> 20`, `false`, `"reject"`, `"send_the_rest_back"`},
		{`> 10`, `true`, `"require_approval"`, `"more than a tenth over"`},
		{`> 0`, `true`, `"warn"`, `"a little over"`},
		{`< -50`, `true`, `"require_approval"`, `"less than half arrived"`},
		{``, `true`, `"accept"`, `""`},
	}})
	order, got := receive(receiver, 105)
	if f.must("5 more under the rule", got, http.StatusOK); !strings.Contains(warned(got), "a little over") {
		f.t.Fatalf("5 more warns %s", warned(got))
	}
	f.is("the order 5 more came for", "PurchaseOrder", order, "received")
	_, got = receive(receiver, 130)
	f.says("30 more", got, http.StatusUnprocessableEntity, "send the rest back")
	_, got = receive(receiver, 115)
	f.says("15 more", got, http.StatusForbidden, "overage requires approval under receiving policy (more than a tenth over)")
	_, got = receive(receiver, 40)
	f.says("60 short", got, http.StatusForbidden, "short delivery requires approval under receiving policy (less than half arrived)")
	_, got = receive(receiver, 60)
	if f.must("40 short", got, http.StatusOK); got.data["warnings"] != nil {
		f.t.Fatalf("40 short warns %s", warned(got))
	}
	_, got = receive(f.flowCompany, 40)
	if f.must("60 short, received by the owner", got, http.StatusOK); !strings.Contains(warned(got), "short delivery approved under receiving policy (less than half arrived)") {
		f.t.Fatalf("60 short received by the owner warns %s", warned(got))
	}

	f.turnOff(key)
	_, got = receive(receiver, 40)
	f.must("60 short once the rule is off", got, http.StatusOK)
	_, got = receive(receiver, 105)
	f.says("5 more once the rule is off", got, http.StatusConflict, "")
}

// buying is what each place that says what to buy says of one item: the low
// stock list, the reorder plan, the orders drafted from it and the plan of the
// forecasts.
type buying struct {
	low                           bool
	listed, plan, draft, forecast float64
	priority, urgency             string
	held                          bool
}

func (f supplyFlow) reorderRule() {
	const key = "inventory.reorder.policy"
	// 8 left at a level of 10, and 30 left at a level of 10.
	short := f.item(8, map[string]any{"sku": "SHORT-" + uuid.NewString()[:8], "reorder_level": 10, "reorder_quantity": 24, "lead_time_days": 5})
	ample := f.item(30, map[string]any{"sku": "AMPLE-" + uuid.NewString()[:8], "reorder_level": 10, "reorder_quantity": 24, "lead_time_days": 5})
	for _, product := range []any{short, ample} {
		f.forecast(product)
	}
	rows := func(got answer, list string) []map[string]any {
		all, _ := got.data[list].([]any)
		out := make([]map[string]any, len(all))
		for i, row := range all {
			out[i], _ = row.(map[string]any)
		}
		return out
	}
	of := func(product any, ruled bool) buying {
		f.t.Helper()
		var out buying
		for _, row := range rows(f.must("the low stock list", f.do(f.first, "getLowStockItems", map[string]any{"limit": 100}), http.StatusOK), "items") {
			if row["product_id"] == product {
				out.low, out.listed, out.priority = true, conv.ToFloat64(row["suggested_quantity"]), conv.AsString(row["priority"])
			}
		}
		for _, row := range rows(f.must("the reorder plan", f.do(f.first, "getReorderPlan", map[string]any{}), http.StatusOK), "purchases") {
			if row["product_id"] == product {
				out.plan = conv.ToFloat64(row["quantity"])
			}
		}
		for _, row := range rows(f.must("the plan of the forecasts", f.do(f.first, "planReplenishment", map[string]any{}), http.StatusOK), "items") {
			if row["product_id"] == product {
				out.forecast, out.urgency, out.held = conv.ToFloat64(row["suggested_quantity"]), conv.AsString(row["urgency"]), row["held_back"] == true
			}
		}
		for _, order := range rows(f.must("draft the orders", f.do(f.first, "draftReorderOrders", map[string]any{"request_id": uuid.NewString()}), http.StatusOK), "orders") {
			if decidedBy(f.read("PurchaseOrder", order["id"]), key) != ruled {
				f.t.Fatalf("a drafted order says that the rule decided it: %v, want %v", !ruled, ruled)
			}
			out.draft += f.ordered(order["id"], product)
			f.must("throw the draft away", f.ask(http.MethodDelete, f.first, fmt.Sprintf("/api/v1/entities/PurchaseOrder/%v", order["id"]), nil), http.StatusOK, http.StatusNoContent)
		}
		return out
	}
	before := map[any]buying{short: of(short, false), ample: of(ample, false)}
	if got := before[short]; !got.low || got.plan != 24 || got.draft != 24 || got.listed != 0 || got.held || got.forecast <= 0 {
		f.t.Fatalf("8 left without a rule = %+v", got)
	}
	if got := before[ample]; got.low || got.plan != 0 || got.draft != 0 || got.held {
		f.t.Fatalf("30 left without a rule = %+v", got)
	}

	f.put(key, rule{reads: []string{"product_id"}, answers: []string{"low_stock_level", "reorder", "suggested_quantity", "priority"}, rows: [][]string{
		{fmt.Sprintf("%q", short), `null`, `false`, `null`, `""`},
		{fmt.Sprintf("%q", ample), `50`, `true`, `70`, `"urgent"`},
		{``, `null`, `true`, `null`, `"normal"`},
	}})
	if got := of(short, true); got.low || got.plan != 0 || got.draft != 0 || got.forecast != 0 || !got.held {
		f.t.Fatalf("an item the rule does not reorder = %+v", got)
	}
	if got := of(ample, true); !got.low || got.listed != 70 || got.plan != 70 || got.draft != 70 || got.forecast != 70 || got.held || got.priority != "urgent" {
		f.t.Fatalf("an item the rule reorders early = %+v", got)
	}

	f.turnOff(key)
	for product, was := range before {
		if got := of(product, false); got != was {
			f.t.Fatalf("once the rule is off = %+v, before it %+v", got, was)
		}
	}
}

// ordered is how much of a product an order orders.
func (f supplyFlow) ordered(order, product any) float64 {
	f.t.Helper()
	var out float64
	if err := f.pool.QueryRow(f.t.Context(), `SELECT COALESCE(SUM(quantity), 0)::float8 FROM purchase_order_items WHERE purchase_order_id = $1 AND product_id = $2`,
		fmt.Sprint(order), fmt.Sprint(product)).Scan(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// forecast publishes a forecast of the product from three months of sales, two
// a day.
func (f supplyFlow) forecast(product any) {
	f.t.Helper()
	now := time.Now().UTC()
	for month := 1; month <= 3; month++ {
		f.exec(`INSERT INTO stock_movements (id, tenant_id, company_id, product_id, warehouse_id, movement_type, quantity, moved_at) VALUES (gen_random_uuid()::text, $1, $2, $3, $4, 'sale', -60, $5)`,
			f.tenantID, f.companyID, product, f.warehouse, time.Date(now.Year(), now.Month()-time.Month(month), 15, 12, 0, 0, 0, time.UTC))
	}
	model := f.must("a forecast", f.create(f.first, "ForecastModel", map[string]any{
		"name": "Forecast " + uuid.NewString()[:8], "product_id": product, "model_type": "moving_average",
		"period": "month", "history_periods": 3, "horizon_periods": 3, "smoothing_window": 3,
	}), http.StatusCreated).data["id"]
	f.must("train it", f.do(f.first, "trainForecastModel", map[string]any{"id": model}), http.StatusOK)
	f.must("publish it", f.do(f.first, "publishForecast", map[string]any{"id": model}), http.StatusOK)
}

// Who approves an order, a stock count and a change of stock is what the
// company's own approval rule says; without one an order and a change of stock
// keep their usual approvers and a count needs none.
func (f supplyFlow) approvalRule() {
	const key = "approval.route"
	item := f.item(1000, nil)
	staff, supervisor, manager := f.as("inventory_staff"), f.as("supervisor"), f.as("manager")
	// Each is what somebody sends for approval, and what it is.
	sent := map[string]func() any{
		"PurchaseOrder": func() any {
			order := f.order(item, 10, 50)
			f.must("submit an order", f.act(f.clerk, order, "submit"), http.StatusOK)
			return order
		},
		"StockCount": func() any { return f.count(f.clerk, item, f.onHand(item)-20)["stock_count_id"] },
		"StockAdjustment": func() any {
			return f.must("a change over the limit of the role", f.adjust(staff, "remove", item, 150, "Broken"), http.StatusOK).data["id"]
		},
	}
	documents := slices.Sorted(maps.Keys(sent))
	usual := func(when string) {
		f.t.Helper()
		for _, entity := range documents {
			record := sent[entity]()
			if entity == "StockCount" {
				f.unasked(entity+" "+when, record)
				f.must("approve the count", f.approveCount(f.clerk, record), http.StatusOK)
				continue
			}
			f.waits(entity+" "+when, record, "")
			f.must(entity+" approved "+when, f.decide(supervisor, record, "approved"), http.StatusOK)
		}
	}
	usual("without a rule")

	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"stock_count"`, `> 90`, `false`, `"manager"`},
		{`"stock_count"`, ``, `true`, `""`},
		{`"purchase_order"`, ``, `false`, `"manager"`},
		{`"stock_adjustment"`, ``, `false`, `"manager"`},
		{``, ``, `false`, `"company_admin"`},
	}})
	for _, entity := range documents {
		record := sent[entity]()
		f.waits(entity+" under the rule", record, "")
		if got := f.decide(supervisor, record, "approved"); got.status < 400 {
			f.t.Fatalf("%s is approved by a role the rule does not name: %s", entity, got.body)
		}
		f.must(entity+" approved by the role the rule names", f.decide(manager, record, "approved"), http.StatusOK)
		want := map[string]string{"StockAdjustment": "posted"}[entity]
		if want == "" {
			want = "approved"
		}
		f.is(entity+" after its approval", entity, record, want)
	}
	small := f.count(f.clerk, item, f.onHand(item)-10)["stock_count_id"]
	f.unasked("a count the rule approves by itself", small)
	f.is("a count the rule approves by itself", "StockCount", small, "approved")

	f.turnOff(key)
	usual("once the rule is off")
}

// A document takes 500 lines, so what a supplier delivers beyond them goes on
// another order.
func (f supplyFlow) longOrder() {
	supplier := f.vendor()
	f.exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, price, cost_price, supplier_id, reorder_level, reorder_quantity)
		SELECT gen_random_uuid()::text, $1, $2, 'Nut ' || n, 'NUT-' || n, 9, 5, $3, 10, 24 FROM generate_series(1, 501) n`, f.tenantID, f.companyID, supplier)
	request := map[string]any{"request_id": uuid.NewString()}
	// drafted is how many lines each order of the supplier has.
	drafted := func() map[string]int {
		f.t.Helper()
		out := map[string]int{}
		for _, row := range f.must("draft what is low", f.do(f.first, "draftReorderOrders", request), http.StatusOK).data["orders"].([]any) {
			if order := row.(map[string]any); order["supplier_id"] == supplier {
				out[fmt.Sprint(order["id"])] = f.flowCompany.count(`purchase_order_items WHERE purchase_order_id = $1`, order["id"])
			}
		}
		return out
	}
	orders := drafted()
	if lines := slices.Sorted(maps.Values(orders)); !slices.Equal(lines, []int{1, 500}) {
		f.t.Fatalf("501 items are drafted as orders of %v lines", lines)
	}
	if again := drafted(); !maps.Equal(again, orders) {
		f.t.Fatalf("the same request drafts %v, and before %v", again, orders)
	}
}
