package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNormalizeCustomerSubscriptionUpdateRejectsExplicitNil(t *testing.T) {
	for _, patch := range []map[string]any{
		{"amount": nil},
		{"billing_cycle": nil},
	} {
		if err := NormalizeCustomerSubscriptionUpdate(context.Background(), patch); err == nil {
			t.Fatalf("expected validation error for explicit nil in %+v", patch)
		}
	}
	if err := NormalizeCustomerSubscriptionUpdate(context.Background(), map[string]any{"notes": "paused for travel"}); err != nil {
		t.Fatalf("omitted amount/billing_cycle should be allowed: %v", err)
	}
}

func TestCompanyTimezoneGuardsNilDBAndTx(t *testing.T) {
	svc := New(depstest.Complete(pluginkit.ServiceDeps{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	tz, err := svc.companyTimezone(ctx, map[string]any{"tenant_id": "t1", "company_id": "c1"})
	if err != nil || tz != "" {
		t.Fatalf("expected empty timezone and nil error with nil DB/tx, got tz=%q err=%v", tz, err)
	}
}

func TestCancelSubscriptionGoesThroughRegisteredCRUDServiceAndPublishes(t *testing.T) {
	deps, _ := depstest.Stored(t, "CustomerSubscription", map[string]any{
		"id": "sub-ev", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
		"billing_cycle": "monthly", "amount": 19.99, "status": "active",
	})
	var seen []events.Event
	deps.EventBus.Subscribe("*", "review-sub-cancel", func(_ context.Context, e events.Event) error {
		seen = append(seen, e)
		return nil
	})
	fnReg := functions.NewRegistry()
	RegisterFunctions(fnReg, New(deps))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	raw, _ := json.Marshal(cancelSubscriptionPayload{ID: "sub-ev", Reason: "Downsizing"})
	if _, err := fnReg.Dispatch(ctx, "cancelSubscription", raw); err != nil {
		t.Fatalf("Dispatch cancelSubscription: %v", err)
	}
	if len(seen) == 0 {
		t.Fatal("expected cancelSubscription through registered CRUDService to publish an event")
	}
}
