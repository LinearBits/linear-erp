//go:build integration

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// What a purchase earns, which points may be spent, who belongs on which
// membership tier and what becomes of a subscription nobody pays for follow the
// company's own rules at once, and are as they always were without one.
func TestFlowsCustomers(t *testing.T) {
	f := newCustomersFlow(t)
	t.Run("the points a purchase earns", func(t *testing.T) { f.in(t).pointsRule() })
	t.Run("the points that may be spent", func(t *testing.T) { f.in(t).redemptionRule() })
	t.Run("the tier a customer belongs on", func(t *testing.T) { f.in(t).tierRule() })
	t.Run("a membership that ended", func(t *testing.T) { f.in(t).renewalRule() })
	t.Run("a subscription nobody pays for", func(t *testing.T) { f.in(t).dunningRule() })
}

// customersFlow is a shop with one till, a cup of coffee at 10, no tax, and a
// loyalty program that gives a point per unit of money and 5 cents per point.
type customersFlow struct {
	*flowCompany
	coffee, session     any
	warehouse, register string
}

func newCustomersFlow(t *testing.T) customersFlow {
	// Nobody listens there, so what customers are sent stays in the queue.
	t.Setenv("SMTP_HOST", "127.0.0.1")
	t.Setenv("SMTP_PORT", "1")
	c := newFlowCompany(t, 1)
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "is_default": true}), http.StatusCreated)
	c.must("a loyalty program", c.create(c.first, "LoyaltyProgram", map[string]any{
		"name": "Regulars", "status": "active", "points_per_unit": 1, "redemption_rate": 0.05,
	}), http.StatusCreated)
	f := customersFlow{flowCompany: c, warehouse: uuid.NewString(), register: uuid.NewString()}
	// A service, so no stock is needed to sell it.
	f.coffee = c.must("a product", c.create(c.first, "Product", map[string]any{
		"name": "Coffee " + uuid.NewString()[:8], "sku": "C-" + uuid.NewString()[:8], "price": 10, "product_type": "service", "track_inventory": false,
	}), http.StatusCreated).data["id"]
	c.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop floor')`, f.warehouse, c.tenantID, c.companyID)
	c.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till', 'open')`,
		f.register, c.tenantID, c.companyID, f.warehouse)
	c.exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status) VALUES ($1, $2, $3, $4, 'Rana', 'active')`,
		uuid.NewString(), c.tenantID, c.companyID, c.userID)
	opened := c.must("open the till", c.do(c.first, "openPosSession", map[string]any{"register_id": f.register, "opening_balance": 100}), http.StatusOK)
	session, _ := opened.data["session"].(map[string]any)
	f.session = session["id"]
	return f
}

func (f customersFlow) in(t *testing.T) customersFlow {
	f.flowCompany = f.flowCompany.in(t)
	return f
}

func (f customersFlow) regular() any {
	f.t.Helper()
	name := "Regular " + uuid.NewString()[:8]
	return f.must("a customer", f.create(f.first, "Customer", map[string]any{
		"full_name": name, "email": strings.ReplaceAll(strings.ToLower(name), " ", ".") + "@customers.test",
	}), http.StatusCreated).data["id"]
}

func cups(coffee any, money float64) []any {
	return []any{map[string]any{"product_id": coffee, "quantity": money / 10, "unit_price": 10}}
}

// buy rings up coffee for so much money.
func (f customersFlow) buy(customer any, money float64, fields map[string]any) answer {
	f.t.Helper()
	sale := map[string]any{
		"register_id": f.register, "session_id": f.session, "warehouse_id": f.warehouse, "customer_id": customer,
		"idempotency_key": uuid.NewString(), "payment_method": "cash", "items": cups(f.coffee, money),
		"subtotal": money, "tax": 0, "total": money, "amount_received": money,
	}
	maps.Copy(sale, fields)
	return f.do(f.first, "processSaleTransaction", sale)
}

func (f customersFlow) invoice(customer any, money float64) any {
	f.t.Helper()
	return f.must("an invoice", f.create(f.first, "Invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": customer, "items": cups(f.coffee, money),
	}), http.StatusCreated).data["id"]
}

func (f customersFlow) pay(customer, invoice any, money float64) {
	f.t.Helper()
	f.must("a payment", f.create(f.first, "Payment", map[string]any{
		"payment_type": "receipt", "customer_id": customer, "reference_type": "invoice", "reference_id": invoice,
		"amount": money, "payment_method": "cash", "status": "completed", "paid_at": time.Now().UTC().Format(time.RFC3339),
	}), http.StatusCreated)
}

// number reads one figure of the database.
func (f customersFlow) number(sql string, args ...any) float64 {
	f.t.Helper()
	var out float64
	if err := f.pool.QueryRow(f.t.Context(), sql, args...).Scan(&out); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
	return out
}

// allHeard waits until whoever listens has worked off everything that was told.
func (f customersFlow) allHeard() {
	f.t.Helper()
	f.soon("everything that was told is heard", func() bool {
		return f.count(`event_outbox WHERE tenant_id = $1 AND delivered_at IS NULL`, f.tenantID) == 0
	})
}

func (f customersFlow) loyaltyTier(customer any) string {
	f.t.Helper()
	return f.text(`SELECT COALESCE(max(tier), '') FROM loyalty_accounts WHERE customer_id = $1`, customer)
}

// refusal fails unless the answer refuses the request in these words and names
// the company's rule behind it; no rule, when none is.
func (f customersFlow) refusal(what string, got answer, rule, words string) {
	f.t.Helper()
	named, _ := got.details["rule"].(string)
	if got.status < 400 || got.status > 499 || !strings.Contains(got.message, words) || named != rule {
		f.t.Fatalf("%s: answered %d %q by the rule %q, want a refusal by %q that says %q\n%s", what, got.status, got.message, named, rule, words, got.body)
	}
}

const pointsKey = "loyalty.calculate"

func (f customersFlow) pointsRule() {
	// earns waits for the points of a sale or an invoice, and says whether a rule
	// of the company's own is kept on it. A document that earns nothing is known
	// to be done by that.
	earns := func(what, table string, document any, points float64, ruled bool) {
		f.t.Helper()
		kept := fmt.Sprintf(`FROM %s WHERE id = $1 AND raw_payload -> 'logic_applied' @> '[{"key": "%s"}]'`, table, pointsKey)
		f.soon("the points of "+what, func() bool {
			if ruled {
				return f.number("SELECT count(*) "+kept, document) == 1
			}
			return f.number(`SELECT count(*) FROM loyalty_ledgers WHERE reference_id = $1`, document) == 1
		})
		if got := f.number(`SELECT COALESCE(sum(points), 0)::float8 FROM loyalty_ledgers WHERE reference_id = $1`, document); got != points {
			f.t.Errorf("%s earned %v points, want %v", what, got, points)
		}
		if got := f.number("SELECT count(*) "+kept, document) == 1; got != ruled {
			f.t.Errorf("%s: a rule of the company's own is kept: %v, want %v", what, got, ruled)
		}
	}
	sold := func(what string, customer any, money, points float64, ruled bool) {
		f.t.Helper()
		preview := f.must("the till's preview", f.do(f.first, "calculateLoyaltyPoints", map[string]any{"customer_id": customer, "amount": money, "channel": "pos"}), http.StatusOK)
		if fmt.Sprint(preview.data["points_earned"]) != fmt.Sprint(points) {
			f.t.Errorf("%s: the till promises %v points, want %v", what, preview.data["points_earned"], points)
		}
		earns(what, "sales", f.must(what, f.buy(customer, money, nil), http.StatusOK).data["sale_id"], points, ruled)
	}
	paid := func(what string, customer any, money, points float64, ruled bool) {
		f.t.Helper()
		invoice := f.invoice(customer, money)
		f.pay(customer, invoice, money)
		earns(what, "invoices", invoice, points, ruled)
	}
	is := func(what string, customer any, tier string) {
		f.t.Helper()
		if got := f.loyaltyTier(customer); got != tier {
			f.t.Errorf("%s: the customer is on %q, want %q", what, got, tier)
		}
	}

	early := f.regular()
	sold("a sale before the rule", early, 100, 100, false)
	paid("an invoice before the rule", early, 200, 200, false)
	is("before the rule", early, "bronze")

	silver := f.must("a tier", f.create(f.first, "MembershipTier", map[string]any{"name": "Silver", "status": "active"}), http.StatusCreated).data["id"]
	f.put(pointsKey, rule{
		reads:   []string{"channel", "customer_tier", "amount"},
		answers: []string{"points_earned", "multiplier", "tier"},
		rows: [][]string{
			{`"invoice"`, ``, ``, `25`, ``, `"silver"`},
			{`"web"`, ``, ``, `9`, ``, ``},
			{`"pos"`, ``, `< 50`, ``, `0`, ``},
			{`"pos"`, ``, `> 500`, ``, `1`, `"bronze"`},
			{`"pos"`, `"silver"`, ``, ``, `4`, ``},
			{`"pos"`, ``, ``, `7`, ``, ``},
		},
	})
	someone := f.regular()
	sold("a fixed number of points", someone, 100, 7, true)
	is("after a fixed number of points", someone, "bronze")
	sold("a sale that earns nothing", someone, 20, 0, true)
	paid("an invoice", someone, 200, 25, true)
	is("after the invoice", someone, "Silver")
	if got := f.text(`SELECT COALESCE(max(tier_id), '') FROM loyalty_accounts WHERE customer_id = $1`, someone); got != fmt.Sprint(silver) {
		f.t.Errorf("the account refers to tier %q, want %v", got, silver)
	}
	sold("a sale on the new tier", someone, 100, 400, true)
	sold("a fixed number again, for somebody else", early, 100, 7, true)
	paid("an invoice for somebody else", early, 200, 25, true)
	is("after their invoice", early, "Silver")
	sold("a sale that moves them down", early, 600, 600, true)
	is("after that sale", early, "bronze")
	// The event of an order from the online page names its channel.
	online := f.must("a sale to nobody", f.buy(nil, 100, nil), http.StatusOK).data["sale_id"]
	f.exec(`INSERT INTO event_outbox (event_type, tenant_id, company_id, entity_id, payload_json)
		SELECT event_type, tenant_id, company_id, entity_id, payload_json || jsonb_build_object('customer_id', $2::text, 'channel', 'web')
		FROM event_outbox WHERE event_type = 'sale.created' AND entity_id = $1`, online, early)
	earns("an order from the online page", "sales", online, 9, true)

	f.turnOff(pointsKey)
	sold("a sale after the rule", someone, 100, 150, false)
	is("after the rule", someone, "Silver")
	paid("an invoice after the rule", early, 200, 200, false)
	is("after the rule", early, "bronze")

	// The platform's own table, which gives a tenth more at the till, counts
	// only where somebody switches it on.
	f.must("switch the points rule on", f.do(f.first, "setWorkflowRuleSwitches", map[string]any{"loyalty_rules": true}), http.StatusOK)
	sold("a sale under the platform's table", someone, 100, 165, false)
	paid("an invoice under the platform's table", someone, 200, 300, false)
	is("under the platform's table", someone, "Silver")
}

func (f customersFlow) redemptionRule() {
	const key, words = "loyalty.validate_redemption", "No more than 10 in points at once."
	customer := f.regular()
	points := func(action string, points float64) answer {
		f.t.Helper()
		return f.ask(http.MethodPost, f.first, "/api/v1/loyalty/"+action, map[string]any{
			"customer_id": customer, "points": points, "reference_type": "goodwill", "reference_id": uuid.NewString(),
		})
	}
	reward := func(cost float64) answer {
		f.t.Helper()
		id := f.must("a reward", f.create(f.first, "LoyaltyReward", map[string]any{"name": "Mug", "points_cost": cost}), http.StatusCreated).data["id"]
		return f.do(f.first, "redeemReward", map[string]any{"id": id, "customer_id": customer})
	}
	// 50 of coffee, of which points pay a part at 5 cents each.
	till := func(points float64) answer {
		f.t.Helper()
		worth := points * 0.05
		return f.buy(customer, 50, map[string]any{"loyalty_points_redeemed": points, "loyalty_discount": worth, "amount_received": 50 - worth})
	}
	f.must("points", points("award", 5000), http.StatusOK)
	// 300 points are worth 15.
	all := func(when string) {
		f.t.Helper()
		f.must("points taken by hand "+when, points("redeem", 300), http.StatusOK)
		f.must("a reward "+when, reward(300), http.StatusOK)
		f.must("points at the till "+when, till(300), http.StatusOK)
	}
	all("before the rule")

	f.put(key, rule{reads: []string{"redemption_value"}, answers: []string{"valid", "reason"}, rows: [][]string{
		{`> 10`, `false`, `"` + words + `"`},
		{``, `true`, `""`},
	}})
	f.refusal("points taken by hand", points("redeem", 300), key, words)
	f.refusal("a reward", reward(300), key, words)
	if got := till(300); got.status < 400 || got.status > 499 || got.message != words {
		f.t.Fatalf("points at the till: answered %d %q", got.status, got.message)
	}
	f.must("fewer points taken by hand", points("redeem", 100), http.StatusOK)
	f.must("a smaller reward", reward(100), http.StatusOK)
	f.must("fewer points at the till", till(100), http.StatusOK)

	f.turnOff(key)
	all("after the rule")
}

const tierKey = "memberships.tier_policy"

// member has a customer on a tier, without a payment.
func (f customersFlow) member(customer, tier any, fields map[string]any) answer {
	f.t.Helper()
	row := map[string]any{"customer_id": customer, "membership_tier_id": tier, "status": "active"}
	maps.Copy(row, fields)
	return f.create(f.first, "Member", row)
}

func (f customersFlow) on(member any) string {
	f.t.Helper()
	return f.text(`SELECT COALESCE(t.name, '') FROM members m LEFT JOIN membership_tiers t ON t.id = m.membership_tier_id WHERE m.id = $1`, member)
}

func (f customersFlow) tier(name string, fields map[string]any) any {
	f.t.Helper()
	row := map[string]any{"name": name, "status": "active", "period_months": 12, "price": 0}
	maps.Copy(row, fields)
	return f.must("a tier", f.create(f.first, "MembershipTier", row), http.StatusCreated).data["id"]
}

func (f customersFlow) tierRule() {
	guest, friend, patron := f.tier("House guest", nil), f.tier("Friend", nil), f.tier("Patron", map[string]any{"price": 80})
	customer := f.regular()
	member := f.must("a member", f.member(customer, guest, nil), http.StatusCreated).data["id"]
	f.invoice(customer, 600)
	f.refusal("move members before the rule", f.do(f.first, "moveMembersUp", map[string]any{}), "", "Nothing moves members up yet.")
	if got := f.on(member); got != "House guest" {
		f.t.Fatalf("before the rule the member is on %s", got)
	}
	f.must("any tier by hand before the rule", f.edit(f.first, "Member", member, map[string]any{"membership_tier_id": friend}), http.StatusOK)
	f.must("and back", f.edit(f.first, "Member", member, map[string]any{"membership_tier_id": guest}), http.StatusOK)
	// The invoice heard under the rule would move the member by itself.
	f.allHeard()

	// The discount and the renewal are left to the tiers.
	f.put(tierKey, rule{reads: []string{"lifetime_spend", "current_tier_name"}, answers: []string{"qualified_tier", "discount_pct", "renewal_allowed", "grace_days"}, rows: [][]string{
		{`>= 500`, ``, `"Friend"`, ``, ``, ``},
		{``, `"House guest"`, ``, ``, ``, ``},
		{``, ``, `"House guest"`, ``, ``, ``},
	}})
	moved := f.must("move members under the rule", f.do(f.first, "moveMembersUp", map[string]any{}), http.StatusOK)
	if list, _ := moved.data["moved"].([]any); len(list) != 1 || f.on(member) != "Friend" {
		f.t.Fatalf("moved %v, the member is on %s", moved.data, f.on(member))
	}

	// What a customer buys moves them by itself, and so does what they bring back.
	other := f.regular()
	newcomer := f.must("a member without a tier", f.create(f.first, "Member", map[string]any{"customer_id": other, "status": "active"}), http.StatusCreated).data["id"]
	if got := f.on(newcomer); got != "House guest" {
		f.t.Errorf("a new member starts on %q", got)
	}
	f.must("a sale", f.buy(other, 200, nil), http.StatusOK)
	invoice := f.invoice(other, 400)
	f.soon("600 of purchases make a friend", func() bool { return f.on(newcomer) == "Friend" })
	f.must("cancel the invoice", f.edit(f.first, "Invoice", invoice, map[string]any{"status": "cancelled", "void_reason": "a mistake"}), http.StatusOK)
	f.soon("200 of purchases do not", func() bool { return f.on(newcomer) == "House guest" })

	const words = "Your membership tier rule puts this customer on House guest. Choose that tier"
	f.refusal("a tier by hand", f.edit(f.first, "Member", newcomer, map[string]any{"membership_tier_id": friend}), tierKey, words+".")
	f.refusal("a paid tier by hand", f.edit(f.first, "Member", newcomer, map[string]any{"membership_tier_id": patron}), tierKey, words+", or renew the membership on Patron.")
	f.refusal("a member added on a tier", f.member(f.regular(), friend, nil), tierKey, words+".")
	f.refusal("a tier sold for nothing", f.do(f.first, "sellMembership", map[string]any{
		"customer_id": f.regular(), "membership_tier_id": friend, "idempotency_key": uuid.NewString(),
	}), tierKey, words+".")

	// A tier the customer paid for stays theirs.
	payer := f.regular()
	sold := f.must("sell a paid tier", f.do(f.first, "sellMembership", map[string]any{
		"customer_id": payer, "membership_tier_id": patron, "idempotency_key": uuid.NewString(),
	}), http.StatusOK).data
	f.soon("the invoice of 80 is counted", func() bool {
		return f.count("members WHERE id = $1 AND status = 'active'", sold["member_id"]) == 1
	})
	f.must("look at everybody", f.do(f.first, "moveMembersUp", map[string]any{}), http.StatusOK)
	if got := f.on(sold["member_id"]); got != "Patron" {
		f.t.Errorf("a customer who paid for Patron is on %s", got)
	}

	f.turnOff(tierKey)
	f.must("any tier by hand after the rule", f.edit(f.first, "Member", newcomer, map[string]any{"membership_tier_id": patron}), http.StatusOK)
	f.refusal("move members after the rule", f.do(f.first, "moveMembersUp", map[string]any{}), "", "Nothing moves members up yet.")
}

func (f customersFlow) renewalRule() {
	day := func(offset int) string { return time.Now().UTC().AddDate(0, 0, offset).Format(time.DateOnly) }
	club := f.tier("Club "+uuid.NewString()[:8], nil)
	endedOn := func(tier any, daysAgo int) any {
		f.t.Helper()
		id := f.must("a member", f.member(f.regular(), tier, map[string]any{"joined_at": day(-300), "expires_at": day(5)}), http.StatusCreated).data["id"]
		f.exec(`UPDATE members SET expires_at = $2::date WHERE id = $1`, id, day(-daysAgo))
		return id
	}
	ended := func(daysAgo int) any {
		f.t.Helper()
		return endedOn(club, daysAgo)
	}
	renew := func(member any) answer {
		f.t.Helper()
		return f.do(f.first, "renewMembership", map[string]any{"id": member, "idempotency_key": uuid.NewString()})
	}
	starts := func(what string, got answer, want string) {
		f.t.Helper()
		if f.must(what, got, http.StatusOK).data["starts_on"] != want {
			f.t.Errorf("%s starts on %v, want %s", what, got.data["starts_on"], want)
		}
	}
	server := f.here()
	status := func(what string, member any, want string) {
		f.t.Helper()
		if got := f.text(`SELECT status FROM members WHERE id = $1`, member); got != want {
			f.t.Errorf("%s the membership is %s, want %s", what, got, want)
		}
	}
	starts("a renewal before the rule", renew(ended(10)), day(0))
	plain := ended(10)
	f.endMemberships(server)
	status("ten days after its end", plain, "inactive")
	f.must("a later end by hand before the rule", f.edit(f.first, "Member", ended(40), map[string]any{"expires_at": day(300)}), http.StatusOK)

	f.put(tierKey, rule{reads: []string{"days_expired"}, answers: []string{"qualified_tier", "discount_pct", "renewal_allowed", "grace_days"}, rows: [][]string{
		{`> 30`, ``, ``, `false`, ``},
		{``, ``, ``, ``, `14`},
	}})
	// The server that looks hears of the rule a moment later.
	var inGrace any
	f.soon("the days of grace count", func() bool {
		inGrace = ended(10)
		afterGrace := ended(15)
		f.endMemberships(server)
		return f.count(`members WHERE (id = $1 AND status = 'active') OR (id = $2 AND status = 'inactive')`, inGrace, afterGrace) == 2
	})
	starts("a renewal in the days of grace", renew(ended(10)), day(-9))
	starts("a renewal after them", renew(ended(20)), day(0))
	f.refusal("a renewal that comes too late", renew(ended(40)), tierKey, "too long ago")
	f.refusal("a later end by hand, too late as well", f.edit(f.first, "Member", ended(40), map[string]any{"expires_at": day(300)}), tierKey, "too long ago")

	f.turnOff(tierKey)
	starts("a renewal after the rule", renew(ended(40)), day(0))
	f.soon("no days of grace after the rule", func() bool {
		f.endMemberships(server)
		return f.text(`SELECT status FROM members WHERE id = $1`, inGrace) == "inactive"
	})

	// A rule on the record itself is asked at night too and reads the whole
	// membership; one it keeps does not fail the run.
	founders := f.tier("Founders "+uuid.NewString()[:8], nil)
	f.put("record.member.status", rule{reads: []string{"membership_tier_id", "new_status"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{strconv.Quote(fmt.Sprint(founders)), `"inactive"`, `false`, `"Founders stay."`},
		{``, ``, `true`, ``},
	}})
	f.soon("a founder stays a member", func() bool {
		founder := endedOn(founders, 10)
		f.endMemberships(server)
		return f.text(`SELECT status FROM members WHERE id = $1`, founder) == "active"
	})
	another := ended(10)
	f.endMemberships(server)
	status("of somebody else, after ten days,", another, "inactive")
	f.turnOff("record.member.status")
}

const dunningKey = "subscriptions.dunning_policy"

// subscription is an active one of 49 a month whose first invoice fell due days
// ago.
func (f customersFlow) subscription(days int) (id, customer, invoice any) {
	f.t.Helper()
	customer = f.regular()
	id = f.must("a subscription", f.create(f.first, "CustomerSubscription", map[string]any{
		"customer_id": customer, "plan_name": "Beans", "subscription_number": "SUB-" + uuid.NewString()[:8],
		"billing_cycle": "monthly", "amount": 49, "currency": "USD",
	}), http.StatusCreated).data["id"]
	f.must("start it", f.do(f.first, "activateSubscription", map[string]any{"id": id}), http.StatusOK)
	f.night()
	invoice = f.text(`SELECT COALESCE(last_invoice_id, '') FROM customer_subscriptions WHERE id = $1`, id)
	if invoice == "" {
		f.t.Fatal("the subscription was not billed")
	}
	f.wait(id, days)
	return id, customer, invoice
}

// wait makes a subscription's debt so many days older, and what was sent about it.
func (f customersFlow) wait(id any, days int) {
	f.t.Helper()
	f.exec(`UPDATE invoices SET due_at = due_at - make_interval(days => $2), invoice_date = invoice_date - make_interval(days => $2) WHERE subscription_id = $1`, id, days)
	f.exec(`UPDATE customer_subscriptions SET raw_payload = raw_payload || jsonb_build_object('dunning', (raw_payload -> 'dunning') || jsonb_build_object(
			'due_since', ((raw_payload #>> '{dunning,due_since}')::date - $2::int)::text,
			'asked_on', COALESCE(((raw_payload #>> '{dunning,asked_on}')::date - $2::int)::text, '')))
		WHERE id = $1 AND raw_payload #>> '{dunning,due_since}' IS NOT NULL`, id, days)
	// A letter of an earlier day does not stand for today's.
	f.exec(`UPDATE outbound_emails SET dedupe_key = gen_random_uuid()::text WHERE entity_id = $1`, id)
}

const renewalsJob = "subscription-renewals"

// here is a server in the test's own process that hears of published rules as
// the others do; it runs the background jobs, which those leave out.
func (f customersFlow) here() *testServer {
	f.t.Helper()
	for name, value := range map[string]string{
		"APP_ENV": "development", "DATABASE_URL": testutil.RequireIntegrationDB(f.t),
		"JWT_SECRET": strings.Repeat("nightly", 8), "APP_ENCRYPTION_KEY": strings.Repeat("0123456789abcdef", 4),
	} {
		f.t.Setenv(name, value)
	}
	server, err := newTestServer(f.pool, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := f.t.Context()
	f.t.Cleanup(func() { server.cleanup(context.WithoutCancel(ctx)) })
	server.startBackground(ctx)
	return server
}

// endMemberships looks for memberships that ended, as every hour does.
func (f customersFlow) endMemberships(server *testServer) {
	f.t.Helper()
	core := server.core
	ours := func(_ context.Context, tenantID, plugin string) bool {
		return tenantID == f.tenantID && plugin == "memberships"
	}
	if jobs.RunERPMonitors(f.t.Context(), core.entityRepo, core.txMgr, monitorEvents(nil, core.services), ours) {
		f.t.Fatal("the look for memberships that ended failed")
	}
}

// startRenewals runs the timer of the renewals.
func (f customersFlow) startRenewals() {
	f.t.Helper()
	server, ctx := f.here(), f.t.Context()
	var running sync.WaitGroup
	f.t.Cleanup(running.Wait)
	for _, module := range server.core.moduleRegistry.Modules() {
		if registrar, ok := module.(pluginkit.JobRegistrar); ok && module.Name() == "subscriptions" {
			registrar.RegisterJobs(pluginkit.BackgroundJobDeps{Pool: f.pool}, func(job pluginkit.BackgroundJobSpec) {
				running.Go(func() { job.Run(ctx) })
			})
		}
	}
	f.soon("the timer of the renewals", func() bool { return jobs.CanRunNow(renewalsJob) })
}

// night runs the renewals now.
func (f customersFlow) night() {
	f.t.Helper()
	asked := time.Now()
	if !jobs.RunNow(renewalsJob) {
		f.t.Fatal("the renewals have no timer")
	}
	f.soon("the renewals", func() bool {
		return f.count("job_runs WHERE job_key = $1 AND started_at >= $2 AND finished_at IS NOT NULL", renewalsJob, asked) == 1
	})
	if problem := f.text(`SELECT COALESCE(max(error), '') FROM job_runs WHERE job_key = $1 AND started_at >= $2`, renewalsJob, asked); problem != "" {
		f.t.Fatalf("the renewals failed: %s", problem)
	}
}

// unpaidIs checks what became of a subscription, what the rule left on it and
// the last thing the customer was sent; no words, when nothing new was.
func (f customersFlow) unpaidIs(what string, id any, status, reason string, mails int, words ...string) {
	f.t.Helper()
	row := f.read("CustomerSubscription", id)
	raw, _ := row["raw_payload"].(map[string]any)
	record, _ := raw["dunning"].(map[string]any)
	if row["status"] != status || fmt.Sprint(record["reason"]) != fmt.Sprint(map[bool]any{true: reason, false: nil}[reason != ""]) {
		f.t.Fatalf("%s: the subscription is %v (%v), want %s because of %q", what, row["status"], record, status, reason)
	}
	const sent = "outbound_emails WHERE entity_id = $1 AND kind = 'subscription_dunning'"
	if got := f.count(sent, id); got != mails {
		f.t.Fatalf("%s: the customer was sent %d emails, want %d: %s", what, got, mails, f.text(`SELECT COALESCE(string_agg(subject, ', '), '') FROM `+sent, id))
	}
	if len(words) == 0 {
		return
	}
	mail := f.text(`SELECT subject || E'\n' || text_body FROM `+sent+` ORDER BY created_at DESC LIMIT 1`, id)
	for _, want := range words {
		if !strings.Contains(mail, want) {
			f.t.Errorf("%s: the email does not say %q:\n%s", what, want, mail)
		}
	}
}

func (f customersFlow) dunningRule() {
	f.startRenewals()
	// The company gives a week of grace. The platform's own table, which cancels
	// after a month, is only an example.
	before := func(when string) any {
		f.t.Helper()
		id, _, _ := f.subscription(3)
		f.night()
		f.unpaidIs("three days late "+when, id, "active", "", 0)
		f.wait(id, 6)
		f.night()
		f.unpaidIs("nine days late "+when, id, "overdue", "", 0)
		old, _, _ := f.subscription(40)
		f.night()
		f.unpaidIs("forty days late "+when, old, "overdue", "", 0)
		return id
	}
	earlier := before("before the rule")

	f.put(dunningKey, rule{
		reads:   []string{"days_overdue", "retries_made"},
		answers: []string{"action", "grace_days", "notify_customer", "reason"},
		rows: [][]string{
			{`> 30`, ``, `"cancel"`, ``, `true`, `"A month is too long for us."`},
			{`> 20`, ``, `"suspend"`, ``, `true`, `"We waited three weeks."`},
			{``, `0`, `"retry"`, ``, `false`, `"First letter"`},
			{``, `1`, `"retry"`, `12`, `true`, `"We like to keep you."`},
			{``, ``, `"suspend"`, `18`, `true`, `"We need to hear from you."`},
		},
	})
	id, customer, invoice := f.subscription(1)
	f.night()
	f.unpaidIs("the first day", id, "active", "First letter", 1, "Payment due for Beans SUB-", "Please pay what is listed below.", "USD 49.00")
	f.night()
	f.unpaidIs("another look on the same day", id, "active", "First letter", 1)
	f.wait(id, 1)
	f.night()
	f.unpaidIs("the second day", id, "active", "First letter", 1)
	f.wait(id, 6)
	f.night()
	f.unpaidIs("a week after the first letter", id, "active", "We like to keep you.", 2,
		"Payment due for Beans SUB-", "Your subscription stays active until", "We like to keep you.")
	f.wait(id, 7)
	f.night()
	f.unpaidIs("a week after the second", id, "active", "We need to hear from you.", 3,
		"Your payment for Beans SUB-", "Your subscription is paused on", "unless your payment reaches us before then", "We need to hear from you.")
	f.wait(id, 3)
	f.night()
	f.unpaidIs("the pause that was announced", id, "paused", "We need to hear from you.", 4,
		"is paused", "It can start again once your payment reaches us.")
	resume := func() answer { return f.do(f.first, "resumeSubscription", map[string]any{"id": id}) }
	f.wait(id, 6)
	f.refusal("start it again", resume(), dunningKey,
		"Your dunning rule does not let this subscription start again while invoices are unpaid: We waited three weeks. Record the payment, then resume it.")

	late, _, _ := f.subscription(9)
	f.night()
	f.unpaidIs("nine days late under the company's week of grace", late, "overdue", "First letter", 1)
	lost, _, _ := f.subscription(21)
	f.night()
	f.unpaidIs("a pause without days of grace", lost, "paused", "We waited three weeks.", 1, "is paused")
	f.wait(lost, 10)
	f.night()
	f.unpaidIs("a month late", lost, "cancelled", "A month is too long for us.", 2,
		"is cancelled", "What is listed below is still to be paid.", "A month is too long for us.")
	if row := f.read("CustomerSubscription", lost); row["cancel_reason"] != "A month is too long for us." || row["cancelled_at"] == nil {
		f.t.Errorf("cancelled for %v at %v", row["cancel_reason"], row["cancelled_at"])
	}

	// The night before it is paid the paused one is looked at once more.
	f.unpaidIs("three weeks late", id, "paused", "We waited three weeks.", 5, "is paused", "We waited three weeks.")
	f.pay(customer, invoice, 49)
	f.must("start it again once it is paid", resume(), http.StatusOK)
	f.unpaidIs("paid", id, "active", "", 5)

	// A subscription paused by hand is nobody's debt.
	own, _, _ := f.subscription(1)
	f.must("pause it by hand", f.do(f.first, "pauseSubscription", map[string]any{"id": own}), http.StatusOK)
	f.wait(own, 60)
	f.night()
	f.unpaidIs("paused by hand", own, "paused", "", 0)

	f.turnOff(dunningKey)
	before("after the rule")
	f.night()
	var left map[string]any
	if err := json.Unmarshal([]byte(f.text(`SELECT raw_payload::text FROM customer_subscriptions WHERE id = $1`, earlier)), &left); err != nil {
		f.t.Fatal(err)
	}
	if left["dunning"] != nil {
		f.t.Errorf("without a rule a subscription keeps %v", left["dunning"])
	}
}
