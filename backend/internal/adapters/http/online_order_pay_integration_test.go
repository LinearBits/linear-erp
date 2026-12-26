//go:build integration

package http_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A guest of a page that takes online payments only pays before the kitchen
// hears of the order; the money is held until the till rings the order up and
// takes it as the sale's tender, and a void puts it back.
func TestOnlineOrderPaidOnlineIsHeldThenSoldAtTheTill(t *testing.T) {
	p := newPaidRestaurant(t, "online")
	_, page, raw := p.visit(p.from(), http.MethodGet, "/order-pages/"+p.link, nil)
	if page["payment"] != "online" {
		t.Fatalf("the page says guests pay %v: %s", page["payment"], raw)
	}
	mail := "paid-" + uuid.NewString()[:8] + "@example.test"
	order := p.place(p.meal(mail, false))

	// Until it is paid no till has it, nothing is cooked and nobody is written to.
	if state := p.pay(order); state["state"] != "awaiting" || state["can_pay"] != true || state["amount"] != 80.0 || state["until"] == nil {
		t.Fatalf("a new order's payment: %v", state)
	}
	if row := p.listed(order); row != nil {
		t.Fatalf("the till sees an unpaid order: %v", row)
	}
	if _, err := p.ask(p.till.scoped, "acceptOnlineOrder", map[string]any{
		"register_id": p.till.register, "session_id": p.till.session, "order_id": order.id, "minutes": 10,
	}); err == nil || !strings.Contains(err.Error(), "not paid") {
		t.Fatalf("an unpaid order was accepted: %v", err)
	}
	p.wantMails(mail)
	p.wantBooks("before paying", 0, 0, 0, 0)

	// The provider is asked for what the server says the order costs, and is
	// given a page to come back to that names no order.
	session := p.checkout(order)
	asked := p.stripe.get(session)
	if asked.amount != 8000 || asked.currency != p.currency || asked.success != "https://shop.example.com/erp/order/status?pay=done" ||
		asked.cancel != "https://shop.example.com/erp/order/status?pay=back" || strings.Contains(asked.success+asked.cancel+asked.reference, order.token) {
		t.Fatalf("asked Stripe for %+v", asked)
	}
	if again := p.checkout(order); again != session || p.stripe.opened() != 1 {
		t.Fatalf("pressing Pay twice opened %d pages", p.stripe.opened())
	}

	// A message signed with another company's secret is not Stripe's.
	intent := p.stripe.pay(session)
	event := p.stripe.event("checkout.session.completed", session)
	if code := p.hooked(p.hook, "whsec_"+strings.Repeat("B", 24), event); code == http.StatusOK || p.column(order, "paid_amount::float8") != "0" {
		t.Fatalf("a message with another secret: %d, paid %s", code, p.column(order, "paid_amount::float8"))
	}
	if code := p.hooked(p.hook, p.secret, event); code != http.StatusOK {
		t.Fatalf("Stripe's message: %d", code)
	}
	if state := p.pay(order); state["state"] != "paid" || state["amount"] != 80.0 || state["status"] != "new" {
		t.Fatalf("after paying: %v", state)
	}
	if got := p.attempt(order); got != "paid" {
		t.Fatalf("the attempt is %s", got)
	}
	p.wantBooks("paid", 80, -80, 0, 0)
	p.wantMails(mail, "We got your order "+order.number)
	row := p.listed(order)
	if row == nil || row["pay_state"] != "paid" || row["held"] != 80.0 || row["pay_online"] != true {
		t.Fatalf("the till's row of a paid order: %v", row)
	}

	// The same message again, and the guest coming back, change nothing.
	if code := p.hooked(p.hook, p.secret, event); code != http.StatusOK {
		t.Fatalf("the message again: %d", code)
	}
	if code, _, raw := p.visit(p.from(), http.MethodPost, "/order-visits/paid", map[string]any{"token": order.token}); code != http.StatusOK {
		t.Fatalf("coming back: %d %s", code, raw)
	}
	p.wantBooks("paid, told twice", 80, -80, 0, 0)
	if n := p.text(`SELECT count(*)::text FROM payments WHERE tenant_id = $1 AND reference_type = 'online_order' AND reference_id = $2`, p.tenantID, order.id); n != "1" {
		t.Fatalf("%s deposits for one payment", n)
	}
	if code, _, raw := p.visit(p.from(), http.MethodPost, "/order-visits/pay", map[string]any{"token": order.token}); code != http.StatusConflict || p.stripe.opened() != 1 {
		t.Fatalf("a paid order opened another page to pay on: %d %s", code, raw)
	}

	// The kitchen is told not to ask for the money again.
	accepted := p.accept(order)
	ticket, _ := accepted["order"].(map[string]any)["kitchen_ticket_id"].(string)
	if notes := p.text(`SELECT COALESCE(notes, '') FROM pos_kitchen_tickets WHERE id = $1`, ticket); !strings.Contains(notes, "PAID ONLINE") {
		t.Fatalf("the kitchen ticket says %q", notes)
	}

	// Cash for an order that is paid would charge the guest twice.
	before := p.takings()
	if _, err := p.sell(p.sale(order)); err == nil || !strings.Contains(err.Error(), "Paid online") {
		t.Fatalf("a paid order was paid again in cash: %v", err)
	}
	// Money that is held for an order pays for no other sale.
	stray := p.till.cashSale(40, p.soup)
	stray.PaymentMethod = "prepaid_order"
	if _, err := p.sell(stray); err == nil {
		t.Fatal("a sale without an order was paid with an order's money")
	}

	rung := p.prepaidSale(order)
	sale, err := p.sell(rung)
	if err != nil {
		t.Fatalf("ringing up the paid order: %v", err)
	}
	if got := p.money(order); got != "paid 80 sale 80 due 0 back 0" || p.status(order) != "completed" {
		t.Fatalf("after the sale: %s, %s", got, p.status(order))
	}
	// The sale is revenue taken from what was held: the card money is in the
	// clearing account once, and no cash moved.
	p.wantBooks("sold", 80, 0, -80, 0)
	if net := posMoneyAccountNet(p.ctx, t, p.db, p.tenantID, p.companyID, "sale:"+sale); net[acctHeld] != 80 || net[acctRevenue] != -80 || net[acctCardClearing] != 0 || net[acctCash] != 0 {
		t.Fatalf("the sale's journal = %v, want held 80 against revenue 80 and nothing else", net)
	}
	if uses := p.text(`SELECT count(*)::text FROM deposit_uses WHERE tenant_id = $1 AND kind = 'sold' AND sale_id = $2`, p.tenantID, sale); uses != "1" {
		t.Fatalf("%s uses of the held money by the sale", uses)
	}
	// The shift did not take it in cash or by card at this till.
	after := p.takings()
	if after["cash"] != before["cash"] || after["card"] != before["card"] || after["mobile"] != before["mobile"] ||
		after["prepaid_order"]-before["prepaid_order"] != 80 {
		t.Fatalf("shift takings moved from %v to %v, want only prepaid_order up by 80", before, after)
	}
	if drawer := p.text(`SELECT COALESCE(sum(amount), 0)::float8::text FROM cash_movements WHERE tenant_id = $1 AND session_id = $2`, p.tenantID, p.till.session); drawer != "0" {
		t.Fatalf("the drawer moved by %s", drawer)
	}
	// The same sale sent again is the same sale, and another one is refused.
	if again, err := p.sell(rung); err != nil || again != sale {
		t.Fatalf("the same sale again = %s, %v", again, err)
	}
	if _, err := p.sell(p.prepaidSale(order)); err == nil {
		t.Fatal("the order was sold twice")
	}
	p.wantBooks("sold once", 80, 0, -80, 0)

	// A void holds the money again, and declining the order then gives it back.
	if _, err := p.till.services.sales.VoidSale(p.till.scoped, salestypes.VoidSaleRequest{SaleID: sale, Reason: "wrong order"}); err != nil {
		t.Fatalf("void: %v", err)
	}
	if got := p.money(order); got != "paid 80 sale 0 due 0 back 0" || p.status(order) != "ready" {
		t.Fatalf("after the void: %s, %s", got, p.status(order))
	}
	p.wantBooks("voided", 80, -80, 0, 0)
	if row := p.listed(order); row == nil || row["held"] != 80.0 {
		t.Fatalf("the till's row after the void: %v", row)
	}
	declined, err := p.decline(order, "The kitchen closed early")
	if err != nil || declined["pay_state"] != "refunded" {
		t.Fatalf("declining a paid order: %v, %v", declined, err)
	}
	if got := p.money(order); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refunds[intent] != 8000 {
		t.Fatalf("after declining: %s, Stripe gave back %d", got, p.stripe.refunds[intent])
	}
	p.wantBooks("refunded", 0, 0, 0, 0)
	if state := p.pay(order); state["state"] != "refunded" || state["returned"] != 80.0 {
		t.Fatalf("the guest sees %v", state)
	}
	if row := p.listed(order); row != nil {
		t.Fatalf("a declined and refunded order is still listed: %v", row)
	}
	// Stripe's own message about that refund is no news.
	if code := p.hooked(p.hook, p.secret, p.stripe.refundEvent(intent, 8000, 8000)); code != http.StatusOK || p.attempt(order) != "refunded" {
		t.Fatalf("Stripe's message about the refund: %d, attempt %s", code, p.attempt(order))
	}
	if n := p.notices(order); n != "0" {
		t.Fatalf("%s notices for a payment that needed nobody", n)
	}
	p.lastMail(mail, "We cannot make your order "+order.number, "going back to your card")
}

// Where guests choose, an order to pay at the shop goes on as before, and a
// guest who paid and calls the order off gets the money back.
func TestOnlineOrderGuestChoosesAndCancelsForARefund(t *testing.T) {
	p := newPaidRestaurant(t, "choice")
	atShop := p.place(p.meal("", false))
	if state := p.pay(atShop); state["state"] != nil || p.listed(atShop) == nil || p.column(atShop, "pay_online") != "false" {
		t.Fatalf("an order to pay at the shop: %v", state)
	}

	mail := "cancel-" + uuid.NewString()[:8] + "@example.test"
	order := p.place(p.meal(mail, true))
	if p.listed(order) != nil {
		t.Fatal("the till sees an order that waits for its payment")
	}
	// The guest pays, and calls the order off before Stripe's message arrived:
	// the payment is found, recorded and given back.
	session := p.checkout(order)
	intent := p.stripe.pay(session)
	code, out, raw := p.visit(p.from(), http.MethodPost, "/order-visits/cancel", map[string]any{"token": order.token})
	state, _ := out["pay"].(map[string]any)
	if code != http.StatusOK || out["status"] != "cancelled" || state["state"] != "refunded" || state["returned"] != 80.0 {
		t.Fatalf("cancelling a paid order: %d %s", code, raw)
	}
	if got := p.money(order); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refunds[intent] != 8000 || p.stripe.refundCalls != 1 {
		t.Fatalf("after cancelling: %s, Stripe gave back %d in %d calls", got, p.stripe.refunds[intent], p.stripe.refundCalls)
	}
	p.wantBooks("paid and cancelled", 0, 0, 0, 0)
	p.lastMail(mail, "Your payment for order "+order.number+" is going back to you", "going back to your card")
	// Cancelling again, and Stripe's late message about the payment, move nothing.
	p.visit(p.from(), http.MethodPost, "/order-visits/cancel", map[string]any{"token": order.token})
	p.hooked(p.hook, p.secret, p.stripe.event("checkout.session.completed", session))
	p.sweep()
	if got := p.money(order); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refunds[intent] != 8000 {
		t.Fatalf("told again: %s, Stripe gave back %d", got, p.stripe.refunds[intent])
	}
	p.wantBooks("told again", 0, 0, 0, 0)

	// A refund Stripe refuses leaves the order with the till as owing, says
	// why, tells the staff once, and works when it is tried again.
	owing := p.place(p.meal("", true))
	owedIntent, _ := p.paid(owing)
	p.accept(owing)
	p.stripe.refuseRefunds = true
	declined, err := p.decline(owing, "Out of soup")
	if err != nil || declined["pay_state"] != "refund_due" || declined["refund_due"] != 80.0 || !strings.Contains(declined["refund_problem"].(string), "balance is too low") {
		t.Fatalf("declined while Stripe refuses: %v, %v", declined, err)
	}
	if got := p.money(owing); got != "paid 80 sale 0 due 80 back 0" || p.notices(owing) != "1" {
		t.Fatalf("owing: %s, %s notices", got, p.notices(owing))
	}
	p.wantBooks("owing", 80, -80, 0, 0)
	if row := p.listed(owing); row == nil || row["status"] != "declined" || row["pay_state"] != "refund_due" {
		t.Fatalf("an order that owes a refund is not with the till: %v", row)
	}
	if state := p.pay(owing); state["state"] != "returning" || state["returning"] != 80.0 {
		t.Fatalf("the guest of an order that owes: %v", state)
	}
	if again, err := p.ask(p.till.scoped, "refundOnlineOrder", p.at(owing)); err != nil || again["pay_state"] != "refund_due" || p.notices(owing) != "1" {
		t.Fatalf("trying again while Stripe refuses: %v, %v, %s notices", again, err, p.notices(owing))
	}
	// Stripe is unreachable: the same.
	p.stripe.refuseRefunds, p.stripe.down = false, true
	if again, err := p.ask(p.till.scoped, "refundOnlineOrder", p.at(owing)); err != nil || again["pay_state"] != "refund_due" || !strings.Contains(again["refund_problem"].(string), "could not be reached") {
		t.Fatalf("trying again while Stripe is down: %v, %v", again, err)
	}
	p.stripe.down = false
	done, err := p.ask(p.till.scoped, "refundOnlineOrder", p.at(owing))
	if err != nil || done["pay_state"] != "refunded" || done["refund_problem"] != nil {
		t.Fatalf("trying again: %v, %v", done, err)
	}
	if got := p.money(owing); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refunds[owedIntent] != 8000 {
		t.Fatalf("refunded: %s, Stripe gave back %d", got, p.stripe.refunds[owedIntent])
	}
	p.wantBooks("refunded at last", 0, 0, 0, 0)
	if _, err := p.ask(p.till.scoped, "refundOnlineOrder", p.at(owing)); !apperr.IsClientStatus(err) || p.stripe.refunds[owedIntent] != 8000 {
		t.Fatalf("a second refund: %v, Stripe gave back %d", err, p.stripe.refunds[owedIntent])
	}

	// The account stops taking orders' payments: the page asks for none.
	p.do("saveOnlinePayments", map[string]any{"pay_orders": false})
	if _, page, _ := p.visit(p.from(), http.MethodGet, "/order-pages/"+p.link, nil); page["payment"] != "shop" {
		t.Fatalf("without the account the page says guests pay %v", page["payment"])
	}
	if code, _, raw := p.send(p.from(), p.meal("", true)); code != http.StatusConflict {
		t.Fatalf("an order to pay online without the account: %d %s", code, raw)
	}
}

// An order nobody paid is called off by itself and counts for nothing; money
// that arrives for an order that is over, in another amount, or that the books
// refuse, ends with a person and never as a paid order.
func TestOnlineOrderUnpaidExpiresAndStrayMoneyNeedsReview(t *testing.T) {
	p := newPaidRestaurant(t, "online")
	mail := "late-" + uuid.NewString()[:8] + "@example.test"

	// Not paid in time: the page at Stripe is closed first, then the order.
	unpaid := p.place(p.meal(mail, false))
	session := p.checkout(unpaid)
	p.sweep()
	if p.status(unpaid) != "new" || p.stripe.get(session).status != "open" {
		t.Fatalf("an order with time left: %s, session %s", p.status(unpaid), p.stripe.get(session).status)
	}
	p.now = p.now.Add(21 * time.Minute)
	if _, _, raw := p.visit(p.from(), http.MethodPost, "/order-visits/pay", map[string]any{"token": unpaid.token}); !strings.Contains(raw, "ran out") {
		t.Fatalf("paying too late: %s", raw)
	}
	if state := p.pay(unpaid); state["status"] != "cancelled" || state["state"] != "unpaid" || p.stripe.get(session).status != "expired" {
		t.Fatalf("after its time: %v, session %s", state, p.stripe.get(session).status)
	}
	if reason := p.column(unpaid, "reason"); !strings.Contains(reason, "not paid in time") || p.attempt(unpaid) != "expired" {
		t.Fatalf("called off for %q, attempt %s", reason, p.attempt(unpaid))
	}
	p.wantMails(mail)
	p.wantBooks("never paid", 0, 0, 0, 0)

	// The job does the same for a guest who never comes back, and Stripe being
	// down keeps the order until its page is known to be closed.
	gone := p.place(p.meal("", false))
	goneSession := p.checkout(gone)
	p.now = p.now.Add(21 * time.Minute)
	p.stripe.down = true
	p.sweep()
	if p.status(gone) != "new" {
		t.Fatalf("called off without closing its page at Stripe: %s", p.status(gone))
	}
	p.stripe.down = false
	p.sweep()
	if p.status(gone) != "cancelled" || p.stripe.get(goneSession).status != "expired" {
		t.Fatalf("after the job: %s, session %s", p.status(gone), p.stripe.get(goneSession).status)
	}
	// One that was paid at the last moment is the guest's order, not called off.
	lastMoment := p.place(p.meal("", false))
	p.stripe.pay(p.checkout(lastMoment))
	p.now = p.now.Add(21 * time.Minute)
	p.sweep()
	if got := p.money(lastMoment); p.status(lastMoment) != "new" || got != "paid 80 sale 0 due 0 back 0" || p.listed(lastMoment) == nil {
		t.Fatalf("paid at the last moment: %s, %s", p.status(lastMoment), got)
	}
	p.wantBooks("paid at the last moment", 80, -80, 0, 0)
	if _, err := p.decline(lastMoment, "Closed"); err != nil {
		t.Fatal(err)
	}
	p.wantBooks("and given back", 0, 0, 0, 0)

	// Orders that wait for their payment, or ran out of time, do not fill the
	// page for the next guest.
	p.exec(`INSERT INTO online_orders (tenant_id, company_id, order_number, secret_hash, request_hash, order_type, phone, lines, pay_online, pay_expires_at)
		SELECT $1, $2, 'SEED-' || n, md5(n::text) || md5('a' || n), md5('b' || n) || md5('c' || n), 'takeaway', 'x' || n, '[]', true, $3::timestamptz
		FROM generate_series(1, 70) n`, p.tenantID, p.companyID, p.now.Add(-time.Minute))
	p.place(p.meal("", false))
	p.exec(`UPDATE online_orders SET pay_expires_at = $2 WHERE tenant_id = $1 AND order_number LIKE 'SEED-%'`, p.tenantID, p.now.Add(time.Hour))
	if code, _, raw := p.send(p.from(), p.meal("", false)); code != http.StatusConflict {
		t.Fatalf("a page with 70 orders waiting for payment took another: %d %s", code, raw)
	}
	p.exec(`DELETE FROM online_orders WHERE tenant_id = $1 AND order_number LIKE 'SEED-%'`, p.tenantID)

	// Paid after the order was called off: held, owed back and given back.
	late := p.place(p.meal(mail, false))
	lateSession := p.checkout(late)
	p.exec(`UPDATE online_orders SET status = 'cancelled', finished_at = now() WHERE id = $1`, late.id)
	intent := p.stripe.pay(lateSession)
	event := p.stripe.event("checkout.session.completed", lateSession)
	if code := p.hooked(p.hook, p.secret, event); code != http.StatusOK {
		t.Fatalf("a payment for a cancelled order: %d", code)
	}
	if got := p.money(late); got != "paid 80 sale 0 due 80 back 0" || p.attempt(late) != "needs_review held" || p.notices(late) != "1" {
		t.Fatalf("paid after it was called off: %s, attempt %s, %s notices", got, p.attempt(late), p.notices(late))
	}
	p.wantBooks("held for a cancelled order", 80, -80, 0, 0)
	if state := p.pay(late); state["state"] != "returning" || state["status"] != "cancelled" {
		t.Fatalf("the guest who paid too late sees %v", state)
	}
	if row := p.listed(late); row == nil || row["pay_state"] != "refund_due" {
		t.Fatalf("the till's row of it: %v", row)
	}
	p.hooked(p.hook, p.secret, event)
	p.sweep()
	if got := p.money(late); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refunds[intent] != 8000 {
		t.Fatalf("after the job: %s, Stripe gave back %d", got, p.stripe.refunds[intent])
	}
	p.wantBooks("and given back by the job", 0, 0, 0, 0)
	p.lastMail(mail, "Your payment for order "+late.number+" is going back to you", "going back to your card")

	// Another amount than the order costs is nobody's payment: nothing is
	// booked, the order is not paid, and the staff and the guest are told.
	odd := p.place(p.meal("", false))
	oddSession := p.checkout(odd)
	p.stripe.change(oddSession, func(s *simSession) { s.amount = 100 })
	p.stripe.pay(oddSession)
	if code := p.hooked(p.hook, p.secret, p.stripe.event("checkout.session.completed", oddSession)); code != http.StatusOK {
		t.Fatalf("a payment of another amount: %d", code)
	}
	if got := p.money(odd); got != "paid 0 sale 0 due 0 back 0" || p.attempt(odd) != "needs_review amount_mismatch" || p.notices(odd) != "1" {
		t.Fatalf("another amount: %s, attempt %s, %s notices", got, p.attempt(odd), p.notices(odd))
	}
	p.wantBooks("another amount", 0, 0, 0, 0)
	if state := p.pay(odd); state["state"] != "checking" || state["can_pay"] == true {
		t.Fatalf("the guest whose payment is being looked at sees %v", state)
	}
	if row := p.listed(odd); row == nil || row["pay_state"] != "checking" {
		t.Fatalf("the till's row of it: %v", row)
	}
	if _, err := p.ask(p.till.scoped, "acceptOnlineOrder", map[string]any{
		"register_id": p.till.register, "session_id": p.till.session, "order_id": odd.id, "minutes": 10,
	}); err == nil || !strings.Contains(err.Error(), "could not be recorded") {
		t.Fatalf("an order whose payment needs a look was accepted: %v", err)
	}
	opened := p.stripe.opened()
	if code, _, raw := p.visit(p.from(), http.MethodPost, "/order-visits/pay", map[string]any{"token": odd.token}); code != http.StatusConflict || p.stripe.opened() != opened {
		t.Fatalf("a second payment was asked for: %d %s", code, raw)
	}
	p.now = p.now.Add(time.Hour)
	p.sweep()
	if p.status(odd) != "new" {
		t.Fatalf("an order whose money needs a look was called off as unpaid: %s", p.status(odd))
	}
	refunds := p.stripe.refundCalls
	if _, err := p.decline(odd, "Please order again"); err != nil || p.stripe.refundCalls != refunds || p.status(odd) != "declined" {
		t.Fatalf("declining it: %v, %d refunds asked of Stripe", err, p.stripe.refundCalls-refunds)
	}

	// The books refuse the money: the same, and never a paid order.
	*p.ledgerRefuse = true
	refused := p.place(p.meal("", false))
	refusedSession := p.checkout(refused)
	p.stripe.pay(refusedSession)
	if code := p.hooked(p.hook, p.secret, p.stripe.event("checkout.session.completed", refusedSession)); code != http.StatusOK {
		t.Fatalf("a payment the books refuse: %d", code)
	}
	if got := p.money(refused); got != "paid 0 sale 0 due 0 back 0" || p.attempt(refused) != "needs_review not_recorded" || p.notices(refused) != "1" {
		t.Fatalf("refused by the books: %s, attempt %s, %s notices", got, p.attempt(refused), p.notices(refused))
	}
	if state := p.pay(refused); state["state"] != "checking" {
		t.Fatalf("the guest sees %v", state)
	}
	p.wantBooks("refused by the books", 0, 0, 0, 0)
	*p.ledgerRefuse = false
}

// What a guest paid covers the sale as far as it goes: a cart that grew is
// paid up at the till, and what a cart that shrank leaves over goes back.
func TestOnlineOrderPaidOnlineAndChangedAtTheTill(t *testing.T) {
	p := newPaidRestaurant(t, "online")
	grown := p.place(p.meal("", false))
	p.paid(grown)
	p.accept(grown)
	// A third soup at the till: 80 were paid online, 40 are paid in cash.
	more := p.sale(grown)
	more.Items[0].Quantity, more.Items[0].LineTotal = 3, decimal.NewFromInt(120)
	more.Subtotal, more.Total, more.AmountReceived = decimal.NewFromInt(120), decimal.NewFromInt(120), decimal.NewFromInt(120)
	more.PaymentMethod = "split"
	more.SplitPayments = []byte(`[{"method":"prepaid_order","amount":80},{"method":"cash","amount":40}]`)
	sale, err := p.sell(more)
	if err != nil {
		t.Fatalf("a bigger cart: %v", err)
	}
	if got := p.money(grown); got != "paid 80 sale 80 due 0 back 0" {
		t.Fatalf("a bigger cart: %s", got)
	}
	if net := posMoneyAccountNet(p.ctx, t, p.db, p.tenantID, p.companyID, "sale:"+sale); net[acctHeld] != 80 || net[acctCash] != 40 || net[acctRevenue] != -120 || net[acctCardClearing] != 0 {
		t.Fatalf("the bigger sale's journal = %v", net)
	}
	p.wantBooks("a bigger cart", 80, 0, -120, 40)

	// One soup instead of two: the sale takes 40, the other 40 go back.
	shrunk := p.place(p.meal("", false))
	intent, _ := p.paid(shrunk)
	p.accept(shrunk)
	less := p.prepaidSale(shrunk)
	less.Items[0].Quantity, less.Items[0].LineTotal = 1, decimal.NewFromInt(40)
	less.Subtotal, less.Total, less.AmountReceived = decimal.NewFromInt(40), decimal.NewFromInt(40), decimal.NewFromInt(40)
	if _, err := p.sell(less); err != nil {
		t.Fatalf("a smaller cart: %v", err)
	}
	if got := p.money(shrunk); got != "paid 80 sale 40 due 40 back 0" {
		t.Fatalf("a smaller cart: %s", got)
	}
	if row := p.listed(shrunk); row == nil || row["status"] != "completed" || row["refund_due"] != 40.0 {
		t.Fatalf("a sold order that owes its guest: %v", row)
	}
	p.sweep()
	if got := p.money(shrunk); got != "paid 80 sale 40 due 0 back 40" || p.stripe.refunds[intent] != 4000 {
		t.Fatalf("after the job: %s, Stripe gave back %d", got, p.stripe.refunds[intent])
	}
	p.wantBooks("a smaller cart", 120, 0, -160, 40)
	if p.listed(shrunk) != nil {
		t.Fatal("a sold order that owes nothing is still listed")
	}
}

// Stripe's message for one company's order, sent to another company's address
// with that company's own secret, pays nothing.
func TestOnlineOrderPaymentStaysInItsCompany(t *testing.T) {
	p := newPaidRestaurant(t, "online")
	order := p.place(p.meal("", false))
	session := p.checkout(order)
	p.stripe.pay(session)
	event := p.stripe.event("checkout.session.completed", session)

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(p.ctx, t, p.db, tenantID, companyID, "IT Other payer", "Other restaurant")
	t.Cleanup(func() { p.exec(`DELETE FROM online_payment_accounts WHERE tenant_id = $1`, tenantID) })
	theirKey := "sk_test_" + strings.Repeat("3", 20)
	theirSecret := "whsec_" + strings.Repeat("C", 24)
	p.stripe.keys[theirKey] = true
	theirs := tenant.WithScope(p.ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-other", Role: "tenant_admin"})
	account, err := p.ask(theirs, "saveOnlinePayments", map[string]any{"secret_key": theirKey})
	if err != nil {
		t.Fatal(err)
	}
	theirHook, _ := strings.CutPrefix(account["account"].(map[string]any)["webhook_url"].(string), "https://shop.example.com/api/v1/public")
	if _, err := p.ask(theirs, "saveOnlinePayments", map[string]any{"webhook_secret": theirSecret, "pay_orders": true}); err != nil {
		t.Fatal(err)
	}
	if theirHook == p.hook || theirHook == "" {
		t.Fatalf("the two companies share a webhook address: %s", theirHook)
	}
	// Their address and their secret: the message is theirs, and names nothing of theirs.
	p.hooked(theirHook, theirSecret, event)
	// Our address with their secret: not signed by our Stripe account.
	if code := p.hooked(p.hook, theirSecret, event); code == http.StatusOK {
		t.Fatal("a message signed with another company's secret was taken")
	}
	if got := p.money(order); got != "paid 0 sale 0 due 0 back 0" || p.attempt(order) != "created" || p.listed(order) != nil {
		t.Fatalf("another company paid our order: %s, attempt %s", got, p.attempt(order))
	}
	p.wantBooks("another company's message", 0, 0, 0, 0)
	// They cannot refund or follow it either.
	if _, err := p.ask(theirs, "refundOnlineOrder", p.at(order)); err == nil {
		t.Fatal("another company refunded our order")
	}
	// Our own message still pays it.
	if code := p.hooked(p.hook, p.secret, event); code != http.StatusOK || p.money(order) != "paid 80 sale 0 due 0 back 0" {
		t.Fatalf("our own message: %d, %s", code, p.money(order))
	}

	// Somebody gives the money back in Stripe by hand: the staff are told, the
	// books are left alone, and declining the order then records that refund
	// without asking Stripe for the money a second time.
	intent := p.stripe.get(session).intent
	if code := p.hooked(p.hook, p.secret, p.stripe.refundEvent(intent, 8000, 8000)); code != http.StatusOK {
		t.Fatalf("Stripe's message about a refund made by hand: %d", code)
	}
	if got := p.attempt(order); got != "refunded refunded" || p.notices(order) != "1" {
		t.Fatalf("after a refund by hand: attempt %s, %s notices", got, p.notices(order))
	}
	p.wantBooks("refunded by hand", 80, -80, 0, 0)
	if _, err := p.decline(order, "Refunded already"); err != nil {
		t.Fatal(err)
	}
	if got := p.money(order); got != "paid 80 sale 0 due 0 back 80" || p.stripe.refundCalls != 0 {
		t.Fatalf("declined after a refund by hand: %s, %d refunds asked of Stripe", got, p.stripe.refundCalls)
	}
	p.wantBooks("refund by hand recorded", 0, 0, 0, 0)
}
