package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A plan's free trial delays the first bill of a subscription activated
// without a billing date of its own; a chosen date still wins.
func TestActivateSubscriptionStartsAfterThePlanTrial(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SubscriptionPlan", map[string]any{"id": "plan-trial", "tenant_id": "t1", "company_id": "c1", "name": "Pro", "trial_days": 14})
	repo.Seed("SubscriptionPlan", map[string]any{"id": "plan-none", "tenant_id": "t1", "company_id": "c1", "name": "Basic"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:  crud.NewCRUDPort(repo),
		Clock: fixedClock{time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)},
	}))
	for _, tc := range []struct {
		plan string
		next any
		want string
	}{
		{"plan-trial", nil, "2026-10-09"},
		{"plan-trial", "2026-12-01", "2026-12-01"},
		{"plan-none", nil, "2026-09-25"},
		{"", nil, "2026-09-25"},
	} {
		data := map[string]any{"customer_id": "c", "billing_cycle": "monthly", "amount": 10.0, "status": "pending",
			"plan_id": tc.plan, "next_billing_date": tc.next}
		if err := svc.ActivateSubscription(context.Background(), data); err != nil {
			t.Fatal(err)
		}
		got, _ := parseBillingDate(data["next_billing_date"])
		if got.Format(time.DateOnly) != tc.want {
			t.Fatalf("plan %q next %v: first bill %v, want %s", tc.plan, tc.next, data["next_billing_date"], tc.want)
		}
	}
}
