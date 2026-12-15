package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
)

type customerTenantRepo struct {
	captureUpsertRepo
	tenants map[string]string
	pm      *types.StripePaymentMethod
}

func (r *customerTenantRepo) TenantIDForStripeCustomer(_ context.Context, id string) (string, error) {
	return r.tenants[id], nil
}

func (r *customerTenantRepo) UpsertPaymentMethod(_ context.Context, pm *types.StripePaymentMethod) error {
	r.pm = pm
	return nil
}

func TestProcessWebhook_InvoiceTenantFromStripeCustomer(t *testing.T) {
	repo := &customerTenantRepo{tenants: map[string]string{"cus_9": "tenant-9"}}
	body := []byte(`{"id":"evt_inv","type":"invoice.paid","created":1700000100,
		"data":{"object":{"id":"in_9","customer":"cus_9","status":"paid","metadata":{}}}}`)
	retry, err := NewService(repo, nil).ProcessWebhook(context.Background(), body)
	if err != nil || retry {
		t.Fatalf("retry=%v err=%v", retry, err)
	}
	if repo.inv == nil || repo.inv.TenantID != "tenant-9" {
		t.Fatalf("invoice not synced to tenant-9: %+v", repo.inv)
	}
	if repo.inv.EventCreatedAt == nil || repo.inv.EventCreatedAt.Unix() != 1700000100 {
		t.Fatalf("event time not carried: %v", repo.inv.EventCreatedAt)
	}
}

func TestProcessWebhook_InvoiceTenantFromSubscriptionDetails(t *testing.T) {
	repo := &customerTenantRepo{}
	body := []byte(`{"id":"evt_inv2","type":"invoice.created",
		"data":{"object":{"id":"in_2","customer":"cus_x","status":"open","metadata":{},
		"parent":{"subscription_details":{"metadata":{"tenant_id":"tenant-2"}}}}}}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if repo.inv == nil || repo.inv.TenantID != "tenant-2" {
		t.Fatalf("invoice tenant = %+v", repo.inv)
	}
}

func TestProcessWebhook_PaymentMethodTenantFromCustomer(t *testing.T) {
	repo := &customerTenantRepo{tenants: map[string]string{"cus_7": "tenant-7"}}
	body := []byte(`{"id":"evt_pm","type":"payment_method.attached",
		"data":{"object":{"id":"pm_1","customer":"cus_7","type":"card","metadata":{}}}}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if repo.pm == nil || repo.pm.TenantID != "tenant-7" {
		t.Fatalf("payment method tenant = %+v", repo.pm)
	}
}

func TestProcessWebhook_UnmappableEvent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		age       time.Duration
		wantRetry bool
	}{
		{"fresh event retried", time.Minute, true},
		{"old event acknowledged", 2 * unmappedEventRetryWindow, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"id":"evt_u","type":"invoice.paid","created":%d,
				"data":{"object":{"id":"in_u","customer":"cus_unknown","metadata":{}}}}`, time.Now().Add(-tc.age).Unix()))
			retry, _ := NewService(&customerTenantRepo{}, nil).ProcessWebhook(context.Background(), body)
			if retry != tc.wantRetry {
				t.Fatalf("retry=%v want %v", retry, tc.wantRetry)
			}
		})
	}
}

func TestProcessWebhook_SubscriptionKeepsAllItems(t *testing.T) {
	repo := &captureUpsertRepo{}
	body := []byte(`{"id":"evt_items","type":"customer.subscription.updated","created":1700000200,
		"data":{"object":{"id":"sub_2","customer":"cus_1","status":"active","metadata":{"tenant_id":"t"},
		"items":{"data":[{"id":"si_1","quantity":1,"price":{"id":"price_base"}},{"id":"si_2","quantity":3,"price":{"id":"price_addon"}}]}}}}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if repo.sub == nil || len(repo.sub.Items) != 2 || repo.sub.Items[1].PriceID != "price_addon" || repo.sub.Items[1].Quantity != 3 {
		t.Fatalf("items = %+v", repo.sub)
	}
	if repo.sub.StripePriceID != "price_base" {
		t.Fatalf("stripe_price_id = %q", repo.sub.StripePriceID)
	}
}

type detachRecordingRepo struct {
	customerTenantRepo
	detachedTenant string
	detachedAt     *time.Time
}

func (r *detachRecordingRepo) SoftDeletePaymentMethod(_ context.Context, tenantID, _ string, eventAt *time.Time) error {
	r.detachedTenant = tenantID
	r.detachedAt = eventAt
	return nil
}

func TestProcessWebhook_MetadataTenantMustMatchCustomer(t *testing.T) {
	repo := &customerTenantRepo{tenants: map[string]string{"cus_1": "tenant-owner"}}
	body := []byte(`{"id":"evt_mm","type":"customer.subscription.updated","created":1700000300,
		"data":{"object":{"id":"sub_mm","customer":"cus_1","status":"active","metadata":{"tenant_id":"tenant-other"}}}}`)
	retry, err := NewService(repo, nil).ProcessWebhook(context.Background(), body)
	if err != nil || retry {
		t.Fatalf("mismatch must be acknowledged: retry=%v err=%v", retry, err)
	}
	if repo.sub != nil {
		t.Fatalf("subscription applied despite tenant mismatch: %+v", repo.sub)
	}

	body = []byte(`{"id":"evt_ok","type":"customer.subscription.updated","created":1700000300,
		"data":{"object":{"id":"sub_ok","customer":"cus_1","status":"active","metadata":{"tenant_id":"tenant-owner"}}}}`)
	if _, err := NewService(repo, nil).ProcessWebhook(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if repo.sub == nil || repo.sub.TenantID != "tenant-owner" {
		t.Fatalf("matching metadata not applied: %+v", repo.sub)
	}
}

func TestProcessWebhook_DetachedPaymentMethodUsesPreviousCustomer(t *testing.T) {
	repo := &detachRecordingRepo{customerTenantRepo: customerTenantRepo{tenants: map[string]string{"cus_d": "tenant-d"}}}
	body := []byte(`{"id":"evt_det","type":"payment_method.detached","created":1700000400,
		"data":{"object":{"id":"pm_d","customer":null,"metadata":{}},"previous_attributes":{"customer":"cus_d"}}}`)
	retry, err := NewService(repo, nil).ProcessWebhook(context.Background(), body)
	if err != nil || retry {
		t.Fatalf("retry=%v err=%v", retry, err)
	}
	if repo.detachedTenant != "tenant-d" {
		t.Fatalf("detach scoped to %q, want tenant-d", repo.detachedTenant)
	}
	if repo.detachedAt == nil || repo.detachedAt.Unix() != 1700000400 {
		t.Fatalf("detach timestamp = %v, want event creation time", repo.detachedAt)
	}
}
