package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
)

// webhookRepoStub accepts every webhook write; tests embed it and override
// what they inspect. Methods a test does not expect panic via the nil
// embedded interface.
type webhookRepoStub struct {
	types.Repository
	synced []string
	plans  []types.Plan
}

func (r *webhookRepoStub) ListPlans(context.Context, bool) ([]types.Plan, error) {
	return r.plans, nil
}

func (*webhookRepoStub) ClaimWebhookEvent(context.Context, *types.StripeWebhookEvent) (bool, bool, error) {
	return true, false, nil
}
func (*webhookRepoStub) MarkWebhookProcessed(context.Context, string) error          { return nil }
func (*webhookRepoStub) UpsertCustomer(context.Context, *types.StripeCustomer) error { return nil }
func (*webhookRepoStub) TenantIDForStripeCustomer(context.Context, string) (string, error) {
	return "", nil
}
func (*webhookRepoStub) UpsertSubscription(context.Context, *types.StripeSubscription) error {
	return nil
}
func (*webhookRepoStub) UpsertInvoice(context.Context, *types.StripeInvoice) error { return nil }
func (*webhookRepoStub) UpsertPaymentMethod(context.Context, *types.StripePaymentMethod) error {
	return nil
}
func (*webhookRepoStub) SoftDeletePaymentMethod(context.Context, string, string, *time.Time) error {
	return nil
}
func (r *webhookRepoStub) SyncTenantPlan(_ context.Context, tenantID string) error {
	r.synced = append(r.synced, tenantID)
	return nil
}

func TestProcessWebhook_CustomerMissingTenantID_ReturnsError(t *testing.T) {
	repo := &claimRecordingWebhookRepo{}
	svc := NewService(repo, nil)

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

	retry, err := svc.ProcessWebhook(context.Background(), body)
	if err == nil {
		t.Fatal("expected error when tenant_id missing")
	}
	if !retry {
		t.Fatal("expected retry=true so Stripe replays after metadata fix")
	}
	if !strings.Contains(err.Error(), "missing tenant_id") {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.claimCalled {
		t.Fatal("expected missing tenant_id to fail before claiming idempotency row")
	}
}

type claimRecordingWebhookRepo struct {
	webhookRepoStub
	claimCalled bool
}

func (r *claimRecordingWebhookRepo) ClaimWebhookEvent(context.Context, *types.StripeWebhookEvent) (bool, bool, error) {
	r.claimCalled = true
	return true, false, nil
}

type captureUpsertRepo struct {
	webhookRepoStub
	sub *types.StripeSubscription
	inv *types.StripeInvoice
}

func (r *captureUpsertRepo) UpsertSubscription(_ context.Context, s *types.StripeSubscription) error {
	r.sub = s
	return nil
}

func (r *captureUpsertRepo) UpsertInvoice(_ context.Context, inv *types.StripeInvoice) error {
	r.inv = inv
	return nil
}

func TestProcessWebhook_SubscriptionMapsPlanAndSyncsTenant(t *testing.T) {
	repo := &captureUpsertRepo{}
	svc := NewService(repo, nil)

	body := []byte(`{
		"id": "evt_sub_plan",
		"type": "customer.subscription.updated",
		"data": {
			"object": {
				"id": "sub_1",
				"customer": "cus_1",
				"status": "active",
				"quantity": 1,
				"metadata": {"tenant_id": "tenant-1", "plan_code": "pro"},
				"items": {"data": [{"price": {"id": "price_123"}}]}
			}
		}
	}`)

	if _, err := svc.ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.sub == nil {
		t.Fatal("expected subscription upsert")
	}
	if repo.sub.PlanCode != "pro" {
		t.Fatalf("plan_code = %q, want pro", repo.sub.PlanCode)
	}
	if len(repo.synced) != 1 || repo.synced[0] != "tenant-1" {
		t.Fatalf("tenant plan sync = %v, want [tenant-1]", repo.synced)
	}
	if repo.sub.StripePriceID != "price_123" {
		t.Fatalf("stripe_price_id = %q, want price_123", repo.sub.StripePriceID)
	}
}

// A plan change in the Stripe portal swaps the price; the plan_code metadata
// checkout wrote still names the old plan.
func TestProcessWebhook_SubscriptionPlanFollowsPrice(t *testing.T) {
	plans := []types.Plan{
		{Code: "pro", StripePriceMonthly: "price_pro_m", StripePriceYearly: "price_pro_y"},
		{Code: "business", StripePriceMonthly: "price_biz_m"},
	}
	for _, tc := range []struct{ price, want string }{
		{"price_biz_m", "business"},
		{"price_pro_y", "pro"},
		{"price_not_in_catalog", "pro"},
	} {
		repo := &captureUpsertRepo{}
		repo.plans = plans
		body := []byte(`{
			"id": "evt_plan_` + tc.price + `",
			"type": "customer.subscription.updated",
			"data": {"object": {
				"id": "sub_1", "customer": "cus_1", "status": "active",
				"metadata": {"tenant_id": "tenant-1", "plan_code": "pro"},
				"items": {"data": [{"price": {"id": "` + tc.price + `"}}]}
			}}
		}`)
		if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
			t.Fatalf("%s: ProcessWebhook: %v", tc.price, err)
		}
		if repo.sub == nil {
			t.Fatalf("%s: expected subscription upsert", tc.price)
		}
		if repo.sub.PlanCode != tc.want {
			t.Fatalf("%s: plan_code = %q, want %q", tc.price, repo.sub.PlanCode, tc.want)
		}
	}
}

func TestProcessWebhook_SubscriptionMapsItemQuantityAndPeriod(t *testing.T) {
	repo := &captureUpsertRepo{}
	svc := NewService(repo, nil)
	body := []byte(`{
		"id": "evt_sub_item_period",
		"type": "customer.subscription.updated",
		"data": {"object": {
			"id": "sub_1", "customer": "cus_1", "status": "active",
			"metadata": {"tenant_id": "tenant-1"},
			"items": {"data": [{
				"id": "si_1", "quantity": 4, "price": {"id": "price_123"},
				"current_period_start": 1700000000,
				"current_period_end": 1702592000
			}]}
		}}
	}`)

	if _, err := svc.ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.sub == nil || repo.sub.Quantity != 4 {
		t.Fatalf("subscription quantity = %v, want 4", repo.sub)
	}
	if repo.sub.CurrentPeriodStart == nil || repo.sub.CurrentPeriodStart.Unix() != 1700000000 {
		t.Fatalf("current period start = %v, want 1700000000", repo.sub.CurrentPeriodStart)
	}
	if repo.sub.CurrentPeriodEnd == nil || repo.sub.CurrentPeriodEnd.Unix() != 1702592000 {
		t.Fatalf("current period end = %v, want 1702592000", repo.sub.CurrentPeriodEnd)
	}
}

func TestProcessWebhook_InvoiceMapsPaidAtFromStatusTransitions(t *testing.T) {
	repo := &captureUpsertRepo{}
	svc := NewService(repo, nil)

	body := []byte(`{
		"id": "evt_inv_paid",
		"type": "invoice.paid",
		"data": {
			"object": {
				"id": "in_1",
				"customer": "cus_1",
				"subscription": "sub_1",
				"status": "paid",
				"currency": "usd",
				"amount_due": 1000,
				"amount_paid": 1000,
				"amount_remaining": 0,
				"subtotal": 1000,
				"tax": 0,
				"total": 1000,
				"metadata": {"tenant_id": "tenant-1"},
				"status_transitions": {"paid_at": 1700000000}
			}
		}
	}`)

	if _, err := svc.ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.inv == nil || repo.inv.PaidAt == nil {
		t.Fatal("expected invoice paid_at to be mapped")
	}
	if got := repo.inv.PaidAt.Unix(); got != 1700000000 {
		t.Fatalf("paid_at unix = %d, want 1700000000", got)
	}
	if repo.inv.StripeSubscriptionID != "sub_1" {
		t.Fatalf("stripe subscription id = %q, want sub_1", repo.inv.StripeSubscriptionID)
	}
}

// invoice.upcoming previews the next invoice. It has no id yet, and keeping it
// showed the owner an invoice that does not exist.
func TestProcessWebhook_UpcomingInvoiceIsNotKept(t *testing.T) {
	repo := &captureUpsertRepo{}
	body := []byte(`{"id":"evt_next","type":"invoice.upcoming","created":1700000100,"data":{"object":{
		"customer":"cus_1","subscription":"sub_1","status":"draft","currency":"usd","amount_due":1000,"metadata":{"tenant_id":"tenant-1"}}}}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.inv != nil {
		t.Fatalf("kept %+v", repo.inv)
	}
}

func TestProcessWebhook_InvoiceMapsParentSubscription(t *testing.T) {
	repo := &captureUpsertRepo{}
	svc := NewService(repo, nil)
	body := []byte(`{
		"id": "evt_inv_parent",
		"type": "invoice.paid",
		"data": {"object": {
			"id": "in_1", "customer": "cus_1", "status": "paid", "currency": "usd",
			"metadata": {"tenant_id": "tenant-1"},
			"parent": {"type": "subscription_details", "subscription_details": {"subscription": "sub_1"}}
		}}
	}`)

	if _, err := svc.ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.inv == nil || repo.inv.StripeSubscriptionID != "sub_1" {
		t.Fatalf("stripe subscription id = %v, want sub_1", repo.inv)
	}
}

func TestProcessWebhook_InvoiceMapsTaxesAcrossStripeVersions(t *testing.T) {
	for _, tt := range []struct {
		name, fields string
		want         int64
	}{
		{"legacy tax", `"tax":75`, 75},
		{"itemized taxes", `"total_taxes":[{"amount":90},{"amount":25}]`, 115},
		{"empty modern tax list", `"tax":75,"total_taxes":[]`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &captureUpsertRepo{}
			svc := NewService(repo, nil)
			body := []byte(`{"id":"evt_invoice_tax","type":"invoice.paid","data":{"object":{
				"id":"in_1","customer":"cus_1","status":"paid","currency":"usd",
				"metadata":{"tenant_id":"tenant-1"},` + tt.fields + `}}}`)
			if _, err := svc.ProcessWebhook(t.Context(), body); err != nil {
				t.Fatal(err)
			}
			if repo.inv == nil || repo.inv.Tax != tt.want {
				t.Fatalf("invoice %+v, want tax %d", repo.inv, tt.want)
			}
		})
	}
}

type captureCustomerRepo struct {
	webhookRepoStub
	cust *types.StripeCustomer
}

func (r *captureCustomerRepo) UpsertCustomer(_ context.Context, c *types.StripeCustomer) error {
	r.cust = c
	return nil
}

func TestProcessWebhook_CustomerMapsDefaultPaymentMethod(t *testing.T) {
	repo := &captureCustomerRepo{}
	body := []byte(`{
		"id": "evt_cus_default_pm",
		"type": "customer.updated",
		"created": 1700000500,
		"data": {
			"object": {
				"id": "cus_1",
				"email": "a@example.com",
				"metadata": {"tenant_id": "tenant-1"},
				"invoice_settings": {"default_payment_method": "pm_default_1"}
			}
		}
	}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatalf("ProcessWebhook: %v", err)
	}
	if repo.cust == nil || repo.cust.TenantID != "tenant-1" || repo.cust.DefaultPaymentMethodID != "pm_default_1" {
		t.Fatalf("customer = %+v", repo.cust)
	}
	if repo.cust.EventCreatedAt == nil || repo.cust.EventCreatedAt.Unix() != 1700000500 {
		t.Fatalf("event time not carried: %v", repo.cust.EventCreatedAt)
	}
}
