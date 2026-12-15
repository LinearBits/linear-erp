package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	billinghttp "github.com/LinearBits/linear-erp/internal/modules/billing/handlers/http"
	billingsvc "github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func newTestBillingRoutes(repo types.Repository, webhookSecret string, auth plugincaps.AuthorizationPort) *billinghttp.Routes {
	if auth == nil {
		auth = authztest.DenyAll{}
	}
	return billinghttp.NewRoutes(billingsvc.NewService(repo, nil), webhookSecret, auth)
}

type allowBillingAuth struct{ authztest.DenyAll }

func (allowBillingAuth) CheckPermission(context.Context, string, string) error { return nil }

// mockBillingRepository serves the calls these tests make; any other call
// panics through the nil embedded interface.
type mockBillingRepository struct {
	types.Repository
	claimEventFunc     func(ctx context.Context, evt *types.StripeWebhookEvent) (claimed, alreadyProcessed bool, err error)
	markProcessedFunc  func(ctx context.Context, id string) error
	upsertCustomerFunc func(ctx context.Context, c *types.StripeCustomer) error
}

func (m *mockBillingRepository) GetCustomerByTenant(context.Context, string) (*types.StripeCustomer, error) {
	return nil, nil
}
func (m *mockBillingRepository) ListPlans(context.Context, bool) ([]types.Plan, error) {
	return []types.Plan{{Code: "pro", Name: "Pro", StripePriceMonthly: "price_secret", IsActive: true}}, nil
}
func (m *mockBillingRepository) TenantIDForStripeCustomer(context.Context, string) (string, error) {
	return "", nil
}
func (m *mockBillingRepository) ClaimWebhookEvent(ctx context.Context, evt *types.StripeWebhookEvent) (bool, bool, error) {
	if m.claimEventFunc != nil {
		return m.claimEventFunc(ctx, evt)
	}
	return true, false, nil
}
func (m *mockBillingRepository) MarkWebhookProcessed(ctx context.Context, stripeEventID string) error {
	if m.markProcessedFunc != nil {
		return m.markProcessedFunc(ctx, stripeEventID)
	}
	return nil
}
func (m *mockBillingRepository) UpsertCustomer(ctx context.Context, c *types.StripeCustomer) error {
	if m.upsertCustomerFunc != nil {
		return m.upsertCustomerFunc(ctx, c)
	}
	return nil
}

func tenantRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "acme.example.com"
	return req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1", Role: "tenant_admin"}))
}

func TestHandleGetCustomer_MissingCustomerReturnsEmptySuccess(t *testing.T) {
	h := newTestBillingRoutes(&mockBillingRepository{}, "", allowBillingAuth{})
	rec := httptest.NewRecorder()
	h.HandleGetCustomer(rec, tenantRequest(http.MethodGet, "/api/v1/billing/customer", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for an unprovisioned billing customer, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleListPlans_HidesStripePriceIDs(t *testing.T) {
	h := newTestBillingRoutes(&mockBillingRepository{}, "", allowBillingAuth{})
	rec := httptest.NewRecorder()
	h.HandleListPlans(rec, tenantRequest(http.MethodGet, "/api/v1/billing/plans", ""))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"pro"`) {
		t.Fatalf("plans: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "price_secret") {
		t.Fatalf("tenant plan list exposes Stripe price ids: %s", rec.Body.String())
	}
}

func TestHandleCheckout_RejectsOffSiteURLs(t *testing.T) {
	h := newTestBillingRoutes(&mockBillingRepository{}, "", allowBillingAuth{})
	for _, urls := range [][2]string{
		{"https://evil.example.net/ok", "https://acme.example.com/cancel"},
		{"https://acme.example.com/ok", "/relative"},
		{"javascript:alert(1)", "https://acme.example.com/cancel"},
	} {
		body := fmt.Sprintf(`{"plan_code":"pro","cycle":"monthly","success_url":%q,"cancel_url":%q}`, urls[0], urls[1])
		rec := httptest.NewRecorder()
		h.HandleCheckout(rec, tenantRequest(http.MethodPost, "/api/v1/billing/checkout", body))
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%v: want a validation error, got %d %s", urls, rec.Code, rec.Body.String())
		}
	}
	// Same-site URLs pass validation and reach the service, which answers 503
	// because Stripe is not configured here.
	rec := httptest.NewRecorder()
	h.HandleCheckout(rec, tenantRequest(http.MethodPost, "/api/v1/billing/checkout",
		`{"plan_code":"pro","cycle":"monthly","success_url":"https://acme.example.com/ok","cancel_url":"https://acme.example.com/no"}`))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 without Stripe, got %d %s", rec.Code, rec.Body.String())
	}
}

func computeStripeSignature(payload []byte, secret string, timestamp int64) string {
	tStr := fmt.Sprintf("%d", timestamp)
	macPayload := []byte(tStr + "." + string(payload))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(macPayload)
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("t=%s,v1=%s", tStr, sig)
}

func TestHandleStripeWebhook_ValidSignature(t *testing.T) {
	secret := "whsec_testsecret"
	now := time.Now().Unix()

	evtJSON := `{
		"id": "evt_test123",
		"type": "customer.created",
		"api_version": "2023-10-16",
		"data": {
			"object": {
				"id": "cus_test456",
				"email": "test@example.com",
				"name": "Test Customer",
				"metadata": {
					"tenant_id": "tenant_123"
				}
			}
		}
	}`
	payload := []byte(evtJSON)
	sigHeader := computeStripeSignature(payload, secret, now)

	var upsertCalled bool
	var claimCalled bool
	var markProcessedCalled bool

	repo := &mockBillingRepository{
		claimEventFunc: func(ctx context.Context, evt *types.StripeWebhookEvent) (bool, bool, error) {
			claimCalled = true
			if evt.StripeEventID != "evt_test123" || evt.EventType != "customer.created" || evt.TenantID != "tenant_123" {
				t.Errorf("unexpected event details claimed: %+v", evt)
			}
			return true, false, nil
		},
		upsertCustomerFunc: func(ctx context.Context, c *types.StripeCustomer) error {
			upsertCalled = true
			if c.StripeCustomerID != "cus_test456" || c.StripeEmail != "test@example.com" || c.TenantID != "tenant_123" {
				t.Errorf("unexpected customer details upserted: %+v", c)
			}
			return nil
		},
		markProcessedFunc: func(ctx context.Context, id string) error {
			markProcessedCalled = true
			if id != "evt_test123" {
				t.Errorf("unexpected event id in MarkWebhookProcessed: %s", id)
			}
			return nil
		},
	}

	h := newTestBillingRoutes(repo, secret, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", sigHeader)
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	if !claimCalled {
		t.Error("expected ClaimWebhookEvent to be called")
	}
	if !upsertCalled {
		t.Error("expected UpsertCustomer to be called")
	}
	if !markProcessedCalled {
		t.Error("expected MarkWebhookProcessed to be called")
	}
}

func TestHandleStripeWebhook_InvalidSignature(t *testing.T) {
	secret := "whsec_testsecret"
	now := time.Now().Unix()

	evtJSON := `{"id": "evt_test123", "type": "customer.created"}`
	payload := []byte(evtJSON)

	// Compute signature using a different secret
	sigHeader := computeStripeSignature(payload, "whsec_wrongsecret", now)

	repo := &mockBillingRepository{}
	h := newTestBillingRoutes(repo, secret, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", sigHeader)
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
}

func TestHandleStripeWebhook_ExpiredSignature(t *testing.T) {
	secret := "whsec_testsecret"
	// 10 minutes ago
	tenMinutesAgo := time.Now().Add(-10 * time.Minute).Unix()

	evtJSON := `{"id": "evt_test123", "type": "customer.created"}`
	payload := []byte(evtJSON)
	sigHeader := computeStripeSignature(payload, secret, tenMinutesAgo)

	repo := &mockBillingRepository{}
	h := newTestBillingRoutes(repo, secret, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Stripe-Signature", sigHeader)
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w.Code)
	}
}

func TestHandleStripeWebhook_EmptySecretFailsClosed(t *testing.T) {

	var claimCalled bool
	repo := &mockBillingRepository{
		claimEventFunc: func(context.Context, *types.StripeWebhookEvent) (bool, bool, error) {
			claimCalled = true
			return true, false, nil
		},
	}
	h := newTestBillingRoutes(repo, "", nil)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/billing/webhooks/stripe",
		bytes.NewReader([]byte(`{"id":"evt_unsigned","type":"customer.created"}`)),
	)
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when the webhook secret is missing, got %d", w.Code)
	}
	if claimCalled {
		t.Fatal("expected unsigned webhook not to reach service")
	}
}

func TestHandleStripeWebhook_OversizedBodyReturns413BeforeProcessing(t *testing.T) {

	var claimCalled bool
	repo := &mockBillingRepository{
		claimEventFunc: func(context.Context, *types.StripeWebhookEvent) (bool, bool, error) {
			claimCalled = true
			return true, false, nil
		},
	}
	h := newTestBillingRoutes(repo, "whsec_test", nil)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/billing/webhooks/stripe",
		strings.NewReader(strings.Repeat("x", (1<<20)+1)),
	)
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized webhook body, got %d", w.Code)
	}
	if claimCalled {
		t.Fatal("expected oversized webhook not to reach service")
	}
}

func TestHandleStripeWebhook_MissingTenantID_Returns5xx(t *testing.T) {
	secret := "whsec_test"

	body := []byte(`{
		"id": "evt_no_tenant",
		"type": "customer.created",
		"data": {
			"object": {
				"id": "cus_1",
				"email": "a@example.com",
				"metadata": {}
			}
		}
	}`)

	var claimCalled bool
	var markProcessedCalled bool
	repo := &mockBillingRepository{
		claimEventFunc: func(context.Context, *types.StripeWebhookEvent) (bool, bool, error) {
			claimCalled = true
			return true, false, nil
		},
		markProcessedFunc: func(context.Context, string) error {
			markProcessedCalled = true
			return nil
		},
	}
	h := newTestBillingRoutes(repo, secret, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/billing/webhooks/stripe", bytes.NewReader(body))
	req.Header.Set("Stripe-Signature", computeStripeSignature(body, secret, time.Now().Unix()))
	w := httptest.NewRecorder()

	h.HandleStripeWebhook(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for missing tenant_id, got %d (body=%s)", w.Code, w.Body.String())
	}
	if claimCalled {
		t.Fatal("expected ClaimWebhookEvent not to run before tenant metadata validation")
	}
	if markProcessedCalled {
		t.Fatal("expected MarkWebhookProcessed not to run on processing failure")
	}
}
