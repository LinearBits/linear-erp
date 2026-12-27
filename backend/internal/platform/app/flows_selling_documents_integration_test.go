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

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The promotions a cart gets, what customers may owe, what becomes of a return
// request and who sets goods aside follow the company's own rules at once, and
// are as they always were without one.
func TestFlowsSellingDocuments(t *testing.T) {
	f := documentsFlow{newSellingFlow(t)}
	t.Run("the promotions a cart gets", func(t *testing.T) { f.in(t).promotionsRule() })
	t.Run("promotions that come together", func(t *testing.T) { f.in(t).stackingRule() })
	t.Run("an order from the online page", func(t *testing.T) { f.in(t).onlineOrder() })
	t.Run("a sale on account", func(t *testing.T) { f.in(t).accountRule() })
	t.Run("an order on credit", func(t *testing.T) { f.in(t).orderCreditRule() })
	t.Run("who approves an order", func(t *testing.T) { f.in(t).orderApprovalRule() })
	t.Run("goods brought back late", func(t *testing.T) { f.in(t).lateReturnRule() })
	t.Run("a return request", func(t *testing.T) { f.in(t).returnRequestRule() })
	t.Run("goods set aside", func(t *testing.T) { f.in(t).layawayRule() })
}

type documentsFlow struct{ sellingFlow }

func (f documentsFlow) in(t *testing.T) documentsFlow {
	f.sellingFlow = f.sellingFlow.in(t)
	return f
}

// running is a promotion that is on until it is over.
func (f documentsFlow) running(name string, fields map[string]any) (id any, over func()) {
	f.t.Helper()
	row := map[string]any{"name": name, "stackable": true}
	maps.Copy(row, fields)
	id = f.must("a promotion", f.create(f.first, "Promotion", row), http.StatusCreated).data["id"]
	f.takes("launch the promotion", f.do(f.first, "launchPromotion", map[string]any{"id": id}))
	return id, func() {
		f.takes("end the promotion", f.do(f.first, "expirePromotion", map[string]any{"id": id}))
	}
}

// gets checks which promotions a cart with lamps gets and what they take off,
// as in "Members, Spring 15", and returns the answer.
func (f documentsFlow) gets(what string, cart map[string]any, want string) map[string]any {
	f.t.Helper()
	ask := map[string]any{"channel": "pos", "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1}}}
	maps.Copy(ask, cart)
	got := f.takes(what, f.do(f.first, "applyPromotions", ask))
	applied, _ := got.data["applied_promotions"].([]any)
	var names []string
	for _, p := range applied {
		promotion, _ := p.(map[string]any)
		names = append(names, fmt.Sprint(promotion["promotion_name"]))
	}
	slices.Sort(names)
	if gets := strings.TrimSpace(strings.Join(names, ", ") + " " + fmt.Sprint(got.data["total_discount"])); gets != want {
		f.t.Fatalf("%s: the cart gets %q, want %q\n%s", what, gets, want, got.body)
	}
	return got.data
}

// claims rings up a lamp with so much off by promotions, given as the id and
// the code that was entered.
func (f documentsFlow) claims(off float64, sale map[string]any, promotions ...[2]any) answer {
	f.t.Helper()
	claimed := make([]any, len(promotions))
	for i, p := range promotions {
		claimed[i] = map[string]any{"promotion_id": p[0], "coupon_code": p[1]}
	}
	fields := map[string]any{"applied_promotions": claimed, "discount": off, "total": 100 - off, "amount_received": 100 - off}
	maps.Copy(fields, sale)
	return f.ring(f.cashier, fields)
}

func (f documentsFlow) promotionsRule() {
	const key = "promotions.apply"
	group := f.must("a customer group", f.create(f.first, "CustomerGroup", map[string]any{"name": "Trade"}), http.StatusCreated).data["id"]
	trader := f.buyer(map[string]any{"customer_group_id": group})
	spring, over := f.running("Spring", map[string]any{"promotion_type": "percentage", "discount_value": 10})
	defer over()
	members, over := f.running("Members", map[string]any{
		"promotion_type": "fixed_amount", "discount_value": 5, "requires_coupon_code": true, "coupon_code": "VIP5",
	})
	defer over()
	asBefore := func(when string) {
		f.t.Helper()
		f.gets("a cart "+when, nil, "Spring 10")
		f.gets("a cart with a code "+when, map[string]any{"coupons": []any{"vip5"}}, "Members, Spring 15")
		f.gets("the cart of a trader "+when, map[string]any{"customer_id": trader}, "Spring 10")
		f.gets("an online order "+when, map[string]any{"channel": "web"}, "Spring 10")
		f.takes("a sale to a trader "+when, f.claims(15, map[string]any{"customer_id": trader}, [2]any{spring}, [2]any{members, "VIP5"}))
	}
	asBefore("without a rule")

	// The last three answers only repeat what the rule was told. They are no
	// longer offered, and a rule that gives them can still be published.
	three := fmt.Sprintf(`some($, #.sku == %q and #.quantity >= 3)`, f.read("Product", f.lamp)["sku"])
	f.put(key, rule{
		reads:   []string{"channel", "customer_group", "coupons", "items"},
		answers: []string{"auto_apply", "max_total_discount_pct", "cart_total", "total_discount", "final_total"},
		rows: [][]string{
			{`"web"`, ``, ``, ``, `false`, `50`, `cart_total`, `0`, `cart_total`},
			{``, `"Trade"`, ``, ``, `false`, `4`, `cart_total`, `0`, `cart_total`},
			{``, ``, `some($, # == "VIP5")`, ``, `true`, `12`, `cart_total`, `0`, `cart_total`},
			{``, ``, ``, three, `true`, `6`, `cart_total`, `0`, `cart_total`},
			{``, ``, ``, ``, `true`, `50`, `cart_total`, `0`, `cart_total`},
		},
	})
	const notAutomatic = "promotions are not applied automatically for this cart"
	f.gets("a cart", nil, "Spring 10")
	f.gets("three lamps", map[string]any{"items": []any{map[string]any{"product_id": f.lamp, "quantity": 3}}}, "Spring 18")
	f.gets("a cart with a code", map[string]any{"coupons": []any{"vip5"}}, "Members, Spring 12")
	f.gets("an online order", map[string]any{"channel": "web"}, "0")
	left := f.gets("the cart of a trader", map[string]any{"customer_id": trader}, "0")
	if why, _ := left["rejected"].(map[string]any); why[fmt.Sprint(spring)] != notAutomatic {
		f.t.Fatalf("the trader is told %v", left["rejected"])
	}
	f.gets("the cart of a trader with a code", map[string]any{"customer_id": trader, "coupons": []any{"VIP5"}}, "Members 4")

	f.takes("a sale to anybody", f.claims(10, nil, [2]any{spring}))
	f.takes("a sale to a trader with a code", f.claims(4, map[string]any{"customer_id": trader}, [2]any{members, "VIP5"}))
	refusal := `promotion "Spring" cannot be applied: ` + notAutomatic + `; remove it from the cart and try again`
	f.because(key, f.says("a sale to a trader", f.claims(10, map[string]any{"customer_id": trader}, [2]any{spring}), http.StatusConflict, refusal))
	f.because(key, f.says("an online order at the till",
		f.claims(10, map[string]any{"online_order_id": f.ordered(), "order_type": "takeaway"}, [2]any{spring}), http.StatusConflict, refusal))

	f.turnOff(key)
	asBefore("after the rule")
}

func (f documentsFlow) stackingRule() {
	const key = "promotions.stack_policy"
	spring, over := f.running("Spring", map[string]any{"promotion_type": "percentage", "discount_value": 10})
	defer over()
	lucky, over := f.running("Lucky", map[string]any{
		"promotion_type": "fixed_amount", "discount_value": 5, "requires_coupon_code": true, "coupon_code": "LUCKY",
	})
	defer over()
	clearance, over := f.running("Clearance", map[string]any{
		"promotion_type": "fixed_amount", "discount_value": 20, "requires_coupon_code": true, "coupon_code": "CLEAR", "stackable": false,
	})
	defer over()
	with := func(codes ...any) map[string]any { return map[string]any{"coupons": codes} }
	// leaves checks what a cart is told about the promotion it does not get,
	// and that the till is told it only when the company's rule decided it.
	leaves := func(answer map[string]any, promotion any, why string, ruled bool) {
		f.t.Helper()
		rejected, _ := answer["rejected"].(map[string]any)
		leftOut, _ := answer["left_out"].([]any)
		if rejected[fmt.Sprint(promotion)] != why || (len(leftOut) > 0) != ruled {
			f.t.Fatalf("the cart is told %v and the till %v, want %q", rejected, leftOut, why)
		}
	}
	const alone = "promotion cannot be combined with the other promotions on this cart"
	asBefore := func(when string) {
		f.t.Helper()
		f.gets("two that combine "+when, with("LUCKY"), "Lucky, Spring 15")
		leaves(f.gets("one that does not "+when, with("CLEAR"), "Clearance 20"), spring, alone, false)
		f.takes("a sale with two that combine "+when, f.claims(15, nil, [2]any{spring}, [2]any{lucky, "LUCKY"}))
		f.because("", f.says("a sale with one that does not "+when, f.claims(30, nil, [2]any{spring}, [2]any{clearance, "CLEAR"}),
			http.StatusConflict, `promotion "Spring" cannot be applied: `+alone))
	}
	asBefore("without a rule")

	// A rule that says nothing about promotions that do not combine is not
	// asked about them.
	f.put(key, rule{reads: []string{"promo_count", "total_discount_pct"}, answers: []string{"allowed", "rejection_reason"}, rows: [][]string{
		{`> 1`, `> 12`, `false`, `"One promotion per sale"`},
		{``, ``, `true`, ``},
	}})
	leaves(f.gets("two that combine", with("LUCKY"), "Spring 10"), lucky, "One promotion per sale", true)
	leaves(f.gets("one that does not", with("CLEAR"), "Clearance 20"), spring, alone, false)
	f.because(key, f.says("a sale with two that combine", f.claims(15, nil, [2]any{spring}, [2]any{lucky, "LUCKY"}),
		http.StatusConflict, `promotion "Lucky" cannot be applied: One promotion per sale; remove it from the cart and try again`))

	// One that names them decides about them too.
	f.put(key, rule{reads: []string{"combination", "promo_count"}, answers: []string{"allowed", "rejection_reason"}, rows: [][]string{
		{`"not_combinable"`, `> 2`, `false`, `"Clearance goes with one other promotion"`},
		{``, ``, `true`, ``},
	}})
	f.gets("clearance and one other", with("CLEAR"), "Clearance, Spring 30")
	leaves(f.gets("clearance and two others", with("CLEAR", "LUCKY"), "Clearance 20"), spring, "Clearance goes with one other promotion", true)
	f.takes("a sale with clearance and one other", f.claims(30, nil, [2]any{spring}, [2]any{clearance, "CLEAR"}))
	f.gets("two that combine", with("LUCKY"), "Lucky, Spring 15")

	f.turnOff(key)
	asBefore("after the rule")
}

// ordered is an order from the online page that the shop accepted.
func (f documentsFlow) ordered() string {
	f.t.Helper()
	id := uuid.NewString()
	secret := strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")
	f.exec(`INSERT INTO online_orders (id, tenant_id, company_id, order_number, secret_hash, request_hash, status, order_type, lines, currency, subtotal, total)
		VALUES ($1, $2, $3, $4, $5, $5, 'accepted', 'takeaway', '[]', 'USD', 100, 100)`, id, f.tenantID, f.companyID, "ON-"+id[:8], secret)
	return id
}

// onlineOrder is about what tells an order from the online page from a sale at
// the till: the event of the sale, which the rule on points reads.
func (f documentsFlow) onlineOrder() {
	const key = "loyalty.calculate"
	f.must("a loyalty program", f.create(f.first, "LoyaltyProgram", map[string]any{
		"name": "Regulars", "status": "active", "points_per_unit": 1, "redemption_rate": 0.05,
	}), http.StatusCreated)
	earns := func(what string, points int, fields map[string]any) {
		f.t.Helper()
		sale := map[string]any{"customer_id": f.buyer(nil)}
		maps.Copy(sale, fields)
		id := f.takes(what, f.ring(f.cashier, sale)).data["sale_id"]
		f.soon("the points of "+what, func() bool { return f.count("loyalty_ledgers WHERE reference_id = $1", id) > 0 })
		if f.count("loyalty_ledgers WHERE reference_id = $1 AND points = $2", id, points) != 1 {
			f.t.Fatalf("%s did not earn %d points", what, points)
		}
	}
	online := func() map[string]any {
		return map[string]any{"online_order_id": f.ordered(), "order_type": "takeaway"}
	}
	earns("a sale at the till without a rule", 100, nil)
	earns("an online order without a rule", 100, online())

	f.put(key, rule{reads: []string{"channel"}, answers: []string{"points_earned"}, rows: [][]string{{`"web"`, `9`}, {`"pos"`, `7`}}})
	earns("a sale at the till", 7, nil)
	earns("an online order", 9, online())

	f.turnOff(key)
	earns("an online order after the rule", 100, online())
}

func (f documentsFlow) accountRule() {
	const key = "sales.credit_check"
	limited := f.buyer(map[string]any{"allow_credit": true, "credit_limit": 150})
	trusted := f.buyer(map[string]any{"allow_credit": true})
	called := func(customer any) string { return fmt.Sprint(f.read("Customer", customer)["full_name"]) }
	charge := func(customer any) answer {
		return f.ring(f.cashier, map[string]any{
			"customer_id": customer, "payment_method": "account_credit", "amount_to_account": 100, "amount_received": 0,
		})
	}
	// The till offers to charge customers without a limit only when a rule may allow it.
	tillAsks := func() any {
		config := f.takes("the till's settings", f.cashier.do(f.first, "getPosTerminalConfig", map[string]any{"register_id": f.tills[f.cashier.userID].register}))
		settings, _ := config.data["company_settings"].(map[string]any)
		return settings["credit_rule"]
	}
	const noLimit = "This customer has no credit limit set, so they cannot buy on account."
	f.takes("100 of a limit of 150", charge(limited))
	f.because("", f.says("100 more than the limit leaves", charge(limited), http.StatusUnprocessableEntity, "Account credit declined: "))
	f.because("", f.says("a customer without a limit", charge(trusted), http.StatusUnprocessableEntity, noLimit))
	if tillAsks() != false {
		f.t.Fatal("the till waits for a rule that nobody wrote")
	}

	f.put(key, rule{
		reads:   []string{"has_credit_limit", "available_credit", "open_balance", "order_total"},
		answers: []string{"approved", "limit_remaining", "rejection_reason"},
		rows: [][]string{
			{`false`, ``, `> 0`, `> 25`, `false`, `25`, `"Sara has to agree to more."`},
			{`true`, `< 0`, ``, ``, `false`, `0`, `"pay_something_first"`},
			{``, ``, ``, ``, `true`, `0`, ``},
		},
	})
	if tillAsks() != true {
		f.t.Fatal("the till does not know that a rule decides")
	}
	f.takes("a customer without a limit whom the rule trusts", charge(trusted))
	f.because(key, f.says("that customer again", charge(trusted), http.StatusUnprocessableEntity,
		"Account credit declined: Sara has to agree to more ("+called(trusted)+" owes 100.00 and has 25.00 left)"))
	f.takes("50 past the limit, which the rule allows", charge(limited))
	f.because(key, f.says("100 on top", charge(limited), http.StatusUnprocessableEntity,
		"Account credit declined: pay something first ("+called(limited)+" owes 200.00 and has 0.00 left of a credit limit of 150.00)"))

	f.turnOff(key)
	f.because("", f.says("a customer without a limit after the rule", charge(trusted), http.StatusUnprocessableEntity, noLimit))
	f.because("", f.says("past the limit after the rule", charge(limited), http.StatusUnprocessableEntity, "Account credit declined: "))
	f.takes("within the limit after the rule", charge(f.buyer(map[string]any{"allow_credit": true, "credit_limit": 150})))
}

func (f documentsFlow) orderCreditRule() {
	const key = "sales.credit_check"
	known := func() any { return f.buyer(map[string]any{"allow_credit": true, "credit_limit": 150}) }
	orders := func(customer any) any {
		return f.must("an order", f.create(f.first, "SalesOrder", map[string]any{
			"customer_id": customer, "status": "pending", "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 100}},
		}), http.StatusCreated).data["id"]
	}
	asBefore := func(when string) {
		f.t.Helper()
		customer := known()
		f.confirmed("an order of 100 on a limit of 150 "+when, orders(customer), "confirmed", "")
		f.confirmed("another one "+when, orders(customer), "pending_approval", "credit limit")
		f.confirmed("an order of a customer without a limit "+when, orders(f.buyer(nil)), "confirmed", "")
	}
	asBefore("without a rule")

	f.put(key, rule{
		reads:   []string{"overdue_days", "has_credit_limit", "available_credit"},
		answers: []string{"approved", "limit_remaining", "rejection_reason"},
		rows: [][]string{
			{`> 15`, ``, ``, `false`, `0`, `"An invoice is late"`},
			{``, `false`, ``, `false`, `0`, `"New customers pay first"`},
			{``, `true`, `< 0`, `false`, `0`, `"Over the limit twice"`},
			{``, ``, ``, `true`, `0`, ``},
		},
	})
	regular, newcomer, late := known(), f.buyer(nil), known()
	f.confirmed("the first order of a customer with a limit", orders(regular), "confirmed", "")
	f.confirmed("the second, which the rule lets past the limit", orders(regular), "confirmed", "")
	f.confirmed("the third", orders(regular), "pending_approval",
		"Over the limit twice ("+fmt.Sprint(f.read("Customer", regular)["full_name"])+" owes 0.00, has 200.00 on confirmed orders not invoiced yet and has 0.00 left of a credit limit of 150.00)")
	f.confirmed("an order of a customer without a limit", orders(newcomer), "pending_approval", "New customers pay first (")
	invoice := f.must("an invoice", f.create(f.first, "Invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": late, "items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "unit_price": 10}},
	}), http.StatusCreated).data["id"]
	f.confirmed("an order while an invoice is due today or later", orders(late), "confirmed", "")
	f.exec(`UPDATE invoices SET due_at = now() - interval '20 days' WHERE id = $1`, invoice)
	f.confirmed("an order while an invoice is 20 days late", orders(late), "pending_approval", "An invoice is late (")

	// Settings may refuse such an order instead of holding it.
	setting := uuid.NewString()
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'sales', 'credit_limit_action', '"block"')`,
		setting, f.tenantID, f.companyID)
	f.because(key, f.says("an order of a customer without a limit", f.edit(f.first, "SalesOrder", orders(newcomer), map[string]any{"status": "confirmed"}),
		http.StatusUnprocessableEntity, "This order cannot be confirmed: New customers pay first ("))
	f.exec(`DELETE FROM system_settings WHERE id = $1`, setting)

	f.turnOff(key)
	asBefore("after the rule")
}

// orderApprovalRule is about who decides on an order past the customer's limit.
func (f documentsFlow) orderApprovalRule() {
	const key = "approval.route"
	ordered := func(what string, lamps int, status, why string) any {
		f.t.Helper()
		order := f.must("an order", f.create(f.first, "SalesOrder", map[string]any{
			"customer_id": f.buyer(map[string]any{"credit_limit": 50}), "status": "pending",
			"items": []any{map[string]any{"product_id": f.lamp, "quantity": lamps, "unit_price": 100}},
		}), http.StatusCreated).data["id"]
		f.confirmed(what, order, status, why)
		return order
	}
	// asked is the request about an order that waits, which goes to these roles.
	asked := func(order any, roles string) map[string]any {
		f.t.Helper()
		var id, to string
		if err := f.pool.QueryRow(f.t.Context(), `SELECT id, array_to_string(ARRAY(SELECT jsonb_array_elements_text(to_jsonb(required_approvers))), ', ')
			FROM approval_workflows WHERE entity_id = $1 AND status = 'pending'`, order).Scan(&id, &to); err != nil {
			f.t.Fatal(err)
		}
		if to != roles {
			f.t.Fatalf("the order waits for %s, want %s", to, roles)
		}
		return map[string]any{"approval_id": id, "decision": "approved"}
	}
	asBefore := func(when string) {
		f.t.Helper()
		request := asked(ordered("two lamps "+when, 2, "pending_approval", "credit limit"), "supervisor, company_admin")
		f.takes("the supervisor approves them "+when, f.as("supervisor").do(f.first, "decideApprovalRequest", request))
	}
	asBefore("without a rule")

	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"sales_order"`, `> 150`, `false`, `"manager"`},
		{`"sales_order"`, ``, `true`, `""`},
		{``, ``, `false`, `"company_admin"`},
	}})
	ordered("one lamp, which needs nobody", 1, "confirmed", "Approved by policy. Needs approval: ")
	order := ordered("two lamps", 2, "pending_approval", "credit limit")
	request := asked(order, "manager, company_admin")
	if got := f.as("supervisor").do(f.first, "decideApprovalRequest", request); got.status < 400 {
		f.t.Fatalf("a role the rule does not name approved the order: %s", got.body)
	}
	f.takes("the manager approves them", f.manager.do(f.first, "decideApprovalRequest", request))
	if got := f.read("SalesOrder", order)["status"]; got != "confirmed" {
		f.t.Fatalf("the order is %v after its approval", got)
	}

	f.turnOff(key)
	asBefore("after the rule")
}

// sold is the sale of a lamp so many days ago.
func (f documentsFlow) sold(days int) any {
	f.t.Helper()
	sale := f.takes("a sale", f.ring(f.cashier, nil)).data["sale_id"]
	// A sale lies within the shift it was rung up in.
	f.exec(`UPDATE cashier_sessions SET opened_at = LEAST(opened_at, now() - make_interval(days => $2)) WHERE id = $1`, f.tills[f.cashier.userID].session, days+1)
	f.exec(`UPDATE sales SET sale_date = now() - make_interval(days => $2), created_at = now() - make_interval(days => $2) WHERE id = $1`, sale, days)
	return sale
}

// lateReturnRule is about goods that only their age keeps from coming back.
func (f documentsFlow) lateReturnRule() {
	const key = "pos.return.policy"
	till := f.tills[f.userID]
	giveBack := func(days int) answer {
		return f.do(f.first, "processReturn", map[string]any{
			"sale_id": f.sold(days), "idempotency_key": uuid.NewString(), "reason": "Too big", "refund_method": "cash",
			"register_id": till.register, "session_id": till.session,
			"items": []any{map[string]any{"product_id": f.lamp, "quantity": 1, "reason": "Too big"}},
		})
	}
	asBefore := func(when string) {
		f.t.Helper()
		f.takes("a lamp bought 10 days ago "+when, giveBack(10))
		f.because("", f.says("a lamp bought 70 days ago "+when, giveBack(70), http.StatusUnprocessableEntity, "return window of 60 days has expired; override not applied: "))
	}
	asBefore("without a rule")

	f.put(key, rule{reads: []string{"sale_age_days"}, answers: []string{"allowed", "restocking_fee_pct", "rejection_reason"}, rows: [][]string{
		{`> 7`, `false`, `0`, `"Come back within a week."`},
		{``, `true`, `0`, ``},
	}})
	f.because(key, f.says("a lamp bought 10 days ago", giveBack(10), http.StatusUnprocessableEntity, "Come back within a week; override not applied: "))
	f.takes("a lamp bought 5 days ago", giveBack(5))

	f.turnOff(key)
	asBefore("after the rule")
}

// returnsClerk handles returns without being a supervisor or a manager: they
// sell and keep the stock. The sign-in of these tests gives a person one role,
// so the token with both is signed here, with the key of the test's server.
func (f documentsFlow) returnsClerk() *flowCompany {
	f.t.Helper()
	clerk := f.as("sales_rep")
	claims := platformauth.AccessClaims(clerk.userID, f.tenantID, "", "sales_rep")
	claims.OtherRoles = []tenant.RoleGrant{{Role: "inventory_manager", CompanyID: f.companyID}}
	token, err := platformauth.NewJWTManager("two-servers-on-one-database-test-secret-0123456789", time.Hour).GenerateTokenFromClaims(claims)
	if err != nil {
		f.t.Fatal(err)
	}
	clerk.token = token
	return clerk
}

func (f documentsFlow) returnRequestRule() {
	const key = "rma.eligibility_policy"
	clerk := f.returnsClerk()
	f.tills[clerk.userID] = f.open(clerk)
	// asked is a request to send back a lamp that was bought so many days ago.
	asked := func(days int, reason string) any {
		return f.takes("ask to return the lamp", clerk.do(f.first, "createRmaFromDocument", map[string]any{
			"sale_id": f.sold(days), "reason": reason, "lines": []any{map[string]any{"line": 0, "quantity": 1}},
		})).data["id"]
	}
	step := func(who *flowCompany, function string, request any) answer {
		return who.do(f.first, function, map[string]any{"id": request})
	}
	status := func(request any) any { return f.read("RmaRequest", request)["status"] }
	arrived := func(request any) {
		f.t.Helper()
		var item string
		if err := f.pool.QueryRow(f.t.Context(), `SELECT id FROM rma_items WHERE rma_request_id = $1`, request).Scan(&item); err != nil {
			f.t.Fatal(err)
		}
		f.takes("the lamp arrives", clerk.do(f.first, "receiveRmaRequest", map[string]any{"id": request, "lines": []any{
			map[string]any{"item_id": item, "parts": []any{map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"}}},
		}}))
	}
	settle := func(who *flowCompany, request any, outcome string, fee any) answer {
		till := f.tills[who.userID]
		body := map[string]any{"id": request, "outcome": outcome, "register_id": till.register, "session_id": till.session}
		if fee != nil {
			body["restocking_fee_percent"] = fee
		}
		got := who.do(f.first, "settleRmaRequest", body)
		if got.details["approval_action"] != "process_return" {
			return got
		}
		// The manager approves what the clerk pays out, in every company.
		got.details["resource_id"], got.details["amount"] = f.read("RmaRequest", request)["sale_id"], got.details["net_refund"]
		body["approval_token"] = f.approved(who, got)
		return who.do(f.first, "settleRmaRequest", body)
	}
	credits := func(what string, got answer, total, fee string) {
		f.t.Helper()
		request, _ := f.takes(what, got).data["request"].(map[string]any)
		if request["status"] != "closed" {
			f.t.Fatalf("%s: the request is %v", what, request["status"])
		}
		sameMoney(f.t, what+", credited", request["credited_total"], total)
		sameMoney(f.t, what+", the fee", request["restocking_fee"], fee)
	}
	asBefore := func(when string) {
		f.t.Helper()
		request := asked(100, "Too big")
		f.takes("a lamp bought 100 days ago "+when, step(clerk, "submitRmaRequest", request))
		if status(request) != "submitted" {
			f.t.Fatalf("%s the request is %v", when, status(request))
		}
		request = asked(5, "Too big")
		f.takes("submit "+when, step(clerk, "submitRmaRequest", request))
		f.takes("approve "+when, step(f.manager, "approveRmaRequest", request))
		arrived(request)
		credits("the clerk pays the money back "+when, settle(clerk, request, "refund", 0), "100", "0")
	}
	asBefore("without a rule")

	f.put(key, rule{
		reads:   []string{"days_since_purchase", "reason"},
		answers: []string{"allowed", "restocking_fee_pct", "auto_approve", "resolution", "reason"},
		rows: [][]string{
			{`> 60`, ``, `false`, `0`, `false`, `"deny"`, `"Bought more than 60 days ago"`},
			{`> 20`, ``, `true`, `20`, `false`, `"store_credit"`, `"After 20 days you get store credit"`},
			{``, `contains($, "broken")`, `true`, `0`, `true`, `"refund"`, `"We sold something broken"`},
			{``, ``, `true`, `0`, `false`, `"refund"`, ``},
		},
	})
	f.because(key, f.says("a lamp bought 100 days ago", step(clerk, "submitRmaRequest", asked(100, "Too big")), http.StatusUnprocessableEntity,
		"RMA request is not eligible under company return policy (Bought more than 60 days ago)"))
	broken := asked(1, "It came broken")
	f.takes("a lamp that came broken", step(clerk, "submitRmaRequest", broken))
	if status(broken) != "approved" {
		f.t.Fatalf("a lamp that came broken: the request is %v", status(broken))
	}

	// Its terms hold whoever settles the return.
	late := asked(40, "Too big")
	f.takes("a lamp bought 40 days ago", step(clerk, "submitRmaRequest", late))
	f.takes("approve it", step(f.manager, "approveRmaRequest", late))
	arrived(late)
	// Only a customer the shop knows can get store credit.
	buyer := f.buyer(nil)
	f.exec(`UPDATE rma_requests SET customer_id = $2 WHERE id = $1`, late, buyer)
	f.exec(`UPDATE sales SET customer_id = $2 WHERE id = (SELECT sale_id FROM rma_requests WHERE id = $1)`, late, buyer)
	source := f.takes("what the request ends in", clerk.do(f.first, "getRmaSource", map[string]any{"id": late})).data
	sameMoney(f.t, "the fee the clerk is shown", source["restocking_fee_percent"], "20")
	if source["suggested_outcome"] != "store_credit" {
		f.t.Fatalf("the clerk is offered %v", source["suggested_outcome"])
	}
	f.because(key, f.says("the clerk lowers the fee", settle(clerk, late, "store_credit", 5), http.StatusForbidden,
		"your return rule keeps a 20% restocking fee; only a supervisor or a manager can lower or waive it"))
	f.because(key, f.says("the clerk pays money", settle(clerk, late, "refund", nil), http.StatusForbidden,
		"your return rule gives store credit here; only a supervisor or a manager can pay the money back"))
	credits("the clerk keeps to the rule", settle(clerk, late, "store_credit", nil), "80", "20")
	if f.count(`rma_requests WHERE id = $1 AND raw_payload -> 'logic_applied' @> '[{"key": "rma.eligibility_policy"}]'`, late) != 1 {
		f.t.Fatal("the request does not keep the rule that decided it")
	}
	late = asked(40, "Too big")
	f.takes("another one", step(clerk, "submitRmaRequest", late))
	f.takes("approve that one", step(f.manager, "approveRmaRequest", late))
	arrived(late)
	credits("the manager is generous", settle(f.manager, late, "refund", 0), "100", "0")

	// A request waits, and the rule changes meanwhile.
	waiting := asked(10, "Too big")
	f.takes("a lamp bought 10 days ago", step(clerk, "submitRmaRequest", waiting))
	f.put(key, rule{reads: []string{"days_since_purchase"}, answers: []string{"allowed", "reason"}, rows: [][]string{
		{`> 7`, `false`, `"One week only"`},
		{``, `true`, ``},
	}})
	f.because(key, f.says("approve it under the new rule", step(f.manager, "approveRmaRequest", waiting), http.StatusUnprocessableEntity,
		"RMA request is not eligible under company return policy (One week only)"))

	f.turnOff(key)
	f.takes("approve it after the rule", step(f.manager, "approveRmaRequest", waiting))
	asBefore("after the rule")
}

func (f documentsFlow) layawayRule() {
	const key = "approval.route"
	f.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'sales', 'layaway', 'true')`,
		uuid.NewString(), f.tenantID, f.companyID)
	basket := func(who *flowCompany, lamps int) map[string]any {
		till := f.tills[who.userID]
		return map[string]any{
			"register_id": till.register, "session_id": till.session, "customer_id": f.customer,
			"lines": []any{map[string]any{"product_id": f.lamp, "quantity": lamps}},
		}
	}
	quote := func(who *flowCompany, lamps int) answer {
		return who.do(f.first, "quoteLayaway", basket(who, lamps))
	}
	setAside := func(who *flowCompany, lamps int) answer {
		ask := basket(who, lamps)
		maps.Copy(ask, map[string]any{"total": 100 * lamps, "amount": 20 * lamps, "payment_method": "cash", "idempotency_key": uuid.NewString()})
		return who.do(f.first, "createLayaway", ask)
	}
	// decided says whether an order for goods set aside keeps the rule.
	decided := func(got answer) int {
		order, _ := got.data["order"].(map[string]any)
		return f.count(`sales_orders WHERE id = $1 AND raw_payload -> 'logic_applied' @> '[{"key": "approval.route"}]'`, order["sales_order_id"])
	}
	if made := f.takes("two lamps without a rule", setAside(f.cashier, 2)); decided(made) != 0 {
		f.t.Fatal("the order keeps a rule nobody wrote")
	}

	answers := []string{"auto_approve", "primary_approver_role"}
	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: answers, rows: [][]string{{`"purchase_order"`, ``, `false`, `"company_admin"`}}})
	f.takes("two lamps under a rule about other records", setAside(f.cashier, 2))

	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: answers, rows: [][]string{
		{`"layaway"`, `> 150`, `false`, `"manager"`},
		{`"layaway"`, ``, `true`, `""`},
		{``, ``, `false`, `"company_admin"`},
	}})
	const managersOnly = "Only these roles, and those above them, may set aside goods worth USD 200.00: manager. Ask one of them to do it at this till."
	f.takes("one lamp", setAside(f.cashier, 1))
	f.because(key, f.says("what two lamps come to", quote(f.cashier, 2), http.StatusForbidden, managersOnly))
	f.because(key, f.says("two lamps", setAside(f.cashier, 2), http.StatusForbidden, managersOnly))
	if made := f.takes("two lamps by the manager", setAside(f.manager, 2)); decided(made) != 1 {
		f.t.Fatal("the order does not keep the rule that decided it")
	}

	f.turnOff(key)
	f.takes("two lamps after the rule", setAside(f.cashier, 2))
}
