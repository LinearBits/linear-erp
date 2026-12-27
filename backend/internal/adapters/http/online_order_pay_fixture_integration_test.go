//go:build integration

package http_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	systemhttp "github.com/LinearBits/linear-erp/internal/modules/system/handlers/http"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Account codes of the till fixture's chart, and the one deposits are held in.
const (
	acctCash, acctCardClearing, acctHeld, acctRevenue = "1000", "1030", "2300", "4000"
)

// paidRestaurant is a restaurant whose guests can pay on the page: its own
// Stripe account, which is stripeSim, and books that hold what arrives.
type paidRestaurant struct {
	*restaurant
	stripe       *stripeSim
	orders       *online.Service
	hooks        http.Handler
	key, secret  string
	hook         string
	currency     string
	ledgerRefuse *bool
	start        map[string]float64
}

// refusingBooks are the books, which can be made to refuse new money.
type refusingBooks struct {
	plugincaps.DepositHoldingPort
	refuse *bool
}

func (b refusingBooks) HoldDeposit(ctx context.Context, req plugincaps.HoldDepositRequest) (*plugincaps.Deposit, error) {
	if *b.refuse {
		return nil, apperr.Conflict("the accounting period is closed")
	}
	return b.DepositHoldingPort.HoldDeposit(ctx, req)
}

// newPaidRestaurant opens a restaurant whose page asks its guests to pay as
// payment says: shop, choice or online.
func newPaidRestaurant(t *testing.T, payment string) *paidRestaurant {
	t.Helper()
	refuse := false
	p := &paidRestaurant{
		stripe: newStripeSim(), key: "sk_test_" + strings.Repeat("2", 20) + "0000", secret: "whsec_" + strings.Repeat("A", 24),
		ledgerRefuse: &refuse,
	}
	p.stripe.keys[p.key] = true
	p.restaurant = newRestaurant(t, func(d *pluginkit.ServiceDeps) {
		d.OnlinePay = onlinepay.New(d.Config, d.DB, d.TxMgr, nil, func(context.Context) time.Time {
			if p.restaurant == nil {
				return time.Now()
			}
			return p.now
		}, onlinepay.NewStripe(p.stripe, ""))
	})
	clean := func() {
		for _, table := range []string{"online_payment_refund_jobs", "online_payment_refunds", "online_payment_attempts", "online_payment_events", "online_payment_accounts"} {
			if _, err := p.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, p.tenantID); err != nil {
				t.Error(err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	seedSaleJournalChart(p.ctx, t, p.db, p.tenantID, p.companyID, []saleJournalAccount{
		{acctHeld, "Customer Deposits", "liability", "customer_credit_liability"},
	})
	p.deps.Registry.Register(plugincaps.CapDepositHolding,
		refusingBooks{DepositHoldingPort: financemodule.NewDepositHoldingPort(p.till.services.finance), refuse: p.ledgerRefuse})
	crud.RegisterEntity("Notification", "system", p.deps)
	p.holders = []string{"00000000-0000-4000-8000-000000000c11"}
	systemservice.RegisterOnlinePaymentFunctions(p.registry, p.deps)
	hooks := chi.NewRouter()
	systemhttp.MountPaymentWebhooks(hooks, p.deps)
	p.hooks = hooks

	sales, err := pluginkit.Resolve[plugincaps.OnlineOrderSalesPort](p.till.scoped, p.deps.Registry, plugincaps.CapOnlineOrders)
	if err != nil {
		t.Fatal(err)
	}
	p.orders = sales.(*online.Service)
	p.currency = p.text(`SELECT currency FROM companies WHERE id = $1`, p.companyID)

	account := p.do("saveOnlinePayments", map[string]any{"secret_key": p.key})["account"].(map[string]any)
	var ok bool
	if p.hook, ok = strings.CutPrefix(account["webhook_url"].(string), "https://shop.example.com/api/v1/public"); !ok {
		t.Fatalf("webhook address %v", account["webhook_url"])
	}
	if payment != "shop" {
		// Nothing can be asked of the guests before the company can take it.
		if _, err := p.ask(p.till.scoped, "saveOnlineOrderPage", p.with("payment", payment)); !apperr.IsClientStatus(err) {
			t.Fatalf("a page asked for online payment without an account that takes it: %v", err)
		}
	}
	account = p.do("saveOnlinePayments", map[string]any{"webhook_secret": p.secret, "pay_orders": true})["account"].(map[string]any)
	if account["pay_orders"] != true || account["pay_invoices"] != false {
		t.Fatalf("account after switching orders on: %v", account)
	}
	if got := p.save(map[string]any{"payment": payment}); got["payment"] != payment || got["pay_online_ready"] != true {
		t.Fatalf("page saved as %v", got)
	}
	p.start = p.ledger()
	return p
}

// with is the page's settings with one changed, without keeping the change.
func (p *paidRestaurant) with(key string, value any) map[string]any {
	out := map[string]any{}
	for k, v := range p.page {
		out[k] = v
	}
	out[key] = value
	return out
}

// ledger is debit less credit per account code over all the company's lines.
func (p *paidRestaurant) ledger() map[string]float64 {
	p.t.Helper()
	rows, err := p.db.Query(p.ctx, `SELECT a.account_code, COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.tenant_id = $1 AND l.company_id = $2 AND l.deleted_at IS NULL GROUP BY 1`, p.tenantID, p.companyID)
	if err != nil {
		p.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var code string
		var net float64
		if err := rows.Scan(&code, &net); err != nil {
			p.t.Fatal(err)
		}
		out[code] = net
	}
	return out
}

// wantBooks checks how far each account moved since the restaurant opened:
// money in the card clearing account, money held for guests (a liability, so
// held money is negative), revenue (negative) and cash.
func (p *paidRestaurant) wantBooks(when string, clearing, held, revenue, cash float64) {
	p.t.Helper()
	now := p.ledger()
	for code, want := range map[string]float64{acctCardClearing: clearing, acctHeld: held, acctRevenue: revenue, acctCash: cash} {
		if got := now[code] - p.start[code]; fmt.Sprintf("%.2f", got) != fmt.Sprintf("%.2f", want) {
			p.t.Fatalf("%s: account %s moved by %.2f, want %.2f (clearing %.2f, held %.2f, revenue %.2f, cash %.2f)", when, code, got, want,
				now[acctCardClearing]-p.start[acctCardClearing], now[acctHeld]-p.start[acctHeld],
				now[acctRevenue]-p.start[acctRevenue], now[acctCash]-p.start[acctCash])
		}
	}
}

// meal is a basket of two soups, 80 in all, from a guest who leaves an address.
func (p *paidRestaurant) meal(email string, payOnline bool) map[string]any {
	p.t.Helper()
	body := p.basket("takeaway", dish(p.soup, 2))
	if email != "" {
		body["email"] = email
	}
	if payOnline {
		body["pay_online"] = true
	}
	return body
}

func (p *paidRestaurant) from() string {
	p.guests++
	return fmt.Sprintf("10.9.%d.%d", p.guests/250, p.guests%250+1)
}

// pay is where paying the order stands, as its guest sees it.
func (p *paidRestaurant) pay(o placed) map[string]any {
	p.t.Helper()
	code, out, raw := p.visit(p.from(), http.MethodPost, "/order-visits/view", map[string]any{"token": o.token})
	if code != http.StatusOK {
		p.t.Fatalf("the guest's page: %d %s", code, raw)
	}
	state, _ := out["pay"].(map[string]any)
	if state == nil {
		state = map[string]any{}
	}
	state["status"] = out["status"]
	return state
}

// checkout presses Pay and returns the session the guest is sent to.
func (p *paidRestaurant) checkout(o placed) string {
	p.t.Helper()
	code, out, raw := p.visit(p.from(), http.MethodPost, "/order-visits/pay", map[string]any{"token": o.token})
	if code != http.StatusOK {
		p.t.Fatalf("pay: %d %s", code, raw)
	}
	id, ok := strings.CutPrefix(out["url"].(string), "https://checkout.stripe.com/c/pay/")
	if !ok {
		p.t.Fatalf("sent to %v", out["url"])
	}
	return id
}

// hooked posts a message to a webhook address, signed with secret.
func (p *paidRestaurant) hooked(hook, secret string, payload []byte) int {
	p.t.Helper()
	req := httptest.NewRequest(http.MethodPost, hook, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", stripeSigned(payload, secret, p.now))
	req.RemoteAddr = "54.187.174.169:443"
	rec := httptest.NewRecorder()
	p.hooks.ServeHTTP(rec, req)
	return rec.Code
}

// paid is the guest paying on Stripe's page and Stripe saying so. It returns
// the payment and the message, to send again.
func (p *paidRestaurant) paid(o placed) (intent string, event []byte) {
	p.t.Helper()
	session := p.checkout(o)
	intent = p.stripe.pay(session)
	event = p.stripe.event("checkout.session.completed", session)
	if code := p.hooked(p.hook, p.secret, event); code != http.StatusOK {
		p.t.Fatalf("Stripe's message was answered with %d", code)
	}
	return intent, event
}

func (p *paidRestaurant) listed(o placed) map[string]any {
	p.t.Helper()
	for _, row := range p.do("listOnlineOrders", map[string]any{"register_id": p.till.register})["orders"].([]any) {
		if order := row.(map[string]any); order["id"] == o.id {
			return order
		}
	}
	return nil
}

func (p *paidRestaurant) column(o placed, column string) string {
	p.t.Helper()
	return p.text(`SELECT `+column+`::text FROM online_orders WHERE id = $1`, o.id)
}

// money is the order's own account of what its guest paid.
func (p *paidRestaurant) money(o placed) string {
	p.t.Helper()
	return p.text(`SELECT concat_ws(' ', 'paid', paid_amount::float8, 'sale', sale_paid_amount::float8, 'due', refund_due_amount::float8,
		'back', refunded_amount::float8) FROM online_orders WHERE id = $1`, o.id)
}

func (p *paidRestaurant) attempt(o placed) string {
	p.t.Helper()
	return p.text(`SELECT COALESCE((SELECT concat_ws(' ', status, NULLIF(review_reason, '')) FROM online_payment_attempts
		WHERE reference_id = $1 ORDER BY created_at DESC LIMIT 1), 'none')`, o.id)
}

func (p *paidRestaurant) notices(o placed) string {
	p.t.Helper()
	return p.text(`SELECT count(*)::text FROM notifications WHERE company_id = $1 AND type = 'online_payment' AND entity_id = $2`, p.companyID, o.id)
}

func (p *paidRestaurant) decline(o placed, reason string) (map[string]any, error) {
	body := p.at(o)
	body["reason"] = reason
	return p.ask(p.till.scoped, "declineOnlineOrder", body)
}

// prepaidSale rings the order up with what the guest paid online as its tender.
func (p *paidRestaurant) prepaidSale(o placed) salestypes.ProcessSaleRequest {
	p.t.Helper()
	req := p.sale(o)
	req.PaymentMethod = plugincaps.PrepaidOrderTender
	return req
}

// takings is what the till's shift report says it took, per tender.
func (p *paidRestaurant) takings() map[string]float64 {
	p.t.Helper()
	out, err := p.till.pos.GetSessionSummaryFromPayload(p.till.scoped, p.till.session)
	if err != nil {
		p.t.Fatalf("session summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	byTender, _ := summary["takings_by_tender"].(map[string]float64)
	return byTender
}

func (p *paidRestaurant) sweep() {
	p.t.Helper()
	if err := p.orders.Sweep(p.ctx, p.app); err != nil {
		p.t.Fatalf("sweep: %v", err)
	}
}

// lastMail checks that the newest mail to address has the subject and says text.
func (p *paidRestaurant) lastMail(address, subject, text string) {
	p.t.Helper()
	p.deliver()
	mails := p.box.To(address)
	if len(mails) == 0 {
		p.t.Fatalf("no mail to %s", address)
	}
	last := mails[len(mails)-1]
	if last.Subject != subject || !strings.Contains(last.Text, text) {
		p.t.Fatalf("the last mail to %s is %q:\n%s\nwant %q saying %q", address, last.Subject, last.Text, subject, text)
	}
}
