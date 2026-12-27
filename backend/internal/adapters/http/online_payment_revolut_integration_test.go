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
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type revolutOrderSim struct {
	id        string
	reference string
	amount    int64
	currency  string
	state     string
	fee       int64
}

type revolutSim struct {
	mu     sync.Mutex
	keys   map[string]bool
	orders map[string]*revolutOrderSim
	hosts  []string
}

func newRevolutSim() *revolutSim {
	return &revolutSim{keys: map[string]bool{}, orders: map[string]*revolutOrderSim{}}
}

func (s *revolutSim) Do(_ context.Context, r *http.Request) (*http.Response, error) {
	if (r.URL.Host != "sandbox-merchant.revolut.com" && r.URL.Host != "merchant.revolut.com") || r.URL.Scheme != "https" {
		return nil, fmt.Errorf("unexpected revolut host: %s", r.URL)
	}
	if r.Header.Get("Revolut-Api-Version") != onlinepay.RevolutAPIVersion {
		return jsonResponse(http.StatusBadRequest, `{"code":"bad_version","message":"missing version"}`), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hosts = append(s.hosts, r.URL.Host)
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !s.keys[key] {
		return jsonResponse(http.StatusUnauthorized, `{"code":"unauthorized","message":"bad key"}`), nil
	}
	var raw []byte
	if r.Body != nil {
		raw, _ = io.ReadAll(r.Body)
	}
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/api/orders":
		return jsonResponse(http.StatusOK, `[]`), nil
	case r.Method == http.MethodPost && path == "/api/orders":
		var req struct {
			Amount            int64  `json:"amount"`
			Currency          string `json:"currency"`
			MerchantOrderData struct {
				Reference string `json:"reference"`
			} `json:"merchant_order_data"`
		}
		_ = json.Unmarshal(raw, &req)
		id := uuid.NewString()
		ord := &revolutOrderSim{
			id:        id,
			reference: req.MerchantOrderData.Reference,
			amount:    req.Amount,
			currency:  req.Currency,
			state:     "pending",
		}
		s.orders[id] = ord
		return jsonResponse(http.StatusCreated, s.orderJSON(ord)), nil
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/orders/"):
		id := strings.TrimPrefix(path, "/api/orders/")
		ord := s.orders[id]
		if ord == nil {
			return jsonResponse(http.StatusNotFound, `{"code":"not_found","message":"no order"}`), nil
		}
		return jsonResponse(http.StatusOK, s.orderJSON(ord)), nil
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/cancel"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/orders/"), "/cancel")
		ord := s.orders[id]
		if ord == nil {
			return jsonResponse(http.StatusNotFound, `{"code":"not_found","message":"no order"}`), nil
		}
		ord.state = "cancelled"
		return jsonResponse(http.StatusOK, s.orderJSON(ord)), nil
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/refund"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/orders/"), "/refund")
		ord := s.orders[id]
		if ord == nil {
			return jsonResponse(http.StatusNotFound, `{"code":"not_found","message":"no order"}`), nil
		}
		var req struct {
			Amount   int64  `json:"amount"`
			Currency string `json:"currency"`
		}
		_ = json.Unmarshal(raw, &req)
		refID := uuid.NewString()
		return jsonResponse(http.StatusCreated, fmt.Sprintf(
			`{"id":%q,"type":"refund","state":"completed","total_amount":%d,"currency":%q}`,
			refID, req.Amount, req.Currency,
		)), nil
	}
	return jsonResponse(http.StatusNotFound, `{"code":"not_found","message":"unknown route"}`), nil
}

func (s *revolutSim) orderJSON(o *revolutOrderSim) string {
	payments := "[]"
	if o.state == "completed" {
		payments = fmt.Sprintf(`[{"id":"pay-1","state":"completed","amount":%d,"currency":%q,"fees":[{"amount":%d,"currency":%q}]}]`,
			o.amount, o.currency, o.fee, o.currency)
	}
	return fmt.Sprintf(
		`{"id":%q,"type":"payment","state":%q,"amount":%d,"currency":%q,"merchant_order_data":{"reference":%q},"checkout_url":"https://sandbox-checkout.revolut.com/payment-link/%s","payments":%s}`,
		o.id, o.state, o.amount, o.currency, o.reference, o.id, payments,
	)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func signRevolutTestWebhook(payload []byte, secret string, at time.Time) (string, string) {
	stamp := strconv.FormatInt(at.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v1."))
	mac.Write([]byte(stamp))
	mac.Write([]byte{'.'})
	mac.Write(payload)
	return stamp, "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func TestOnlinePayment_RevolutConnectPayWebhookAndRefund(t *testing.T) {
	rev := newRevolutSim()
	stripe := newStripeSim()
	now := time.Now().UTC().Truncate(time.Second)

	sf := newSharedFlow(t, func(d *pluginkit.ServiceDeps) {
		d.OnlinePay = onlinepay.New(
			d.Config, d.DB, d.TxMgr, nil,
			func(context.Context) time.Time { return now },
			onlinepay.NewStripe(stripe, ""),
			onlinepay.NewRevolut(rev, "", ""),
		)
	})
	sf.deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(sf.owner))
	financeservice.HandleOnlineInvoicePayments(sf.deps.OnlinePay, sf.books)
	financeservice.RegisterOnlinePaymentFunctions(sf.registered, sf.deps.OnlinePay, sf.books)
	financeservice.RegisterOnlineRefundFunctions(sf.registered, sf.deps.OnlinePay, sf.books)
	systemservice.RegisterOnlinePaymentFunctions(sf.registered, sf.deps)
	r := chi.NewRouter()
	sf.sales.(interface{ MountShared(r chi.Router) }).MountShared(r)
	systemhttp.MountPaymentWebhooks(r, sf.deps)
	sf.public = r

	admin := tenant.Scope{TenantID: sf.tenantID, CompanyID: sf.company, UserID: sf.maker, Role: "tenant_admin"}
	sf.exec(`UPDATE companies SET currency = 'EUR' WHERE id = $1`, sf.company)
	_, err := sf.books.SeedChartOfAccounts(tenant.WithScope(sf.ctx, admin), financetypes.SeedChartOfAccountsRequest{})
	require.NoError(t, err)
	sf.set(sf.tenantID, sf.company, "share_links_enabled", "true")

	// getOnlinePayments advertises both Stripe and Revolut.
	code, out := sf.call(admin, "getOnlinePayments", nil)
	require.Equal(t, http.StatusOK, code, out)
	providers := out["providers"].([]any)
	require.Len(t, providers, 2)
	require.Equal(t, "stripe", providers[0].(map[string]any)["name"])
	require.Equal(t, "revolut", providers[1].(map[string]any)["name"])

	// Connect Revolut sandbox key + webhook signing secret.
	revKey := "sk_sandbox_RevolutIntegrationKey0001"
	revSecret := "wsk_RevolutIntegrationWebhookSecret01"
	rev.mu.Lock()
	rev.keys[revKey] = true
	rev.mu.Unlock()

	code, out = sf.call(admin, "saveOnlinePayments", map[string]any{"provider": "revolut", "secret_key": revKey})
	require.Equal(t, http.StatusOK, code, out)
	acc := out["account"].(map[string]any)
	require.Equal(t, "revolut", acc["provider"])
	require.Equal(t, "Revolut", acc["provider_title"])
	require.Equal(t, false, acc["live"])
	hookPath, ok := strings.CutPrefix(acc["webhook_url"].(string), "https://shop.example.com/api/v1/public")
	require.True(t, ok, acc["webhook_url"])
	require.Contains(t, hookPath, "/payment-webhooks/revolut/")

	code, out = sf.call(admin, "saveOnlinePayments", map[string]any{"webhook_secret": revSecret, "pay_invoices": true})
	require.Equal(t, http.StatusOK, code, out)

	// Create customer + sent invoice + share link.
	customerID := uuid.NewString()
	sf.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email, created_by_id, created_by) VALUES ($1, $2, $3, 'Ada', 'ada@example.test', $4, $4)`,
		customerID, sf.tenantID, sf.company, sf.maker)
	invoiceID := uuid.NewString()
	sf.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at, created_by_id, created_by)
		VALUES ($1, $2, $3, $4, 'INV-REV1', 'sales', 'sent', $5::jsonb, 100, 14, 114, 0, 114, 'EUR', now(), now(), $6, $6)`,
		invoiceID, sf.tenantID, sf.company, customerID, teaLine, sf.maker)

	code, share := sf.call(admin, "createDocumentLink", map[string]any{"document": "invoice", "id": invoiceID})
	require.Equal(t, http.StatusOK, code, share)
	token, ok := strings.CutPrefix(share["url"].(string), "https://shop.example.com/erp/shared#")
	require.True(t, ok, share["url"])

	// Start hosted Revolut checkout on the shared invoice page.
	code, payOut, payRaw := sf.visit("41.0.0.9", "/shared-documents/pay", map[string]any{"token": token})
	require.Equal(t, http.StatusOK, code, payRaw)
	orderID, ok := strings.CutPrefix(payOut["url"].(string), "https://sandbox-checkout.revolut.com/payment-link/")
	require.True(t, ok, payRaw)
	require.NotEmpty(t, orderID)

	// Mark order paid in Revolut (with fee) and send signed lightweight webhook -> hydrates via GET /api/orders/{id}.
	rev.mu.Lock()
	ord := rev.orders[orderID]
	ord.state = "completed"
	ord.fee = 195
	ref := ord.reference
	rev.mu.Unlock()

	payload := []byte(fmt.Sprintf(`{"event":"ORDER_COMPLETED","order_id":%q,"merchant_order_ext_ref":%q}`, orderID, ref))
	stamp, sig := signRevolutTestWebhook(payload, revSecret, now)
	reqHook := httptest.NewRequest(http.MethodPost, hookPath, bytes.NewReader(payload))
	reqHook.Header.Set("Revolut-Request-Timestamp", stamp)
	reqHook.Header.Set("Revolut-Signature", sig)
	recHook := httptest.NewRecorder()
	sf.public.ServeHTTP(recHook, reqHook)
	require.Equal(t, http.StatusOK, recHook.Code, recHook.Body.String())

	// Invoice is paid and fee was captured on the attempt.
	require.Equal(t, "paid|114|0", sf.text(`SELECT status || '|' || amount_paid::float8 || '|' || balance_due::float8 FROM invoices WHERE id = $1`, invoiceID))
	require.Equal(t, "revolut|paid|195|EUR", sf.text(`SELECT provider || '|' || status || '|' || fee_minor || '|' || fee_currency FROM online_payment_attempts WHERE reference_id = $1`, invoiceID))
	require.NotEmpty(t, sf.text(`SELECT COALESCE(webhook_seen_at::text, '') FROM online_payment_accounts WHERE company_id = $1`, sf.company))

	// Staff credits the returned item and refunds it (50 EUR) from ERP through Revolut.
	_, err = sf.books.Invoices().Create(tenant.WithScope(sf.ctx, admin), map[string]any{
		"invoice_type": "credit_note", "status": "sent", "customer_id": customerID, "credited_invoice_id": invoiceID, "currency": "EUR",
		"items": []any{map[string]any{"description": "Returned item", "quantity": 1, "unit_price": 50, "tax_rate": 0}},
	})
	require.NoError(t, err)
	code, refOut := sf.call(admin, "refundOnlineInvoicePayment", map[string]any{
		"invoice_id": invoiceID, "amount": 50, "reason": "Returned item", "idempotency_key": "returned-item",
	})
	require.Equal(t, http.StatusOK, code, refOut)
	require.NotEmpty(t, refOut["payment_id"])
	require.NotEmpty(t, refOut["provider_refund_id"])
	require.Equal(t, "5000", sf.text(`SELECT refunded_minor::text FROM online_payment_attempts WHERE reference_id = $1`, invoiceID))

	// Switching provider to Stripe clears webhook_seen_at and webhook_secret_set.
	stripeKey := "sk_test_51FakeSwitchBackToStripe0001"
	stripe.mu.Lock()
	stripe.keys[stripeKey] = true
	stripe.mu.Unlock()
	code, swOut := sf.call(admin, "saveOnlinePayments", map[string]any{"provider": "stripe", "secret_key": stripeKey})
	require.Equal(t, http.StatusOK, code, swOut)
	swAcc := swOut["account"].(map[string]any)
	require.Equal(t, "stripe", swAcc["provider"])
	require.Equal(t, false, swAcc["webhook_secret_set"])
	require.Nil(t, swAcc["webhook_seen_at"])
}

// A key that does not say whether it is a sandbox key is kept once somebody
// says so, and then used against that Revolut.
func TestOnlinePayment_RevolutKeyThatDoesNotSayItsMode(t *testing.T) {
	rev := newRevolutSim()
	sf := newSharedFlow(t, func(d *pluginkit.ServiceDeps) {
		d.OnlinePay = onlinepay.New(d.Config, d.DB, d.TxMgr, nil, func(context.Context) time.Time { return time.Now() },
			onlinepay.NewStripe(newStripeSim(), ""), onlinepay.NewRevolut(rev, "", ""))
	})
	systemservice.RegisterOnlinePaymentFunctions(sf.registered, sf.deps)
	admin := tenant.Scope{TenantID: sf.tenantID, CompanyID: sf.company, UserID: sf.maker, Role: "tenant_admin"}
	key := "sk_" + strings.Repeat("Ab1-", 12) + "9_zZ"
	rev.keys[key] = true

	code, out := sf.call(admin, "saveOnlinePayments", map[string]any{"provider": "revolut", "secret_key": key})
	require.Equal(t, http.StatusUnprocessableEntity, code, out)
	require.Contains(t, fmt.Sprint(out), "sandbox or your live account")
	require.Empty(t, rev.hosts)

	for _, mode := range []struct {
		live bool
		host string
	}{{false, "sandbox-merchant.revolut.com"}, {true, "merchant.revolut.com"}} {
		rev.hosts = nil
		code, out = sf.call(admin, "saveOnlinePayments", map[string]any{"provider": "revolut", "secret_key": key, "live": mode.live})
		require.Equal(t, http.StatusOK, code, out)
		account := out["account"].(map[string]any)
		require.Equal(t, mode.live, account["live"])
		require.Equal(t, "9_zZ", account["key_hint"])
		for _, host := range rev.hosts {
			require.Equal(t, mode.host, host)
		}
		require.NotEmpty(t, rev.hosts)
	}
}
