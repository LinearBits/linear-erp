//go:build integration

package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	"github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type plainEgress struct{}

func (plainEgress) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	return http.DefaultClient.Do(req.WithContext(ctx))
}

// fakeStripe records the form posted to each Stripe endpoint.
type fakeStripe struct {
	mu        sync.Mutex
	customers int
	checkout  url.Values
}

func (f *fakeStripe) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/v1/customers":
		f.customers++
		_, _ = fmt.Fprintf(w, `{"id":"cus_%d"}`, f.customers)
	case "/v1/checkout/sessions":
		f.checkout = r.PostForm
		_, _ = w.Write([]byte(`{"url":"https://checkout.stripe.test/s1"}`))
	case "/v1/billing_portal/sessions":
		_, _ = w.Write([]byte(`{"url":"https://billing.stripe.test/p1"}`))
	default:
		http.NotFound(w, r)
	}
}

// TestCheckoutToEntitlements buys a plan end to end as the RLS-bound role:
// checkout creates the Stripe customer and session, the subscription webhook
// records the subscription, and the tenant gets the plan and its modules.
func TestCheckoutToEntitlements(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)

	var moduleCode string
	if err := admin.QueryRow(ctx, `SELECT code FROM modules WHERE deleted_at IS NULL AND COALESCE(is_active, true) ORDER BY code LIMIT 1`).Scan(&moduleCode); err != nil {
		t.Skipf("no modules seeded: %v", err)
	}
	tenantID := uuid.NewString()
	planCode := "it-" + uuid.NewString()[:8]
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Checkout Co')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM billing.stripe_webhook_events WHERE tenant_id = $1`,
			`DELETE FROM stripe_subscriptions WHERE tenant_id = $1`,
			`DELETE FROM stripe_payment_methods WHERE tenant_id = $1`,
			`DELETE FROM stripe_customers WHERE tenant_id = $1`,
			`DELETE FROM tenant_modules WHERE tenant_id = $1`,
			`DELETE FROM tenants WHERE id = $1`,
		} {
			_, _ = admin.Exec(bg, q, tenantID)
		}
		_, _ = admin.Exec(bg, `DELETE FROM platform_plans WHERE code = $1`, planCode)
	})

	stripe := &fakeStripe{}
	srv := httptest.NewServer(stripe)
	defer srv.Close()
	repo := billingrepo.NewRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	svc := service.NewService(repo, service.NewStripeClient(plainEgress{}, "sk_test", srv.URL))
	operator := tenant.WithScope(ctx, tenant.Scope{UserID: "op", Role: "platform_admin"})
	tenantCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "u1", Role: "tenant_admin"})

	if _, err := svc.CreatePlan(operator, types.Plan{Code: planCode, Name: "Pro", IncludedModules: []string{"no-such-module"}}); !apperr.IsBadRequest(err) {
		t.Fatalf("plan with an unknown module: %v", err)
	}
	if _, err := svc.CreatePlan(operator, types.Plan{
		Code: planCode, Name: "Pro", PriceMonthlyCents: 4900, StripePriceMonthly: "price_pro_m",
		IncludedModules: []string{moduleCode}, IsActive: true,
	}); err != nil {
		t.Fatalf("save plan: %v", err)
	}
	plans, err := svc.ListPlans(tenantCtx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range plans {
		if p.Code == planCode {
			found = p.StripePriceMonthly == "" && p.PriceMonthlyCents == 4900
		}
	}
	if !found {
		t.Fatalf("tenant plan list missing %s or leaking price ids: %+v", planCode, plans)
	}

	req := types.CheckoutRequest{PlanCode: planCode, Cycle: types.CycleYearly, SuccessURL: "https://a.test/ok", CancelURL: "https://a.test/no"}
	if _, err := svc.StartCheckout(tenantCtx, tenantID, req); !apperr.IsBadRequest(err) {
		t.Fatalf("yearly checkout of a monthly-only plan: %v", err)
	}
	req.Cycle = types.CycleMonthly
	for i := 0; i < 2; i++ {
		sessionURL, err := svc.StartCheckout(tenantCtx, tenantID, req)
		if err != nil || sessionURL != "https://checkout.stripe.test/s1" {
			t.Fatalf("checkout %d: url=%q err=%v", i, sessionURL, err)
		}
	}
	if stripe.customers != 1 {
		t.Fatalf("Stripe customers created = %d, want 1 (reused on the second checkout)", stripe.customers)
	}
	if got := stripe.checkout.Get("subscription_data[metadata][plan_code]"); got != planCode {
		t.Fatalf("checkout plan metadata = %q", got)
	}
	if got := stripe.checkout.Get("line_items[0][price]"); got != "price_pro_m" {
		t.Fatalf("checkout price = %q", got)
	}

	event := func(id, typ string, created int64, object map[string]any) []byte {
		b, _ := json.Marshal(map[string]any{"id": id, "type": typ, "created": created, "data": map[string]any{"object": object}})
		return b
	}
	now := time.Now().Unix()
	body := event("evt_"+uuid.NewString(), "customer.subscription.created", now, map[string]any{
		"id": "sub_" + tenantID, "customer": "cus_1", "status": "active",
		"metadata": map[string]any{"tenant_id": tenantID, "plan_code": planCode},
		"items":    map[string]any{"data": []any{map[string]any{"id": "si_1", "quantity": 1, "price": map[string]any{"id": "price_pro_m"}}}},
	})
	if retry, err := svc.ProcessWebhook(ctx, body); err != nil {
		t.Fatalf("subscription webhook: retry=%v err=%v", retry, err)
	}
	var plan, status string
	var enabled int
	if err := admin.QueryRow(ctx, `
		SELECT COALESCE(t.subscription_plan, ''), COALESCE(t.subscription_status, ''),
		       (SELECT count(*) FROM tenant_modules tm WHERE tm.tenant_id = t.id AND tm.module_code = $2 AND tm.enabled)
		  FROM tenants t WHERE t.id = $1`, tenantID, moduleCode).Scan(&plan, &status, &enabled); err != nil {
		t.Fatal(err)
	}
	if plan != planCode || status != "active" || enabled != 1 {
		t.Fatalf("tenant plan=%q status=%q module enabled=%d", plan, status, enabled)
	}
	if _, err := svc.StartCheckout(tenantCtx, tenantID, req); !apperr.IsConflict(err) {
		t.Fatalf("second subscription: want conflict, got %v", err)
	}

	// A lapse suspends the plan's modules; the subscription turning active
	// again switches them back on.
	if _, err := admin.Exec(ctx, `UPDATE tenant_modules SET enabled = false, status = 'suspended' WHERE tenant_id = $1 AND module_code = $2`, tenantID, moduleCode); err != nil {
		t.Fatal(err)
	}
	recovered := event("evt_"+uuid.NewString(), "customer.subscription.updated", now+30, map[string]any{
		"id": "sub_" + tenantID, "customer": "cus_1", "status": "active",
		"metadata": map[string]any{"tenant_id": tenantID, "plan_code": planCode},
		"items":    map[string]any{"data": []any{map[string]any{"id": "si_1", "quantity": 1, "price": map[string]any{"id": "price_pro_m"}}}},
	})
	if retry, err := svc.ProcessWebhook(ctx, recovered); err != nil {
		t.Fatalf("recovery webhook: retry=%v err=%v", retry, err)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM tenant_modules WHERE tenant_id = $1 AND module_code = $2 AND enabled AND status = 'active'`, tenantID, moduleCode).Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if enabled != 1 {
		t.Fatalf("plan module enabled after recovery = %d, want 1", enabled)
	}

	// A new shop is seeded with optional apps off (tenant-wide, still
	// 'active'); a plan that includes one switches it on. One switched off by
	// hand ('cancelled') stays off.
	for _, tc := range []struct {
		status string
		want   int
	}{{"active", 1}, {"cancelled", 0}} {
		if _, err := admin.Exec(ctx, `UPDATE tenant_modules SET enabled = false, status = $3 WHERE tenant_id = $1 AND module_code = $2 AND company_id IS NULL`, tenantID, moduleCode, tc.status); err != nil {
			t.Fatal(err)
		}
		now += 30
		again := event("evt_"+uuid.NewString(), "customer.subscription.updated", now+30, map[string]any{
			"id": "sub_" + tenantID, "customer": "cus_1", "status": "active",
			"metadata": map[string]any{"tenant_id": tenantID, "plan_code": planCode},
			"items":    map[string]any{"data": []any{map[string]any{"id": "si_1", "quantity": 1, "price": map[string]any{"id": "price_pro_m"}}}},
		})
		if retry, err := svc.ProcessWebhook(ctx, again); err != nil {
			t.Fatalf("%s module webhook: retry=%v err=%v", tc.status, retry, err)
		}
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM tenant_modules WHERE tenant_id = $1 AND module_code = $2 AND enabled`, tenantID, moduleCode).Scan(&enabled); err != nil {
			t.Fatal(err)
		}
		if enabled != tc.want {
			t.Fatalf("module switched off as %q: enabled rows after an active subscription = %d, want %d", tc.status, enabled, tc.want)
		}
	}

	// Customer and payment method events: the newest customer event decides
	// the default card, whatever order the events arrive in.
	pm := event("evt_"+uuid.NewString(), "payment_method.attached", now, map[string]any{
		"id": "pm_1", "customer": "cus_1", "type": "card", "card": map[string]any{"brand": "visa", "last4": "4242", "exp_month": 1, "exp_year": 2030},
	})
	newer := event("evt_"+uuid.NewString(), "customer.updated", now+10, map[string]any{
		"id": "cus_1", "email": "billing@a.test", "invoice_settings": map[string]any{"default_payment_method": "pm_1"},
	})
	older := event("evt_"+uuid.NewString(), "customer.updated", now+5, map[string]any{
		"id": "cus_1", "email": "old@a.test", "invoice_settings": map[string]any{"default_payment_method": nil},
	})
	for _, b := range [][]byte{newer, pm, older} {
		if retry, err := svc.ProcessWebhook(ctx, b); err != nil {
			t.Fatalf("webhook: retry=%v err=%v", retry, err)
		}
	}
	methods, err := svc.ListPaymentMethods(tenantCtx, tenantID)
	if err != nil || len(methods) != 1 || !methods[0].IsDefault || methods[0].CardLast4 != "4242" {
		t.Fatalf("payment methods = %+v (err %v)", methods, err)
	}
	cust, err := svc.GetCustomer(tenantCtx, tenantID)
	if err != nil || cust == nil || cust.StripeEmail != "billing@a.test" {
		t.Fatalf("customer = %+v (err %v); an older event overwrote a newer one", cust, err)
	}

	if portal, err := svc.OpenPortal(tenantCtx, tenantID, "https://a.test/billing"); err != nil || portal != "https://billing.stripe.test/p1" {
		t.Fatalf("portal: %q %v", portal, err)
	}

	// An unpaid subscription is still the workspace's subscription (paying
	// its invoice revives it): no second checkout until Stripe ends it.
	for i, step := range []struct {
		status   string
		conflict bool
	}{{"unpaid", true}, {"paused", true}, {"incomplete", true}, {"incomplete_expired", false}, {"canceled", false}} {
		lapsed := event("evt_"+uuid.NewString(), "customer.subscription.updated", now+60+int64(i), map[string]any{
			"id": "sub_" + tenantID, "customer": "cus_1", "status": step.status,
			"metadata": map[string]any{"tenant_id": tenantID, "plan_code": planCode},
			"items":    map[string]any{"data": []any{map[string]any{"id": "si_1", "quantity": 1, "price": map[string]any{"id": "price_pro_m"}}}},
		})
		if retry, err := svc.ProcessWebhook(ctx, lapsed); err != nil {
			t.Fatalf("%s webhook: retry=%v err=%v", step.status, retry, err)
		}
		sub, err := svc.GetActiveSubscription(tenantCtx, tenantID)
		if err != nil || (sub != nil) != step.conflict {
			t.Fatalf("subscription while %s = %+v (err %v)", step.status, sub, err)
		}
		if _, err := svc.StartCheckout(tenantCtx, tenantID, req); apperr.IsConflict(err) != step.conflict || (!step.conflict && err != nil) {
			t.Fatalf("checkout while the subscription is %s: %v", step.status, err)
		}
	}
}
