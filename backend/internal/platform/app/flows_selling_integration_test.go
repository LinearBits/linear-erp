//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// What the till and the order desk charge, refuse and ask a second person for
// follows the company's own rules at once, and is as it always was without one.
func TestFlowsSelling(t *testing.T) {
	f := newSellingFlow(t)
	t.Run("opening a till", func(t *testing.T) { f.in(t).openRule() })
	t.Run("closing a till", func(t *testing.T) { f.in(t).closeRule() })
	t.Run("how a sale is paid", func(t *testing.T) { f.in(t).checkoutRule() })
	t.Run("goods brought back", func(t *testing.T) { f.in(t).returnRule() })
	t.Run("a price or a discount typed by hand", func(t *testing.T) { f.in(t).overringRule() })
	t.Run("how much may come off", func(t *testing.T) { f.in(t).discountRule() })
	t.Run("the lowest price", func(t *testing.T) { f.in(t).minPriceRule() })
	t.Run("what a customer pays", func(t *testing.T) { f.in(t).priceRule() })
	t.Run("a gift card", func(t *testing.T) { f.in(t).giftCardRule() })
	t.Run("a tip", func(t *testing.T) { f.in(t).tipRule() })
}

// sellingFlow is a shop that sells a lamp for 100, not under 60, without tax.
// The administrator, a cashier and a manager each have a till of their own; a
// cashier may take off 10% alone.
type sellingFlow struct {
	*flowCompany
	cashier, manager *flowCompany
	lamp, customer   any
	warehouse        string
	tills            map[string]openTill
}

type openTill struct{ register, session string }

func newSellingFlow(t *testing.T) sellingFlow {
	c := newFlowCompany(t, 1)
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "is_default": true}), http.StatusCreated)
	f := sellingFlow{
		flowCompany: c, cashier: c.as("cashier"), manager: c.as("manager"),
		warehouse: uuid.NewString(), tills: map[string]openTill{},
	}
	c.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop floor')`, f.warehouse, c.tenantID, c.companyID)
	// A service, so no stock is needed to sell it.
	f.lamp = c.must("a product", c.create(c.first, "Product", map[string]any{
		"name": "Lamp", "sku": "L-" + uuid.NewString()[:8], "price": 100, "min_price": 60, "product_type": "service", "track_inventory": false,
	}), http.StatusCreated).data["id"]
	f.customer = f.buyer(map[string]any{})
	for _, who := range []*flowCompany{c, f.cashier, f.manager} {
		f.tills[who.userID] = f.open(who)
	}
	return f
}

func (f sellingFlow) in(t *testing.T) sellingFlow {
	f.flowCompany, f.cashier, f.manager = f.flowCompany.in(t), f.cashier.in(t), f.manager.in(t)
	return f
}

func (f sellingFlow) buyer(fields map[string]any) any {
	f.t.Helper()
	buyer := map[string]any{"full_name": "Ada " + uuid.NewString()[:8]}
	maps.Copy(buyer, fields)
	return f.must("a customer", f.create(f.first, "Customer", buyer), http.StatusCreated).data["id"]
}

// till is a closed till, and an employee who may work on it.
func (f sellingFlow) till(who *flowCompany) string {
	f.t.Helper()
	register := uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, $5, 'closed')`,
		register, f.tenantID, f.companyID, f.warehouse, "Till "+register[:8])
	if f.count("employees WHERE user_id = $1", who.userID) == 0 {
		f.exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status) VALUES ($1, $2, $3, $4, $5, 'active')`,
			uuid.NewString(), f.tenantID, f.companyID, who.userID, "Employee "+who.userID[:8])
	}
	return register
}

func (f sellingFlow) startShift(who *flowCompany, register string, float float64) answer {
	f.t.Helper()
	return who.do(f.first, "openPosSession", map[string]any{"register_id": register, "opening_balance": float})
}

func (f sellingFlow) open(who *flowCompany) openTill {
	f.t.Helper()
	register := f.till(who)
	opened := f.must("open a till", f.startShift(who, register, 100), http.StatusOK)
	session, _ := opened.data["session"].(map[string]any)
	return openTill{register: register, session: fmt.Sprint(session["id"])}
}

// cart is one lamp for 100 in cash; fields say what is different.
func (f sellingFlow) cart(who *flowCompany, fields map[string]any) map[string]any {
	till := f.tills[who.userID]
	sale := map[string]any{
		"register_id": till.register, "session_id": till.session, "warehouse_id": f.warehouse,
		"idempotency_key": uuid.NewString(), "payment_method": "cash",
		"items":    []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 100}},
		"subtotal": 100, "tax": 0, "total": 100, "amount_received": 100,
	}
	maps.Copy(sale, fields)
	return sale
}

// ring sells a cart.
func (f sellingFlow) ring(who *flowCompany, fields map[string]any) answer {
	f.t.Helper()
	return who.do(f.first, "processSaleTransaction", f.cart(who, fields))
}

// off is a sale with so much taken off by hand: as a discount, or as a new
// price typed on the line.
func (f sellingFlow) off(amount float64, newPrice bool, approved any) map[string]any {
	line := map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 100, "discount_total": amount}
	if newPrice {
		line["price_override"] = true
	}
	sale := map[string]any{"items": []any{line}, "discount": amount, "total": 100 - amount, "amount_received": 100 - amount}
	if approved != nil {
		sale["discount_approval_token"] = approved
	}
	return sale
}

// approved has the manager allow what was refused and returns the approval.
func (f sellingFlow) approved(who *flowCompany, refusal answer) any {
	f.t.Helper()
	binding := map[string]any{
		"approval_action": refusal.details["approval_action"], "approval_resource_id": refusal.details["resource_id"], "approval_amount": refusal.details["amount"],
	}
	asked := f.must("ask for the approval", who.do(f.first, "requestPosRemoteApproval", binding), http.StatusOK)
	binding["id"], binding["decision"] = asked.data["id"], "approve"
	f.must("approve it", f.manager.do(f.first, "decidePosRemoteApproval", binding), http.StatusOK)
	got := f.must("collect the approval", who.do(f.first, "claimPosRemoteApproval", map[string]any{"id": asked.data["id"]}), http.StatusOK)
	return got.data["approval_token"]
}

func (f sellingFlow) takes(what string, got answer) answer {
	f.t.Helper()
	return f.must(what, got, http.StatusOK)
}

// says checks a refusal by the start of its words.
func (f sellingFlow) says(what string, got answer, status int, words string) answer {
	f.t.Helper()
	if got.status != status || !strings.HasPrefix(got.message, words) {
		f.t.Fatalf("%s: answered %d %q, want %d %q\n%s", what, got.status, got.message, status, words, got.body)
	}
	return got
}

// because checks which rule of the company a refusal leads to, "" for none.
func (f sellingFlow) because(key string, refusal answer) answer {
	f.t.Helper()
	if named, _ := refusal.details["rule"].(string); named != key {
		f.t.Fatalf("%q names the rule %q, want %q", refusal.message, named, key)
	}
	return refusal
}

// asks checks that somebody else has to approve a sale, and why.
func (f sellingFlow) asks(what string, got answer, why string) answer {
	f.t.Helper()
	f.says(what, got, http.StatusForbidden, why)
	if got.details["reason"] != "approval_required" || got.details["approval_action"] != "apply_discount" {
		f.t.Fatalf("%s: asks for %v", what, got.details)
	}
	return got
}

func (f sellingFlow) openRule() {
	const key = "pos.session.open"
	newcomer := f.as("cashier")
	register := f.till(newcomer)
	closed := func() { f.exec(`UPDATE registers SET status = 'closed' WHERE id = $1`, register) }
	isClosed := func() bool { return f.count(`registers WHERE id = $1 AND status = 'closed'`, register) == 1 }

	f.takes("start with 100", f.startShift(newcomer, register, 100))
	closed()
	f.takes("open the register again", f.startShift(newcomer, register, 100))
	closed()

	f.put(key, rule{reads: []string{"opening_float", "cashier_role"}, answers: []string{"allowed", "require_manager", "rejection_reason"}, rows: [][]string{
		{`> 50`, `"cashier"`, `false`, `false`, `"Start with 50 or less"`},
		{``, ``, `true`, `false`, ``},
	}})
	f.because(key, f.says("open it again under the rule", f.startShift(newcomer, register, 100), http.StatusUnprocessableEntity, "Start with 50 or less"))
	if !isClosed() {
		f.t.Fatal("the register was opened although the rule refused it")
	}
	another := f.as("cashier")
	theirs := f.till(another)
	f.because(key, f.says("start a shift under the rule", f.startShift(another, theirs, 100), http.StatusUnprocessableEntity, "Start with 50 or less"))
	f.takes("start a shift the rule allows", f.startShift(another, theirs, 50))

	f.turnOff(key)
	f.takes("open it again without the rule", f.startShift(newcomer, register, 100))
	if isClosed() {
		f.t.Fatal("the register is still closed")
	}
}

func (f sellingFlow) closeRule() {
	const key = "pos.session.close"
	// shift is a cashier with 100 in the drawer.
	shift := func() (*flowCompany, string) {
		who := f.as("cashier")
		return who, f.open(who).session
	}
	count := func(who *flowCompany, session string, cash float64, again bool) answer {
		return who.do(f.first, "sessionOperations", map[string]any{
			"action": "close_session", "session_id": session, "recount_confirmed": again,
			"session_update": map[string]any{"closing_balance": cash, "notes": "Gave too much change"},
		})
	}
	force := func(session string, approval any) answer {
		return f.manager.do(f.first, "sessionOperations", map[string]any{
			"action": "force_close_session", "session_id": session, "approval_token": approval,
			"updates": map[string]any{"status": "force_closed", "close_reason": "force_closed", "notes": "Went home"},
		})
	}
	status := func(session string) any { return f.read("CashierSession", session)["status"] }

	who, session := shift()
	if closed := f.takes("a drawer that is 2 short", count(who, session, 98, false)); closed.data["warning"] != nil {
		f.t.Fatalf("a warning without a rule: %v", closed.data["warning"])
	}
	_, session = shift()
	f.takes("a forced close", force(session, nil))

	f.put(key, rule{
		reads:   []string{"forced", "shortage", "recount_confirmed"},
		answers: []string{"variance_action", "require_recount", "rejection_reason"},
		rows: [][]string{
			{`true`, ``, ``, `"block"`, `false`, `"Count the drawer with the cashier"`},
			{``, `> 0`, `false`, `"allow"`, `true`, `"Count it again"`},
			{``, `> 0`, `true`, `"warn"`, `true`, `"Tell Sara what is missing"`},
			{``, ``, ``, `"allow"`, `false`, ``},
		},
	})
	who, session = shift()
	first := f.because(key, f.says("the first count", count(who, session, 98, false), http.StatusUnprocessableEntity, "Count it again"))
	if first.details["reason"] != "recount_required" || status(session) != "open" {
		f.t.Fatalf("a recount: %v, the session is %v", first.details, status(session))
	}
	if again := f.takes("the second count", count(who, session, 98, true)); again.data["warning"] != "Tell Sara what is missing" {
		f.t.Fatalf("the close warns %v", again.data["warning"])
	}
	if notes := fmt.Sprint(f.read("CashierSession", session)["notes"]); !strings.Contains(notes, "Gave too much change") || !strings.Contains(notes, "Tell Sara what is missing") {
		f.t.Fatalf("the session keeps %q", notes)
	}
	who, session = shift()
	if exact := f.takes("a drawer that is right", count(who, session, 100, false)); exact.data["warning"] != nil {
		f.t.Fatalf("a warning about nothing: %v", exact.data["warning"])
	}
	_, session = shift()
	held := f.because(key, f.says("a forced close under the rule", force(session, nil), http.StatusUnprocessableEntity, "Count the drawer with the cashier"))
	if held.details["approval_action"] != "force_close_session" || status(session) != "open" {
		f.t.Fatalf("a forced close asks for %v, the session is %v", held.details, status(session))
	}

	f.turnOff(key)
	f.takes("a forced close without the rule", force(session, nil))
	who, session = shift()
	f.takes("a short drawer without the rule", count(who, session, 98, false))
}

func (f sellingFlow) checkoutRule() {
	const key = "pos.checkout.validate"
	split := func(cash float64) map[string]any {
		return map[string]any{"payment_method": "split", "split_payments": []any{
			map[string]any{"method": "cash", "amount": cash}, map[string]any{"method": "card", "amount": 100 - cash},
		}}
	}
	f.takes("60 in cash and 40 by card", f.ring(f.cashier, split(60)))

	f.put(key, rule{
		reads:   []string{"channel", "payment_method", "payment_amounts.cash", "customer_id"},
		answers: []string{"valid", "rejection_reason"},
		rows: [][]string{
			{`"pos"`, `"split"`, `> 50`, ``, `false`, `"Take no more than 50 in cash beside a card"`},
			{`"pos"`, `"card"`, `== 0`, `== ""`, `false`, `"Name the customer of a card sale"`},
			{``, ``, ``, ``, `true`, ``},
		},
	})
	f.because(key, f.says("60 in cash under the rule", f.ring(f.cashier, split(60)), http.StatusUnprocessableEntity, "Take no more than 50 in cash beside a card"))
	f.takes("40 in cash and 60 by card", f.ring(f.cashier, split(40)))
	f.takes("all of it in cash", f.ring(f.cashier, nil))
	f.because(key, f.says("a card sale to nobody", f.ring(f.cashier, map[string]any{"payment_method": "card"}), http.StatusUnprocessableEntity, "Name the customer of a card sale"))
	f.takes("a card sale to a customer", f.ring(f.cashier, map[string]any{"payment_method": "card", "customer_id": f.customer}))
	// The till asks before it takes the money, with the same amounts.
	asked := f.takes("the till asks", f.cashier.do(f.first, "evaluatePosCheckoutValidate", map[string]any{
		"item_count": 1, "cart_total": 100, "payment_method": "split", "amount_received": 100, "payment_amounts": map[string]any{"cash": 60, "card": 40},
	}))
	if asked.data["valid"] != false || asked.data["rejection_reason"] != "Take no more than 50 in cash beside a card" {
		f.t.Fatalf("the till is told %v", asked.data)
	}

	f.turnOff(key)
	f.takes("60 in cash without the rule", f.ring(f.cashier, split(60)))
}

func (f sellingFlow) returnRule() {
	const key = "pos.return.policy"
	till := f.tills[f.userID]
	giveBack := func(reason string) answer {
		sold := f.takes("a sale", f.ring(f.flowCompany, nil))
		return f.do(f.first, "processReturn", map[string]any{
			"sale_id": sold.data["sale_id"], "idempotency_key": uuid.NewString(), "reason": reason, "refund_method": "cash",
			"register_id": till.register, "session_id": till.session,
			"items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "reason": reason}},
		})
	}
	f.takes("a damaged lamp", giveBack("Damaged in transit"))

	f.put(key, rule{reads: []string{"reason_code"}, answers: []string{"allowed", "restocking_fee_pct", "rejection_reason"}, rows: [][]string{
		{`"damaged"`, `false`, `0`, `"The carrier pays for this"`},
		{``, `true`, `0`, ``},
	}})
	f.because(key, f.says("a damaged lamp under the rule", giveBack("Damaged in transit"), http.StatusUnprocessableEntity, "The carrier pays for this"))
	f.takes("a lamp that does not work", giveBack("Defective"))

	f.turnOff(key)
	f.takes("a damaged lamp without the rule", giveBack("Damaged in transit"))
}

func (f sellingFlow) overringRule() {
	const key = "pos.overring.policy"
	f.takes("a new price without a rule", f.ring(f.cashier, f.off(8, true, nil)))

	f.put(key, rule{reads: []string{"operation", "amount", "cashier_role"}, answers: []string{"requires_manager_pin", "rejection_reason"}, rows: [][]string{
		{`"price_override"`, `> 5`, ``, `true`, `"Sara sets the prices"`},
		{`"discount"`, `> 6`, `"cashier"`, `true`, ``},
		{``, ``, ``, `false`, ``},
	}})
	asked := f.takes("the till asks before it takes a price", f.cashier.do(f.first, "evaluateOverringPolicy", map[string]any{"amount": 8, "cashier_role": "cashier", "operation": "price_override"}))
	if asked.data["requires_manager_pin"] != true || asked.data["rule"] != key {
		f.t.Errorf("the till is told %v, want a manager for the company's rule", asked.data)
	}
	f.takes("a small change of price", f.ring(f.cashier, f.off(5, true, nil)))
	f.takes("a small discount", f.ring(f.cashier, f.off(6, false, nil)))
	f.because(key, f.asks("a larger discount", f.ring(f.cashier, f.off(8, false, nil)), "a manager has to approve this discount"))
	f.because(key, f.asks("a new price of the administrator", f.ring(f.flowCompany, f.off(8, true, nil)), "Sara sets the prices"))
	refusal := f.because(key, f.asks("a new price", f.ring(f.cashier, f.off(8, true, nil)), "Sara sets the prices"))
	f.takes("a new price Sara approved", f.ring(f.cashier, f.off(8, true, f.approved(f.cashier, refusal))))

	f.turnOff(key)
	f.takes("a new price after the rule", f.ring(f.cashier, f.off(8, true, nil)))
}

// order is a sales order for one lamp at this price, and confirmed what
// becomes of it when the administrator confirms it.
func (f sellingFlow) order(price, discount float64) any {
	f.t.Helper()
	return f.must("an order", f.create(f.first, "SalesOrder", map[string]any{
		"customer_id": f.customer, "status": "pending",
		"items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": price, "discount": discount}},
	}), http.StatusCreated).data["id"]
}

func (f sellingFlow) confirmed(what string, order any, status, why string) {
	f.t.Helper()
	f.must(what, f.edit(f.first, "SalesOrder", order, map[string]any{"status": "confirmed"}), http.StatusOK)
	got := f.read("SalesOrder", order)
	if note, _ := got["approval_note"].(string); got["status"] != status || !strings.Contains(note, why) {
		f.t.Fatalf("%s: the order is %v, %q; want %s, %q", what, got["status"], note, status, why)
	}
}

func (f sellingFlow) discountRule() {
	const key = "sales.discount_approval"
	overLimit := "a 15% discount is over your 10% limit; it needs approval"
	f.takes("5% off without a rule", f.ring(f.cashier, f.off(5, false, nil)))
	f.because("", f.asks("15% off without a rule", f.ring(f.cashier, f.off(15, false, nil)), overLimit))
	f.confirmed("an order with 5% off without a rule", f.order(100, 5), "confirmed", "")
	// The discount sheet says beforehand whether somebody has to approve.
	hint := func(pct float64) map[string]any {
		return f.takes("the discount sheet asks", f.cashier.do(f.first, "evaluateDiscountApproval", map[string]any{
			"discount_pct": pct, "role": "cashier", "sale_total": 100,
		})).data
	}
	if got := hint(5); got["auto_approve"] != true || got["requires_manager"] != false {
		f.t.Fatalf("within the limit the sheet says %v", got)
	}
	if got := hint(15); got["requires_manager"] != true || !strings.HasPrefix(fmt.Sprint(got["rejection_reason"]), "This discount is above your limit") {
		f.t.Fatalf("over the limit the sheet says %v", got)
	}

	f.put(key, rule{reads: []string{"discount_pct", "role_limit_pct"}, answers: []string{"requires_manager", "auto_approve", "rejection_reason"}, rows: [][]string{
		{`> 12`, `== 10`, `false`, `true`, ``},
		{`> 3`, ``, `true`, `true`, `"More than 3% off takes two people"`},
		{``, ``, `false`, `true`, ``},
	}})
	f.takes("2% off", f.ring(f.cashier, f.off(2, false, nil)))
	f.takes("15% off, which the rule allows a cashier", f.ring(f.cashier, f.off(15, false, nil)))
	f.because(key, f.asks("5% off by the administrator", f.ring(f.flowCompany, f.off(5, false, nil)), "More than 3% off takes two people"))
	refusal := f.because(key, f.asks("5% off by the cashier", f.ring(f.cashier, f.off(5, false, nil)), "More than 3% off takes two people"))
	f.takes("5% off, approved", f.ring(f.cashier, f.off(5, false, f.approved(f.cashier, refusal))))
	f.confirmed("an order with 5% off", f.order(100, 5), "pending_approval", "More than 3% off takes two people")
	f.confirmed("an order with 2% off", f.order(100, 2), "confirmed", "")

	f.turnOff(key)
	f.takes("5% off after the rule", f.ring(f.cashier, f.off(5, false, nil)))
	f.because("", f.asks("15% off after the rule", f.ring(f.cashier, f.off(15, false, nil)), overLimit))
	f.confirmed("an order with 5% off after the rule", f.order(100, 5), "confirmed", "")
}

func (f sellingFlow) minPriceRule() {
	const key = "pricing.min_price_guard"
	send := func(price float64) answer {
		quote := f.must("a quotation", f.create(f.first, "Quotation", map[string]any{
			"customer_id": f.customer, "status": "draft", "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": price}},
		}), http.StatusCreated).data["id"]
		return f.edit(f.first, "Quotation", quote, map[string]any{"status": "sent"})
	}
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'sales', 'layaway', 'true')`,
		uuid.NewString(), f.tenantID, f.companyID)
	setAside := func() answer {
		till := f.tills[f.userID]
		return f.do(f.first, "quoteLayaway", map[string]any{
			"register_id": till.register, "session_id": till.session, "customer_id": f.customer,
			"lines": []any{map[string]any{"product_id": f.lamp, "quantity": 1}},
		})
	}
	asBefore := func(when string) {
		f.t.Helper()
		f.takes("45 off by the administrator "+when, f.ring(f.flowCompany, f.off(45, false, nil)))
		f.confirmed("an order at 55 "+when, f.order(55, 0), "confirmed", "")
		f.takes("a quotation at 55 "+when, send(55))
		f.takes("a lamp set aside "+when, setAside())
	}
	asBefore("without a rule")

	f.put(key, rule{reads: []string{"final_price"}, answers: []string{"allowed", "floor_price", "reason"}, rows: [][]string{
		{`< 75`, `false`, ``, `"Never under 75"`},
		{`< 90`, `true`, `90`, ``},
		{``, `true`, ``, ``},
	}})
	f.takes("8 off", f.ring(f.cashier, f.off(8, false, nil)))
	f.because(key, f.asks("30 off by the administrator", f.ring(f.flowCompany, f.off(30, false, nil)), "Lamp: Never under 75"))
	refusal := f.because(key, f.asks("20 off, under the floor of the rule", f.ring(f.flowCompany, f.off(20, false, nil)), "Lamp would sell below its minimum price; it needs approval"))
	f.takes("20 off, approved", f.ring(f.flowCompany, f.off(20, false, f.approved(f.flowCompany, refusal))))
	f.confirmed("an order at 70", f.order(70, 0), "pending_approval", "Lamp: Never under 75")
	f.confirmed("an order at 95", f.order(95, 0), "confirmed", "")
	f.because(key, f.says("a quotation at 70", send(70), http.StatusUnprocessableEntity, "Lamp: Never under 75. Change the price before you send the quotation, or raise a sales order, which can be approved."))
	f.takes("a quotation at 95", send(95))
	f.takes("a lamp set aside at 100", setAside())
	f.put(key, rule{reads: []string{"quantity"}, answers: []string{"allowed", "reason"}, rows: [][]string{{`1`, `false`, `"Only sold in pairs"`}, {``, `true`, ``}}})
	f.because(key, f.says("a lamp set aside at a price nobody may take", setAside(), http.StatusUnprocessableEntity, "Lamp: Only sold in pairs. These goods cannot be set aside at this price."))

	// It may also let a product go for less than its own minimum.
	f.put(key, rule{reads: []string{"final_price"}, answers: []string{"allowed"}, rows: [][]string{{``, `true`}}})
	supervisor := f.as("supervisor")
	f.exec(`UPDATE products SET min_price = 95 WHERE id = $1`, f.lamp)
	f.tills[supervisor.userID] = f.open(supervisor)
	f.takes("10 off a lamp that may not go under 95", f.ring(supervisor, f.off(10, false, nil)))
	f.turnOff(key)
	f.because("", f.asks("10 off it after the rule", f.ring(supervisor, f.off(10, false, nil)), "Lamp would sell below its minimum price; it needs approval"))
	f.exec(`UPDATE products SET min_price = 60 WHERE id = $1`, f.lamp)
	asBefore("after the rule")
}

func (f sellingFlow) priceRule() {
	const key = "pricing.resolve"
	record := func(entity string, fields map[string]any) any {
		f.t.Helper()
		return f.must("a "+entity, f.create(f.first, entity, fields), http.StatusCreated).data["id"]
	}
	group := record("CustomerGroup", map[string]any{"name": "Wholesale"})
	list := record("PriceList", map[string]any{"name": "Builders", "status": "active"})
	tier := record("MembershipTier", map[string]any{"name": "Friend", "status": "active", "period_months": 12, "price": 0, "discount_percent": 10})
	trader, visitor := f.buyer(map[string]any{"customer_group_id": group}), f.buyer(map[string]any{"country": "Egypt"})
	builder, member := f.buyer(map[string]any{"price_list_id": list}), f.buyer(nil)
	record("Member", map[string]any{"customer_id": member, "membership_tier_id": tier, "status": "active"})

	costs := func(what string, customer any, channel, want string) {
		f.t.Helper()
		got := f.takes(what, f.do(f.first, "resolvePrice", map[string]any{"product_id": f.lamp, "customer_id": customer, "quantity": 1, "channel": channel}))
		price, err := decimal.NewFromString(fmt.Sprint(got.data["final_price"]))
		if err != nil || !price.Equal(decimal.RequireFromString(want)) {
			f.t.Fatalf("%s: costs %v, want %s\n%s", what, got.data["final_price"], want, got.body)
		}
	}
	pays := func(customer any, price float64) answer {
		return f.ring(f.cashier, map[string]any{
			"customer_id": customer, "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": price}},
			"subtotal": price, "total": price, "amount_received": price,
		})
	}
	asBefore := func(when string) {
		f.t.Helper()
		for _, channel := range []string{"pos", "sales_order"} {
			costs("a trader "+when, trader, channel, "100")
			costs("a builder "+when, builder, channel, "100")
			costs("a visitor "+when, visitor, channel, "100")
			costs("a member "+when, member, channel, "90")
		}
		f.takes("a trader pays 100 "+when, pays(trader, 100))
	}
	asBefore("without a rule")

	f.put(key, rule{
		reads:   []string{"customer_group", "channel", "region", "price_list_id", "member_discount_pct"},
		answers: []string{"unit_price", "price_source", "customer_discount"},
		rows: [][]string{
			{`"Wholesale"`, `"pos"`, ``, ``, ``, `70`, `"trade"`, ``},
			{`"Wholesale"`, `"sales"`, ``, ``, ``, `65`, `"trade"`, ``},
			{``, ``, `"Egypt"`, ``, ``, `95`, `"export"`, ``},
			{``, ``, ``, fmt.Sprintf(`"%v"`, list), ``, `80`, `"builders"`, ``},
			{``, ``, ``, ``, `>= 10`, `85`, `"club"`, `false`},
			{``, ``, ``, ``, ``, `base_price`, `"base_price"`, ``},
		},
	})
	costs("a trader at the till", trader, "pos", "70")
	costs("a trader at the order desk", trader, "sales_order", "65")
	costs("a visitor from Egypt", visitor, "pos", "95")
	costs("a builder with a price list", builder, "pos", "80")
	costs("a member", member, "pos", "85")
	costs("anybody else", f.customer, "pos", "100")
	costs("nobody named, at the order desk", nil, "sales_order", "100")
	f.takes("the trader pays 70", pays(trader, 70))
	if again := pays(trader, 100); again.status == http.StatusOK {
		f.t.Fatal("the trader paid 100 although the rule says 70")
	}

	f.turnOff(key)
	asBefore("after the rule")
}

func (f sellingFlow) giftCardRule() {
	const key = "promotions.gift_card.rules"
	member := f.buyer(nil)
	f.exec(`INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, tier) VALUES ($1, $2, $3, $4, 'Gold')`,
		uuid.NewString(), f.tenantID, f.companyID, member)
	card := f.must("a gift card", f.ask(http.MethodPost, f.first, "/api/v1/giftcards/issue", map[string]any{
		"amount": 200, "idempotency_key": uuid.NewString(), "funding": "goodwill", "reason": "Opening week",
	}), http.StatusOK, http.StatusCreated).data
	pays := func(customer any) answer {
		checked := f.takes("the PIN", f.ask(http.MethodPost, f.first, "/api/v1/giftcards/verify", map[string]any{"code": card["card_number"], "pin": card["pin"]}))
		return f.ring(f.flowCompany, map[string]any{
			"customer_id": customer, "amount_received": 70,
			"gift_card_redemptions": []any{map[string]any{"card_id": card["id"], "amount": 30}},
			"gift_card_tokens":      map[string]any{fmt.Sprint(card["id"]): checked.data["redemption_token"]},
		})
	}
	f.takes("30 from the card without a rule", pays(f.customer))

	f.put(key, rule{reads: []string{"customer_tier"}, answers: []string{"allowed", "reason"}, rows: [][]string{
		{`"gold"`, `true`, ``}, {``, `false`, `"Gold members only"`},
	}})
	f.takes("30 from the card of a gold member", pays(member))
	f.because(key, f.says("30 from the card of somebody else", pays(f.customer), http.StatusUnprocessableEntity, "gift card redemption blocked by promotion policy: Gold members only"))

	f.turnOff(key)
	f.takes("30 from the card after the rule", pays(f.customer))
}

func (f sellingFlow) tipRule() {
	const key = "tips.guard_policy"
	tipped := func(who *flowCompany, tip float64) answer {
		return f.ring(who, map[string]any{"tip_amount": tip, "amount_received": 100 + tip})
	}
	f.takes("a tip of 60 without a rule", tipped(f.cashier, 60))

	f.put(key, rule{reads: []string{"operation", "tip_pct"}, answers: []string{"allowed", "requires_approval", "max_tip_pct", "reason"}, rows: [][]string{
		{`"checkout"`, `> 50`, `false`, `true`, `100`, `"typed_by_mistake"`},
		{`"checkout"`, `> 40`, `true`, `false`, `40`, ``},
		{`"checkout"`, `> 10`, `true`, `true`, `40`, `"large_tip"`},
		{``, ``, `true`, `false`, `40`, ``},
	}})
	f.because(key, f.says("a tip of 60", tipped(f.flowCompany, 60), http.StatusUnprocessableEntity, "This tip cannot be taken: typed by mistake. Enter a smaller tip."))
	f.because(key, f.says("a tip of 45", tipped(f.flowCompany, 45), http.StatusUnprocessableEntity, "The tip is 45% of the sale and at most 40% is taken. Enter a smaller tip."))
	f.because(key, f.says("a tip of 20 taken by a cashier", tipped(f.cashier, 20), http.StatusForbidden, "This tip needs a supervisor or a manager: large tip."))
	f.takes("a tip of 20 taken by the manager", tipped(f.manager, 20))
	f.takes("a tip of 5", tipped(f.cashier, 5))

	f.turnOff(key)
	f.takes("a tip of 60 after the rule", tipped(f.cashier, 60))
}
