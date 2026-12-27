//go:build integration

package http_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	systemhttp "github.com/LinearBits/linear-erp/internal/modules/system/handlers/http"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// stripeSim stands in for Stripe: it keeps the checkout sessions the server
// opens, each under the key that opened it. No test reaches the real Stripe.
type stripeSim struct {
	mu       sync.Mutex
	keys     map[string]bool
	sessions map[string]*simSession
	byKey    map[string]string
	order    []string
	down     bool
	calls    []string
	events   int
	// refunds is what went back per payment, refundKeys the answers given so
	// far; refuseRefunds makes Stripe say no.
	refunds       map[string]int64
	refundKeys    map[string]string
	refundCalls   int
	refuseRefunds bool
	// loseRefunds takes the refund and loses the answer; onRefund runs while the
	// provider is being asked. brokenRefunds makes Stripe fail by itself.
	loseRefunds   bool
	brokenRefunds bool
	onRefund      func()
}

type simSession struct {
	id, key, status, paymentStatus, intent, reference, success, cancel, name string
	amount, expires                                                          int64
	currency                                                                 string
}

func newStripeSim() *stripeSim {
	return &stripeSim{
		keys: map[string]bool{}, sessions: map[string]*simSession{}, byKey: map[string]string{},
		refunds: map[string]int64{}, refundKeys: map[string]string{},
	}
}

func (s *simSession) json() string {
	intent := "null"
	if s.intent != "" {
		intent = strconv.Quote(s.intent)
	}
	return fmt.Sprintf(`{"id":%q,"object":"checkout.session","url":"https://checkout.stripe.com/c/pay/%s","status":%q,"payment_status":%q,`+
		`"payment_intent":%s,"amount_total":%d,"currency":%q,"expires_at":%d,"client_reference_id":%q}`,
		s.id, s.id, s.status, s.paymentStatus, intent, s.amount, strings.ToLower(s.currency), s.expires, s.reference)
}

func (s *stripeSim) Do(_ context.Context, r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	onRefund := s.onRefund
	s.mu.Unlock()
	if onRefund != nil && r.URL.Path == "/v1/refunds" {
		onRefund()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answer := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	}
	if r.URL.Host != "api.stripe.com" || r.URL.Scheme != "https" {
		return nil, fmt.Errorf("a call left for %s", r.URL.Host)
	}
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	if s.down {
		return nil, fmt.Errorf("stripe is down")
	}
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !s.keys[key] {
		return answer(401, `{"error":{"message":"Invalid API Key provided"}}`)
	}
	if r.Method == http.MethodPost && r.URL.Path == "/v1/refunds" {
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))
		status, body := s.refund(key, r.Header.Get("Idempotency-Key"), form)
		if s.loseRefunds {
			return nil, fmt.Errorf("the answer was lost")
		}
		return answer(status, body)
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/checkout/sessions")
	switch {
	case r.Method == http.MethodGet && path == "":
		return answer(200, `{"object":"list","data":[]}`)
	case r.Method == http.MethodPost && path == "":
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))
		idem := key + "|" + r.Header.Get("Idempotency-Key")
		if id, ok := s.byKey[idem]; ok {
			return answer(200, s.sessions[id].json())
		}
		amount, _ := strconv.ParseInt(form.Get("line_items[0][price_data][unit_amount]"), 10, 64)
		expires, _ := strconv.ParseInt(form.Get("expires_at"), 10, 64)
		if form.Get("mode") != "payment" || amount <= 0 || expires == 0 || form.Get("success_url") == "" {
			return answer(400, `{"error":{"message":"bad request"}}`)
		}
		session := &simSession{
			id: "cs_test_" + strings.ReplaceAll(uuid.NewString(), "-", ""), key: key, status: "open", paymentStatus: "unpaid",
			amount: amount, currency: strings.ToUpper(form.Get("line_items[0][price_data][currency]")), expires: expires,
			reference: form.Get("client_reference_id"), success: form.Get("success_url"), cancel: form.Get("cancel_url"),
			name: form.Get("line_items[0][price_data][product_data][name]"),
		}
		s.sessions[session.id], s.byKey[idem], s.order = session, session.id, append(s.order, session.id)
		return answer(200, session.json())
	}
	id, action, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	session := s.sessions[id]
	if session == nil || session.key != key {
		return answer(404, `{"error":{"code":"resource_missing","message":"No such checkout.session"}}`)
	}
	switch {
	case r.Method == http.MethodGet && action == "":
		return answer(200, session.json())
	case r.Method == http.MethodPost && action == "expire":
		if session.status != "open" {
			return answer(400, `{"error":{"message":"Only Checkout Sessions with a status in [\"open\"] can be expired."}}`)
		}
		session.status = "expired"
		return answer(200, session.json())
	}
	return answer(404, `{"error":{"message":"unknown"}}`)
}

// refund gives money of a paid session back, once per idempotency key.
func (s *stripeSim) refund(key, idem string, form url.Values) (int, string) {
	s.refundCalls++
	if s.brokenRefunds {
		return 500, `{"error":{"type":"api_error","message":"Something went wrong."}}`
	}
	if s.refuseRefunds {
		return 402, `{"error":{"code":"insufficient_funds","message":"Your balance is too low for this refund."}}`
	}
	if body, ok := s.refundKeys[key+"|"+idem]; ok {
		return 200, body
	}
	intent := form.Get("payment_intent")
	for _, session := range s.sessions {
		if session.intent != intent || session.key != key || intent == "" {
			continue
		}
		amount, _ := strconv.ParseInt(form.Get("amount"), 10, 64)
		if amount == 0 {
			amount = session.amount - s.refunds[intent]
		}
		if amount <= 0 || s.refunds[intent]+amount > session.amount {
			return 400, `{"error":{"code":"charge_already_refunded","message":"Charge has already been refunded."}}`
		}
		s.refunds[intent] += amount
		body := fmt.Sprintf(`{"id":"re_%04dFakeRefund","amount":%d,"currency":%q,"status":"succeeded"}`,
			len(s.refundKeys)+1, amount, strings.ToLower(session.currency))
		s.refundKeys[key+"|"+idem] = body
		return 200, body
	}
	return 404, `{"error":{"code":"resource_missing","message":"No such payment_intent"}}`
}

func (s *stripeSim) change(id string, change func(*simSession)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s.sessions[id])
}

func (s *stripeSim) get(id string) simSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.sessions[id]
}

// pay is the payer finishing on Stripe's page with a card.
func (s *stripeSim) pay(id string) string {
	intent := "pi_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:24]
	s.change(id, func(x *simSession) { x.status, x.paymentStatus, x.intent = "complete", "paid", intent })
	return intent
}

func (s *stripeSim) opened() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.order)
}

// event is a message about a session as Stripe would send it now.
func (s *stripeSim) event(kind, id string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events++
	return []byte(fmt.Sprintf(`{"id":"evt_%04dFakeEvent%s","object":"event","type":%q,"data":{"object":%s}}`,
		s.events, id[len(id)-6:], kind, s.sessions[id].json()))
}

func (s *stripeSim) refundEvent(intent string, amount, refunded int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events++
	currency := "egp"
	for _, session := range s.sessions {
		if session.intent == intent {
			currency = strings.ToLower(session.currency)
			break
		}
	}
	return []byte(fmt.Sprintf(`{"id":"evt_%04dFakeRefund","object":"event","type":"charge.refunded","data":{"object":`+
		`{"id":"ch_3FakeCharge%04d","object":"charge","payment_intent":%q,"amount":%d,"amount_refunded":%d,"currency":%q}}}`,
		s.events, s.events, intent, amount, refunded, currency))
}

// payShop is a company that takes online payments.
type payShop struct {
	tenantID, company, key, secret, hook, customer string
}

type payFlow struct {
	*sharedFlow
	stripe *stripeSim
	now    time.Time
	shop   payShop
}

func newPayFlow(t *testing.T) *payFlow {
	t.Helper()
	f := &payFlow{stripe: newStripeSim()}
	f.sharedFlow = newSharedFlow(t, func(d *pluginkit.ServiceDeps) {
		d.OnlinePay = onlinepay.New(d.Config, d.DB, d.TxMgr, nil, func(context.Context) time.Time {
			if f.now.IsZero() {
				return time.Now()
			}
			return f.now
		}, onlinepay.NewStripe(f.stripe, ""))
	})
	financeservice.HandleOnlineInvoicePayments(f.deps.OnlinePay, f.books)
	financeservice.RegisterOnlinePaymentFunctions(f.registered, f.deps.OnlinePay)
	financeservice.RegisterOnlineRefundFunctions(f.registered, f.deps.OnlinePay, f.books)
	systemservice.RegisterOnlinePaymentFunctions(f.registered, f.deps)
	r := chi.NewRouter()
	f.sales.(interface{ MountShared(r chi.Router) }).MountShared(r)
	systemhttp.MountPaymentWebhooks(r, f.deps)
	f.public = r
	f.holders = []string{"00000000-0000-4000-8000-000000000c01", "00000000-0000-4000-8000-000000000c02"}
	f.shop = f.open(f.tenantID, f.company, "A")
	return f
}

func (f *payFlow) admin(s payShop) tenant.Scope {
	return tenant.Scope{TenantID: s.tenantID, CompanyID: s.company, UserID: f.maker, Role: "tenant_admin"}
}

// open seeds a company's books and connects its own Stripe account.
func (f *payFlow) open(tenantID, company, name string) payShop {
	f.t.Helper()
	s := payShop{
		tenantID: tenantID, company: company,
		key: "sk_test_51Fake" + name + "KeyForTestsOnly0000", secret: "whsec_Fake" + name + "SigningSecretForTests",
	}
	f.stripe.mu.Lock()
	f.stripe.keys[s.key] = true
	f.stripe.mu.Unlock()
	f.exec(`UPDATE companies SET currency = 'EGP' WHERE id = $1`, company)
	_, err := f.books.SeedChartOfAccounts(tenant.WithScope(f.ctx, f.admin(s)), financetypes.SeedChartOfAccountsRequest{})
	require.NoError(f.t, err)
	f.set(tenantID, company, "share_links_enabled", "true")
	code, out := f.call(f.admin(s), "saveOnlinePayments", map[string]any{"secret_key": s.key})
	require.Equal(f.t, http.StatusOK, code, out)
	account := out["account"].(map[string]any)
	require.Equal(f.t, false, account["pay_invoices"], "customers pay before the signing secret is in")
	var ok bool
	s.hook, ok = strings.CutPrefix(account["webhook_url"].(string), "https://shop.example.com/api/v1/public")
	require.True(f.t, ok, account["webhook_url"])
	code, out = f.call(f.admin(s), "saveOnlinePayments", map[string]any{"webhook_secret": s.secret, "pay_invoices": true})
	require.Equal(f.t, http.StatusOK, code, out)
	s.customer = uuid.NewString()
	f.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email, created_by_id, created_by) VALUES ($1, $2, $3, 'Ada', 'ada@example.test', $4, $4)`,
		s.customer, tenantID, company, f.maker)
	return s
}

func (f *payFlow) bill(s payShop, status string) string {
	id := uuid.NewString()
	f.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at, created_by_id, created_by)
		VALUES ($1, $2, $3, $4, $5, 'sales', $6, $7::jsonb, 100, 14, 114, 0, 114, 'EGP', now(), now(), $8, $8)`,
		id, s.tenantID, s.company, s.customer, "INV-"+id[:4], status, teaLine, f.maker)
	return id
}

// patron gives the shop another customer for the invoices that follow.
func (f *payFlow) patron() {
	f.t.Helper()
	f.shop.customer = uuid.NewString()
	f.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, created_by_id, created_by) VALUES ($1, $2, $3, 'Ada', $4, $4)`,
		f.shop.customer, f.shop.tenantID, f.shop.company, f.maker)
}

func (f *payFlow) linkOf(s payShop, invoice string) string {
	f.t.Helper()
	code, out := f.call(f.admin(s), "createDocumentLink", map[string]any{"document": "invoice", "id": invoice})
	require.Equal(f.t, http.StatusOK, code, out)
	token, ok := strings.CutPrefix(out["url"].(string), "https://shop.example.com/erp/shared#")
	require.True(f.t, ok, out["url"])
	return token
}

// start presses Pay now and returns the session the payer is sent to.
func (f *payFlow) start(token string) string {
	f.t.Helper()
	code, out, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
	require.Equal(f.t, http.StatusOK, code, raw)
	id, ok := strings.CutPrefix(out["url"].(string), "https://checkout.stripe.com/c/pay/")
	require.True(f.t, ok, raw)
	return id
}

func (f *payFlow) online(token string) map[string]any {
	f.t.Helper()
	code, page, raw := f.view(token)
	require.Equal(f.t, http.StatusOK, code, raw)
	state, _ := page["online"].(map[string]any)
	return state
}

func stripeSigned(payload []byte, secret string, at time.Time) string {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "." + string(payload)))
	return "t=" + stamp + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// deliver posts a message to a company's webhook address, signed with secret.
func (f *payFlow) deliver(hook, secret string, payload []byte) int {
	f.t.Helper()
	req := httptest.NewRequest(http.MethodPost, hook, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", stripeSigned(payload, secret, time.Now()))
	req.RemoteAddr = "54.187.174.169:443"
	rec := httptest.NewRecorder()
	f.public.ServeHTTP(rec, req)
	return rec.Code
}

type invoiceBooks struct {
	status   string
	paid     float64
	due      float64
	payments int
	journals int
}

func (f *payFlow) booksOf(s payShop, invoice string) invoiceBooks {
	f.t.Helper()
	var out invoiceBooks
	require.NoError(f.t, f.owner.QueryRow(f.ctx, `SELECT i.status, i.amount_paid::float8, i.balance_due::float8,
			(SELECT count(*) FROM payments p WHERE p.company_id = i.company_id AND p.deleted_at IS NULL),
			(SELECT count(*) FROM journals j WHERE j.company_id = i.company_id AND j.reference_type = 'payment')
		FROM invoices i WHERE i.id = $1 AND i.company_id = $2`, invoice, s.company).Scan(&out.status, &out.paid, &out.due, &out.payments, &out.journals))
	return out
}

// ledger is debit less credit per kind of account, over all the company's lines.
func (f *payFlow) ledger(s payShop) map[string]float64 {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT a.account_subtype, SUM(l.debit - l.credit)::float8, SUM(l.debit)::float8, SUM(l.credit)::float8
		FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id WHERE l.company_id = $1 GROUP BY 1`, s.company)
	require.NoError(f.t, err)
	defer rows.Close()
	out := map[string]float64{}
	var debits, credits float64
	for rows.Next() {
		var kind string
		var net, debit, credit float64
		require.NoError(f.t, rows.Scan(&kind, &net, &debit, &credit))
		out[kind] = net
		debits, credits = debits+debit, credits+credit
	}
	require.NoError(f.t, rows.Err())
	require.InDelta(f.t, debits, credits, 1e-9, "the journals do not balance")
	return out
}

type attemptRow struct {
	status, reason, note, payment, intent string
	refunded                              int64
}

func (f *payFlow) attempts(s payShop, invoice string) []attemptRow {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT status, review_reason, review_note, COALESCE(payment_id, ''), COALESCE(provider_payment_id, ''), refunded_minor
		FROM online_payment_attempts WHERE company_id = $1 AND reference_id = $2 ORDER BY created_at, id`, s.company, invoice)
	require.NoError(f.t, err)
	defer rows.Close()
	var out []attemptRow
	for rows.Next() {
		var a attemptRow
		require.NoError(f.t, rows.Scan(&a.status, &a.reason, &a.note, &a.payment, &a.intent, &a.refunded))
		out = append(out, a)
	}
	require.NoError(f.t, rows.Err())
	return out
}

func (f *payFlow) notices(s payShop) int {
	f.t.Helper()
	var n int
	require.NoError(f.t, f.owner.QueryRow(f.ctx, `SELECT count(*) FROM notifications WHERE company_id = $1 AND type = 'online_payment'`, s.company).Scan(&n))
	return n
}

// byHand records money for an invoice as the company's staff would.
func (f *payFlow) byHand(s payShop, invoice string, amount float64) {
	f.t.Helper()
	_, err := f.books.Payments().Create(tenant.WithScope(f.ctx, f.admin(s)), map[string]any{
		"payment_type": "receipt", "reference_type": "invoice", "reference_id": invoice, "customer_id": s.customer,
		"amount": amount, "currency": "EGP", "status": "completed", "payment_method": "cash", "paid_at": time.Now(),
	})
	require.NoError(f.t, err)
}

// The whole way: the company connects its account, the customer opens the
// link, presses Pay now twice, pays on Stripe's page, and Stripe's message
// settles the invoice once, however often it arrives.
func TestOnlinePayment_PaysTheInvoiceBehindALink(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)

	state := f.online(token)
	require.Equal(t, map[string]any{"state": "ready", "amount": "EGP 114.00"}, state)

	session := f.start(token)
	require.Equal(t, session, f.start(token), "a second click opened a second page")
	require.Equal(t, 1, f.stripe.opened())
	opened := f.stripe.get(session)
	require.Equal(t, []any{int64(11400), "EGP", "Invoice INV-" + invoice[:4]}, []any{opened.amount, opened.currency, opened.name})
	require.Equal(t, "https://shop.example.com/erp/shared?pay=done", opened.success)
	require.Equal(t, "https://shop.example.com/erp/shared?pay=back", opened.cancel)
	require.NotContains(t, opened.success+opened.cancel+opened.reference+opened.name, token, "the link's secret left for the provider")
	require.Equal(t, "sent", f.booksOf(f.shop, invoice).status, "an opened page counted as money")

	intent := f.stripe.pay(session)
	paid := f.stripe.event("checkout.session.completed", session)
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, paid))

	require.Equal(t, invoiceBooks{status: "paid", paid: 114, due: 0, payments: 1, journals: 1}, f.booksOf(f.shop, invoice))
	ledger := f.ledger(f.shop)
	require.InDelta(t, 114, ledger["card_clearing"], 1e-9, "%v", ledger)
	require.InDelta(t, 0, ledger["accounts_receivable"], 1e-9, "the customer still owes: %v", ledger)
	tries := f.attempts(f.shop, invoice)
	require.Len(t, tries, 1)
	require.Equal(t, []any{"paid", "", intent}, []any{tries[0].status, tries[0].reason, tries[0].intent})
	require.Equal(t, "card|"+intent+"|114", f.text(`SELECT payment_method || '|' || reference_number || '|' || amount::float8 FROM payments WHERE id = $1`, tries[0].payment))
	require.Zero(t, f.notices(f.shop), "a payment that went where it belongs needs nobody")

	// The same message again, another message about the same payment, and the
	// payer's own return change nothing.
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, paid))
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.async_payment_succeeded", session)))
	code, page, raw := f.visit("41.0.0.9", "/shared-documents/paid", map[string]any{"token": token})
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "paid", page["online"].(map[string]any)["state"])
	require.Equal(t, invoiceBooks{status: "paid", paid: 114, due: 0, payments: 1, journals: 1}, f.booksOf(f.shop, invoice))
	require.Len(t, f.attempts(f.shop, invoice), 1)

	code, _, raw = f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
	require.Equal(t, http.StatusConflict, code, raw)
	require.Equal(t, 1, f.stripe.opened(), "a paid invoice opened a page")

	// The staff see it on the invoice, with the way to the payment at Stripe.
	code, out := f.call(f.admin(f.shop), "getOnlinePaymentAttempts", map[string]any{"invoice_id": invoice})
	require.Equal(t, http.StatusOK, code, out)
	seen := records(out["payments"])
	require.Len(t, seen, 1)
	require.Equal(t, []any{"paid", "114", "EGP", "https://dashboard.stripe.com/test/payments/" + intent},
		[]any{seen[0]["status"], seen[0]["amount"], seen[0]["currency"], seen[0]["provider_url"]})
}

// Part of the invoice was paid by hand: online pays the rest and no more.
func TestOnlinePayment_PaysOnlyWhatIsLeft(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)
	f.byHand(f.shop, invoice, 40)
	require.Equal(t, map[string]any{"state": "ready", "amount": "EGP 74.00", "partly": true}, f.online(token))

	session := f.start(token)
	require.Equal(t, int64(7400), f.stripe.get(session).amount)
	f.stripe.pay(session)
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
	require.Equal(t, invoiceBooks{status: "paid", paid: 114, due: 0, payments: 2, journals: 2}, f.booksOf(f.shop, invoice))
	ledger := f.ledger(f.shop)
	require.InDelta(t, 74, ledger["card_clearing"], 1e-9, "%v", ledger)
	require.InDelta(t, 0, ledger["accounts_receivable"], 1e-9, "the customer still owes: %v", ledger)
}

// The amount due changes between two clicks: the page for the old amount is
// closed at the provider before one for the new amount opens.
func TestOnlinePayment_AnotherAmountClosesTheOldPage(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)
	first := f.start(token)
	f.byHand(f.shop, invoice, 14)
	second := f.start(token)
	require.NotEqual(t, first, second)
	require.Equal(t, "expired", f.stripe.get(first).status)
	require.Equal(t, int64(10000), f.stripe.get(second).amount)
	tries := f.attempts(f.shop, invoice)
	require.Equal(t, []string{"expired", "created"}, []string{tries[0].status, tries[1].status})

	// The old page was paid in the moment before it could be closed: the money
	// is recorded, and no second page opens for an invoice that is settled.
	other := f.bill(f.shop, "sent")
	otherToken := f.linkOf(f.shop, other)
	stale := f.start(otherToken)
	f.byHand(f.shop, other, 14)
	f.stripe.pay(stale)
	code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": otherToken})
	require.Equal(t, http.StatusConflict, code, raw)
	require.Equal(t, 3, f.stripe.opened())
	require.Equal(t, "paid", f.booksOf(f.shop, other).status)
	got := f.attempts(f.shop, other)
	require.Len(t, got, 1)
	require.Equal(t, []string{"paid", onlinepay.ReviewOverpaid}, []string{got[0].status, got[0].reason})
}

// A message is believed only under the signing secret of the company whose
// address it came to, and settles only what that company's own account opened.
func TestOnlinePayment_AnotherCompanysSecretSettlesNothing(t *testing.T) {
	f := newPayFlow(t)
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, otherCompany, "Delta", "Delta")
	other := f.open(otherTenant, otherCompany, "B")
	require.NotEqual(t, f.shop.hook, other.hook)

	invoice := f.bill(f.shop, "sent")
	session := f.start(f.linkOf(f.shop, invoice))
	f.stripe.pay(session)
	paid := f.stripe.event("checkout.session.completed", session)
	unpaid := invoiceBooks{status: "sent", paid: 0, due: 114}

	require.Equal(t, http.StatusBadRequest, f.deliver(f.shop.hook, other.secret, paid), "the other company's secret was believed")
	require.Equal(t, unpaid, f.booksOf(f.shop, invoice))
	// The other company signs a message about this company's session and sends
	// it to its own address: it is read, and finds nothing of its own.
	require.Equal(t, http.StatusOK, f.deliver(other.hook, other.secret, paid))
	require.Equal(t, unpaid, f.booksOf(f.shop, invoice))
	require.Zero(t, f.booksOf(other, f.bill(other, "sent")).payments)
	require.Equal(t, http.StatusBadRequest, f.deliver(other.hook, f.shop.secret, paid))
	require.Equal(t, http.StatusNotFound, f.deliver("/payment-webhooks/stripe/"+strings.Repeat("x", 32), f.shop.secret, paid))
	require.Equal(t, http.StatusNotFound, f.deliver(strings.Replace(f.shop.hook, "/stripe/", "/other/", 1), f.shop.secret, paid))
	require.Equal(t, "created", f.attempts(f.shop, invoice)[0].status)

	// A stale and an unsigned message.
	req := httptest.NewRequest(http.MethodPost, f.shop.hook, bytes.NewReader(paid))
	req.Header.Set("Stripe-Signature", stripeSigned(paid, f.shop.secret, time.Now().Add(-time.Hour)))
	rec := httptest.NewRecorder()
	f.public.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	rec = httptest.NewRecorder()
	f.public.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, f.shop.hook, bytes.NewReader(paid)))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, unpaid, f.booksOf(f.shop, invoice))

	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, paid))
	require.Equal(t, "paid", f.booksOf(f.shop, invoice).status)

	// Neither company reads the other's payments.
	code, out := f.call(f.admin(other), "getOnlinePaymentAttempts", map[string]any{"invoice_id": invoice})
	require.Equal(t, http.StatusOK, code, out)
	require.Empty(t, records(out["payments"]))
	code, out = f.call(f.admin(other), "markOnlinePaymentReviewed", map[string]any{"id": f.text(`SELECT id FROM online_payment_attempts WHERE reference_id = $1`, invoice)})
	require.Equal(t, http.StatusNotFound, code, out)
}

// The money was taken and the invoice cannot take it any more. It is never
// lost and never posted twice.
func TestOnlinePayment_WhenTheLedgerRefuses(t *testing.T) {
	f := newPayFlow(t)
	// Each case has a customer of its own: money held for one customer pays
	// that customer's next invoice, as the ledger does with any credit.
	begin := func() (invoice, session string) {
		f.patron()
		invoice = f.bill(f.shop, "sent")
		return invoice, f.start(f.linkOf(f.shop, invoice))
	}
	settle := func(session string) {
		f.stripe.pay(session)
		paid := f.stripe.event("checkout.session.completed", session)
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, paid))
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, paid), "a replay")
	}

	t.Run("paid by hand meanwhile: held on the customer's account", func(t *testing.T) {
		invoice, session := begin()
		f.byHand(f.shop, invoice, 114)
		before, told := f.booksOf(f.shop, invoice), f.notices(f.shop)
		settle(session)
		after := f.booksOf(f.shop, invoice)
		require.Equal(t, []any{"paid", 114.0, 0.0}, []any{after.status, after.paid, after.due}, "the invoice was paid twice")
		require.Equal(t, before.payments+1, after.payments)
		require.Equal(t, before.journals+1, after.journals)
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []string{"needs_review", onlinepay.ReviewHeld}, []string{got.status, got.reason})
		require.Contains(t, got.note, "The customer paid EGP 114 online for invoice INV-")
		require.Contains(t, got.note, "does not accept payments")
		require.Equal(t, "receipt||"+f.shop.customer+"|card", f.text(
			`SELECT payment_type || '|' || COALESCE(reference_id, '') || '|' || customer_id || '|' || payment_method FROM payments WHERE id = $1`, got.payment))
		require.Equal(t, told+len(f.holders), f.notices(f.shop))
		// The payer is told their money arrived, though the invoice was paid without it.
		require.Equal(t, "received", f.online(f.linkOf(f.shop, invoice))["state"])
	})

	t.Run("partly paid by hand meanwhile: the invoice is settled and the rest is a credit", func(t *testing.T) {
		invoice, session := begin()
		f.byHand(f.shop, invoice, 40)
		told := f.notices(f.shop)
		settle(session)
		after := f.booksOf(f.shop, invoice)
		require.Equal(t, []any{"paid", 114.0, 0.0}, []any{after.status, after.paid, after.due})
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []string{"paid", onlinepay.ReviewOverpaid}, []string{got.status, got.reason})
		require.Contains(t, got.note, "only 74.00 was still due")
		require.Equal(t, "114", f.text(`SELECT amount::float8::text FROM payments WHERE id = $1`, got.payment))
		require.Equal(t, told+len(f.holders), f.notices(f.shop))
	})

	t.Run("voided meanwhile: held on the customer's account", func(t *testing.T) {
		invoice, session := begin()
		f.exec(`UPDATE invoices SET status = 'voided' WHERE id = $1`, invoice)
		settle(session)
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []string{"needs_review", onlinepay.ReviewHeld}, []string{got.status, got.reason})
		require.NotEmpty(t, got.payment)
		require.Equal(t, "voided", f.booksOf(f.shop, invoice).status)
	})

	t.Run("another amount than was asked: nothing is posted", func(t *testing.T) {
		invoice, session := begin()
		before := f.booksOf(f.shop, invoice)
		f.stripe.change(session, func(x *simSession) { x.amount = 1140 })
		settle(session)
		after := f.booksOf(f.shop, invoice)
		require.Equal(t, before, after)
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []string{"needs_review", onlinepay.ReviewAmountMismatch, ""}, []string{got.status, got.reason, got.payment})
		require.Contains(t, got.note, "Stripe took EGP 11.4 where EGP 114 was asked for")
	})

	t.Run("the period is locked: the money is flagged and not posted", func(t *testing.T) {
		invoice, session := begin()
		before, told := f.booksOf(f.shop, invoice), f.notices(f.shop)
		period := uuid.NewString()
		f.exec(`INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status) VALUES ($1, $2, $3, 'Now', $4, $5, 'locked')`,
			period, f.shop.tenantID, f.shop.company, time.Now().UTC().AddDate(0, 0, -5).Format(time.DateOnly), time.Now().UTC().AddDate(0, 0, 5).Format(time.DateOnly))
		settle(session)
		f.exec(`DELETE FROM fiscal_periods WHERE id = $1`, period)
		require.Equal(t, before, f.booksOf(f.shop, invoice))
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []string{"needs_review", onlinepay.ReviewNotRecorded, ""}, []string{got.status, got.reason, got.payment})
		require.Contains(t, got.note, "Stripe took EGP 114 and it is not in your books.")
		require.Contains(t, got.note, "Record this payment by hand, or refund it in Stripe.")
		require.Equal(t, told+len(f.holders), f.notices(f.shop))

		// The customer is not asked to pay again while their money waits.
		token := f.linkOf(f.shop, invoice)
		require.Equal(t, "received", f.online(token)["state"])
		code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
		require.Equal(t, http.StatusConflict, code, raw)

		// The staff find it in the list and close it once they dealt with it.
		code, out := f.call(f.admin(f.shop), "getOnlinePaymentAttempts", map[string]any{"needs_review": true})
		require.Equal(t, http.StatusOK, code, out)
		var id string
		for _, p := range records(out["payments"]) {
			if p["reference_id"] == invoice {
				id = p["id"].(string)
			}
		}
		require.NotEmpty(t, id, out)
		f.byHand(f.shop, invoice, 114)
		code, out = f.call(f.admin(f.shop), "markOnlinePaymentReviewed", map[string]any{"id": id})
		require.Equal(t, http.StatusOK, code, out)
		require.NotNil(t, out["payment"].(map[string]any)["reviewed_at"])
		code, out = f.call(f.admin(f.shop), "getOnlinePaymentAttempts", map[string]any{"needs_review": true})
		require.Equal(t, http.StatusOK, code, out)
		for _, p := range records(out["payments"]) {
			require.NotEqual(t, invoice, p["reference_id"])
		}
	})

	ledger := f.ledger(f.shop)
	require.InDelta(t, 114.0*3, ledger["card_clearing"], 1e-9, "three payments reached the books, once each: %v", ledger)
}

// Every message Stripe sends about a page: left unpaid, paid later by a slow
// method, failed, and refunded.
func TestOnlinePayment_EachWebhookEvent(t *testing.T) {
	f := newPayFlow(t)

	t.Run("expired", func(t *testing.T) {
		invoice := f.bill(f.shop, "sent")
		token := f.linkOf(f.shop, invoice)
		session := f.start(token)
		f.stripe.change(session, func(x *simSession) { x.status = "expired" })
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.expired", session)))
		require.Equal(t, "expired", f.attempts(f.shop, invoice)[0].status)
		require.Equal(t, map[string]any{"state": "ready", "amount": "EGP 114.00", "last": "expired"}, f.online(token))
		require.NotEqual(t, session, f.start(token))
		require.Equal(t, "sent", f.booksOf(f.shop, invoice).status)
	})

	t.Run("a slow method: processing, then paid", func(t *testing.T) {
		invoice := f.bill(f.shop, "sent")
		token := f.linkOf(f.shop, invoice)
		session := f.start(token)
		f.stripe.change(session, func(x *simSession) {
			x.status, x.paymentStatus, x.intent = "complete", "unpaid", "pi_3SlowMethodIntent0001"
		})
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
		require.Equal(t, "processing", f.attempts(f.shop, invoice)[0].status)
		require.Equal(t, "sent", f.booksOf(f.shop, invoice).status, "money on its way counted as money")
		require.Equal(t, map[string]any{"state": "processing"}, f.online(token))
		code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
		require.Equal(t, http.StatusConflict, code, raw)

		f.stripe.change(session, func(x *simSession) { x.paymentStatus = "paid" })
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.async_payment_succeeded", session)))
		require.Equal(t, "paid", f.booksOf(f.shop, invoice).status)
		require.Equal(t, "paid", f.attempts(f.shop, invoice)[0].status)
	})

	t.Run("a slow method that fails", func(t *testing.T) {
		invoice := f.bill(f.shop, "sent")
		token := f.linkOf(f.shop, invoice)
		session := f.start(token)
		f.stripe.change(session, func(x *simSession) {
			x.status, x.paymentStatus, x.intent = "complete", "unpaid", "pi_3SlowMethodIntent0002"
		})
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.async_payment_failed", session)))
		require.Equal(t, "failed", f.attempts(f.shop, invoice)[0].status)
		require.Equal(t, "sent", f.booksOf(f.shop, invoice).status)
		require.Equal(t, map[string]any{"state": "ready", "amount": "EGP 114.00", "last": "failed"}, f.online(token))
	})

	t.Run("refunded at Stripe: flagged, the books are left alone", func(t *testing.T) {
		invoice := f.bill(f.shop, "sent")
		session := f.start(f.linkOf(f.shop, invoice))
		intent := f.stripe.pay(session)
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
		paid, told := f.booksOf(f.shop, invoice), f.notices(f.shop)

		part := f.stripe.refundEvent(intent, 11400, 4000)
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, part))
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, part))
		got := f.attempts(f.shop, invoice)[0]
		require.Equal(t, []any{"paid", onlinepay.ReviewRefunded, int64(4000)}, []any{got.status, got.reason, got.refunded})
		require.Contains(t, got.note, "Stripe gave back EGP 40 of this payment. Your books were not changed")
		require.Equal(t, told+len(f.holders), f.notices(f.shop))

		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.refundEvent(intent, 11400, 11400)))
		got = f.attempts(f.shop, invoice)[0]
		require.Equal(t, []any{"refunded", onlinepay.ReviewRefunded, int64(11400)}, []any{got.status, got.reason, got.refunded})
		// An older message that arrives late takes nothing back.
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.refundEvent(intent, 11400, 4000)))
		require.Equal(t, int64(11400), f.attempts(f.shop, invoice)[0].refunded)
		require.Equal(t, paid, f.booksOf(f.shop, invoice))
	})

	t.Run("unrelated refund with no pending checkout", func(t *testing.T) {
		other := newPayFlow(t)
		event := other.stripe.refundEvent("pi_3SomebodyElsesIntent01", 500, 500)
		require.Equal(t, http.StatusOK, other.deliver(other.shop.hook, other.shop.secret, event))
	})

	t.Run("refund before checkout completion is retried", func(t *testing.T) {
		invoice := f.bill(f.shop, "sent")
		session := f.start(f.linkOf(f.shop, invoice))
		intent := f.stripe.pay(session)
		event := f.stripe.refundEvent(intent, 11400, 11400)
		require.Equal(t, http.StatusInternalServerError, f.deliver(f.shop.hook, f.shop.secret, event))
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, event))
		require.Equal(t, int64(11400), f.attempts(f.shop, invoice)[0].refunded)
	})

	t.Run("a message about something else", func(t *testing.T) {
		other := []byte(`{"id":"evt_9999FakeOther","object":"event","type":"customer.created","data":{"object":{"id":"cus_1"}}}`)
		require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, other))
		require.NotEmpty(t, f.text(`SELECT webhook_seen_at::text FROM online_payment_accounts WHERE company_id = $1`, f.shop.company))
	})
}

// Stripe's message never comes: the payer's return asks Stripe and settles the
// invoice. A message that comes after all changes nothing.
func TestOnlinePayment_TheReturnSettlesWithoutAWebhook(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)
	session := f.start(token)

	// Back without paying: nothing is believed from the return itself.
	code, page, raw := f.visit("41.0.0.9", "/shared-documents/paid", map[string]any{"token": token})
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "ready", page["online"].(map[string]any)["state"])
	require.Equal(t, "sent", f.booksOf(f.shop, invoice).status)

	f.stripe.pay(session)
	code, page, raw = f.visit("41.0.0.9", "/shared-documents/paid", map[string]any{"token": token})
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "paid", page["online"].(map[string]any)["state"])
	require.Equal(t, invoiceBooks{status: "paid", paid: 114, due: 0, payments: 1, journals: 1}, f.booksOf(f.shop, invoice))
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
	require.Equal(t, invoiceBooks{status: "paid", paid: 114, due: 0, payments: 1, journals: 1}, f.booksOf(f.shop, invoice))

	// Stripe is down when the payer returns: the page still opens.
	later := f.bill(f.shop, "sent")
	laterToken := f.linkOf(f.shop, later)
	f.start(laterToken)
	f.stripe.down = true
	code, page, raw = f.visit("41.0.0.9", "/shared-documents/paid", map[string]any{"token": laterToken})
	f.stripe.down = false
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "ready", page["online"].(map[string]any)["state"])
}

// Which invoices offer the button, and what the company's switches do.
func TestOnlinePayment_OnlyWhenItCanBePaid(t *testing.T) {
	f := newPayFlow(t)
	f.set(f.shop.tenantID, f.shop.company, "payment_instructions", `"Bank of Nile\nIBAN EG12 0000"`)
	refused := func(token string) {
		t.Helper()
		code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
		require.Equal(t, http.StatusConflict, code, raw)
	}

	note := uuid.NewString()
	f.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at, created_by_id, created_by)
		VALUES ($1, $2, $3, $4, 'CN-1', 'credit_note', 'sent', $5::jsonb, 100, 14, 114, 0, 114, 'EGP', now(), now(), $6, $6)`,
		note, f.shop.tenantID, f.shop.company, f.shop.customer, teaLine, f.maker)
	noteToken := f.linkOf(f.shop, note)
	require.Nil(t, f.online(noteToken), "a credit note can be paid")
	refused(noteToken)

	settled := f.bill(f.shop, "sent")
	f.exec(`UPDATE invoices SET status = 'paid', amount_paid = 114, balance_due = 0 WHERE id = $1`, settled)
	settledToken := f.linkOf(f.shop, settled)
	require.Nil(t, f.online(settledToken))
	refused(settledToken)

	f.patron()
	odd := f.bill(f.shop, "sent")
	f.exec(`UPDATE invoices SET total = 114.005, balance_due = 114.005 WHERE id = $1`, odd)
	require.Nil(t, f.online(f.linkOf(f.shop, odd)), "an amount the provider cannot charge exactly was offered")

	f.patron()
	statement := func() string {
		code, out := f.call(f.admin(f.shop), "createDocumentLink", map[string]any{"document": "statement", "id": f.shop.customer})
		require.Equal(t, http.StatusOK, code, out)
		return strings.TrimPrefix(out["url"].(string), "https://shop.example.com/erp/shared#")
	}()
	refused(statement)
	code, _, raw := f.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": strings.Repeat("a", 43)})
	require.Equal(t, http.StatusNotFound, code, raw)

	f.patron()
	invoice := f.bill(f.shop, "overdue")
	token := f.linkOf(f.shop, invoice)
	code, page, raw := f.view(token)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "ready", page["online"].(map[string]any)["state"])
	require.Equal(t, "Bank of Nile\nIBAN EG12 0000", page["pay"].(map[string]any)["instructions"], "the company's own words stay beside the button")
	session := f.start(token)

	// Switched off: the button goes, the company's words stay, and the page
	// that is open can still be paid and is still recorded.
	code, out := f.call(f.admin(f.shop), "saveOnlinePayments", map[string]any{"pay_invoices": false})
	require.Equal(t, http.StatusOK, code, out)
	code, page, raw = f.view(token)
	require.Equal(t, http.StatusOK, code, raw)
	require.Nil(t, page["online"])
	require.NotNil(t, page["pay"])
	refused(token)
	f.stripe.pay(session)
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
	require.Equal(t, "paid", f.booksOf(f.shop, invoice).status)

	// Only who sets the company up connects the account, and nobody reads a
	// secret back.
	code, out = f.call(f.scope("rep-1", "sales_rep"), "getOnlinePayments", nil)
	require.Equal(t, http.StatusForbidden, code, out)
	code, out = f.call(f.scope("rep-1", "sales_rep"), "saveOnlinePayments", map[string]any{"pay_invoices": true})
	require.Equal(t, http.StatusForbidden, code, out)
	code, out = f.call(f.admin(f.shop), "getOnlinePayments", nil)
	require.Equal(t, http.StatusOK, code, out)
	shown, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(shown), f.shop.key)
	require.NotContains(t, string(shown), f.shop.secret)
	account := out["account"].(map[string]any)
	require.Equal(t, []any{"stripe", "Stripe", "0000", false, true}, []any{account["provider"], account["provider_title"], account["key_hint"], account["live"], account["webhook_secret_set"]})
	require.Len(t, account["webhook_events"], 7)
	stored := f.text(`SELECT secret_key_sealed || webhook_secret_sealed FROM online_payment_accounts WHERE company_id = $1`, f.shop.company)
	require.NotContains(t, stored, f.shop.key)
	require.NotContains(t, stored, "whsec_")
}

func TestOnlinePayment_ConnectingAndRemovingTheAccount(t *testing.T) {
	f := newPayFlow(t)
	admin := f.admin(f.shop)
	save := func(change map[string]any) (int, map[string]any) { return f.call(admin, "saveOnlinePayments", change) }

	for name, change := range map[string]map[string]any{
		"a publishable key":    {"secret_key": "pk_test_" + strings.Repeat("1", 20) + "0000"},
		"a key Stripe refuses": {"secret_key": "sk_test_" + strings.Repeat("2", 20) + "0000"},
		"a wrong secret":       {"webhook_secret": f.shop.key},
		"another provider":     {"provider": "paypal", "secret_key": f.shop.key},
	} {
		code, out := save(change)
		require.Equal(t, http.StatusUnprocessableEntity, code, "%s: %v", name, out)
	}
	f.stripe.down = true
	code, out := save(map[string]any{"secret_key": f.shop.key})
	f.stripe.down = false
	require.Equal(t, http.StatusServiceUnavailable, code, out)
	code, out = f.call(admin, "getOnlinePayments", nil)
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, true, out["account"].(map[string]any)["pay_invoices"], "a refused change switched payments off")

	// A live key in place of the test key: the signing secret belongs to the
	// other mode and has to be pasted again before customers pay.
	live := "sk_live_" + strings.Repeat("2", 20)
	f.stripe.keys[live] = true
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)
	session := f.start(token)
	code, out = save(map[string]any{"secret_key": live})
	require.Equal(t, http.StatusOK, code, out)
	account := out["account"].(map[string]any)
	require.Equal(t, []any{true, false, false}, []any{account["live"], account["webhook_secret_set"], account["pay_invoices"]})
	require.Equal(t, "expired", f.stripe.get(session).status, "a page opened with the old key stayed open")
	require.Equal(t, "expired", f.attempts(f.shop, invoice)[0].status)
	require.Nil(t, f.online(token))
	code, out = save(map[string]any{"pay_invoices": true})
	require.Equal(t, http.StatusUnprocessableEntity, code, out)
	code, out = save(map[string]any{"webhook_secret": f.shop.secret, "pay_invoices": true})
	require.Equal(t, http.StatusOK, code, out)

	// Removing closes what is open; while Stripe cannot be asked, it waits.
	session = f.start(token)
	f.stripe.down = true
	code, out = f.call(admin, "removeOnlinePayments", nil)
	f.stripe.down = false
	require.Equal(t, http.StatusConflict, code, out)
	code, out = f.call(admin, "removeOnlinePayments", nil)
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, "expired", f.stripe.get(session).status)
	require.Equal(t, "0", f.text(`SELECT count(*)::text FROM online_payment_accounts WHERE company_id = $1`, f.shop.company))
	require.Nil(t, f.online(token))
	require.Equal(t, http.StatusNotFound, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.expired", session)))
	require.Equal(t, "sent", f.booksOf(f.shop, invoice).status)
}

func TestOnlinePayment_RefundsPaidInvoiceFromERP(t *testing.T) {
	f := newPayFlow(t)
	invoice := f.bill(f.shop, "sent")
	token := f.linkOf(f.shop, invoice)
	session := f.start(token)
	f.stripe.pay(session)
	require.Equal(t, http.StatusOK, f.deliver(f.shop.hook, f.shop.secret, f.stripe.event("checkout.session.completed", session)))
	require.InDelta(t, 114, f.ledger(f.shop)["card_clearing"], 1e-9)

	// Partial refund (40 EGP) through the ERP function must pass payment hooks,
	// create a numbered customer_refund payment, and post a balanced journal.
	code, out := f.call(f.admin(f.shop), "refundOnlineInvoicePayment", map[string]any{
		"invoice_id": invoice, "amount": 40, "reason": "Damaged box",
	})
	require.Equal(t, http.StatusOK, code, out)
	pid := out["payment_id"].(string)
	refID := out["provider_refund_id"].(string)
	require.NotEmpty(t, pid)
	require.NotEmpty(t, refID)
	require.Equal(t, "customer_refund|completed|card|"+refID+"|40",
		f.text(`SELECT payment_type || '|' || status || '|' || payment_method || '|' || reference_number || '|' || amount::float8 FROM payments WHERE id = $1`, pid))
	require.NotEmpty(t, f.text(`SELECT COALESCE(payment_number, '') FROM payments WHERE id = $1`, pid))
	require.Equal(t, "posted|40|40",
		f.text(`SELECT status || '|' || total_debit::float8 || '|' || total_credit::float8 FROM journals WHERE reference_type = 'payment' AND reference_id = $1`, pid))
	ledger := f.ledger(f.shop)
	require.InDelta(t, 74, ledger["card_clearing"], 1e-9, "%v", ledger)
	require.InDelta(t, 40, ledger["accounts_receivable"], 1e-9, "%v", ledger)

	// Over-refund is refused cleanly.
	code, out = f.call(f.admin(f.shop), "refundOnlineInvoicePayment", map[string]any{
		"invoice_id": invoice, "amount": 100, "reason": "Too much",
	})
	require.Equal(t, http.StatusUnprocessableEntity, code, out)

	// Refund remaining 74 EGP to clear card_clearing back to zero.
	code, out = f.call(f.admin(f.shop), "refundOnlineInvoicePayment", map[string]any{
		"invoice_id": invoice, "amount": 74, "reason": "Full return",
	})
	require.Equal(t, http.StatusOK, code, out)
	ledger = f.ledger(f.shop)
	require.InDelta(t, 0, ledger["card_clearing"], 1e-9, "%v", ledger)
	require.InDelta(t, 114, ledger["accounts_receivable"], 1e-9, "%v", ledger)
}
