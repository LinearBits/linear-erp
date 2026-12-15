//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestStripeUpsertOrdering_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	var tenantID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM tenants LIMIT 1`).Scan(&tenantID); err != nil {
		t.Skipf("no tenant in integration DB: %v", err)
	}
	repo := NewRepository(pool)
	subID, invID, evtID := "sub_"+uuid.NewString(), "in_"+uuid.NewString(), "evt_"+uuid.NewString()
	pmID, detachedFirstID := "pm_"+uuid.NewString(), "pm_"+uuid.NewString()
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM stripe_subscriptions WHERE stripe_subscription_id = $1`, subID)
		_, _ = pool.Exec(c, `DELETE FROM stripe_invoices WHERE stripe_invoice_id = $1`, invID)
		_, _ = pool.Exec(c, `DELETE FROM stripe_payment_methods WHERE stripe_payment_method_id IN ($1, $2)`, pmID, detachedFirstID)
		_, _ = pool.Exec(c, `DELETE FROM billing.stripe_webhook_events WHERE event_id = $1`, evtID)
	})

	t0 := time.Now().Truncate(time.Second)
	t1 := t0.Add(time.Second)
	at := func(ts time.Time) *time.Time { return &ts }
	upsertSub := func(status string, eventAt *time.Time) {
		t.Helper()
		err := repo.UpsertSubscription(ctx, &types.StripeSubscription{
			TenantID: tenantID, StripeCustomerID: "cus_x", StripeSubscriptionID: subID,
			StripePriceID: "price_x", Status: status, Quantity: 1, EventCreatedAt: eventAt,
		})
		if err != nil {
			t.Fatalf("upsert subscription %s: %v", status, err)
		}
	}
	subStatus := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status FROM stripe_subscriptions WHERE stripe_subscription_id = $1 AND tenant_id = $2`, subID, tenantID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, step := range []struct {
		status string
		at     *time.Time
		want   string
	}{
		{"active", at(t0), "active"},
		{"incomplete", at(t0), "active"}, // same-second regression ignored
		{"past_due", nil, "active"},      // an event without a time never overwrites
		{"canceled", at(t1), "canceled"},
		{"active", at(t1), "canceled"}, // a tie cannot revive a canceled subscription
		{"active", at(t0), "canceled"}, // older event ignored
	} {
		upsertSub(step.status, step.at)
		if got := subStatus(); got != step.want {
			t.Fatalf("after %s@%v: status %q, want %q", step.status, step.at, got, step.want)
		}
	}

	upsertInv := func(status string, eventAt *time.Time) {
		t.Helper()
		err := repo.UpsertInvoice(ctx, &types.StripeInvoice{
			TenantID: tenantID, StripeCustomerID: "cus_x", StripeInvoiceID: invID,
			Status: status, Currency: "usd", EventCreatedAt: eventAt,
		})
		if err != nil {
			t.Fatalf("upsert invoice %s: %v", status, err)
		}
	}
	invStatus := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status FROM stripe_invoices WHERE stripe_invoice_id = $1 AND tenant_id = $2`, invID, tenantID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, step := range []struct {
		status string
		want   string
	}{
		{"open", "open"},
		{"draft", "open"},
		{"paid", "paid"},
		{"void", "paid"},
	} {
		upsertInv(step.status, at(t0))
		if got := invStatus(); got != step.want {
			t.Fatalf("invoice after %s: %q, want %q", step.status, got, step.want)
		}
	}

	upsertPM := func(id string, eventAt *time.Time) {
		t.Helper()
		if err := repo.UpsertPaymentMethod(ctx, &types.StripePaymentMethod{
			TenantID: tenantID, StripeCustomerID: "cus_x", StripePaymentMethodID: id,
			Type: "card", EventCreatedAt: eventAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	pmState := func(id string, wantActive bool) {
		t.Helper()
		var count int
		var active bool
		if err := pool.QueryRow(ctx, `
			SELECT count(*), bool_or(deleted_at IS NULL)
			FROM stripe_payment_methods WHERE tenant_id = $1 AND stripe_payment_method_id = $2`,
			tenantID, id).Scan(&count, &active); err != nil {
			t.Fatal(err)
		}
		if count != 1 || active != wantActive {
			t.Fatalf("payment method %s: count=%d active=%t, want one row active=%t", id, count, active, wantActive)
		}
	}
	upsertPM(pmID, at(t1))
	if err := repo.SoftDeletePaymentMethod(ctx, tenantID, pmID, at(t0)); err != nil {
		t.Fatal(err)
	}
	pmState(pmID, true)
	if err := repo.SoftDeletePaymentMethod(ctx, tenantID, pmID, at(t1)); err != nil {
		t.Fatal(err)
	}
	pmState(pmID, false)
	upsertPM(pmID, at(t0))
	upsertPM(pmID, at(t1))
	pmState(pmID, false)
	upsertPM(pmID, at(t1.Add(time.Second)))
	pmState(pmID, true)

	if err := repo.SoftDeletePaymentMethod(ctx, tenantID, detachedFirstID, at(t1)); err != nil {
		t.Fatal(err)
	}
	upsertPM(detachedFirstID, at(t0))
	pmState(detachedFirstID, false)
	upsertPM(detachedFirstID, at(t1.Add(time.Second)))
	pmState(detachedFirstID, true)

	claimed, _, err := repo.ClaimWebhookEvent(ctx, &types.StripeWebhookEvent{
		StripeEventID: evtID, EventType: "charge.succeeded", Payload: []byte(`{}`),
	})
	if err != nil || !claimed {
		t.Fatalf("claim tenant-less event: claimed=%v err=%v", claimed, err)
	}
}
