package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPlanRevenueRecognitionDefaultsToImmediate(t *testing.T) {
	ctx := context.Background()
	plan := map[string]any{"name": "Gold"}
	if err := NormalizeSubscriptionPlanCreate(ctx, plan); err != nil || plan["revenue_recognition"] != PlanRevenueImmediate {
		t.Fatalf("new plan = %v (%v), want immediate", plan["revenue_recognition"], err)
	}
	plan = map[string]any{"name": "Gold", "revenue_recognition": " Deferred "}
	if err := NormalizeSubscriptionPlanCreate(ctx, plan); err != nil || plan["revenue_recognition"] != PlanRevenueDeferred {
		t.Fatalf("deferred plan = %v (%v)", plan["revenue_recognition"], err)
	}
	plan = map[string]any{"name": "Gold", "revenue_recognition": "monthly"}
	if err := NormalizeSubscriptionPlanCreate(ctx, plan); err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("unknown mode: err = %v", err)
	}
	patch := map[string]any{"status": "inactive"}
	if err := NormalizeSubscriptionPlanUpdate(ctx, patch); err != nil {
		t.Fatal(err)
	}
	if _, set := patch["revenue_recognition"]; set {
		t.Fatal("an update that leaves the mode alone must not reset it")
	}
	patch = map[string]any{"revenue_recognition": ""}
	if err := NormalizeSubscriptionPlanUpdate(ctx, patch); err != nil || patch["revenue_recognition"] != PlanRevenueImmediate {
		t.Fatalf("blank mode = %v (%v), want immediate", patch["revenue_recognition"], err)
	}
}

func TestRenewalInvoicePayloadRevenueRecognition(t *testing.T) {
	period := billingPeriod{Start: day("2027-01-01"), End: day("2027-12-31")}
	for _, mode := range []string{"", PlanRevenueImmediate} {
		p := renewalInvoicePayload("sub-1", &lockedSubscription{Amount: 1200, RevenueRecognition: mode}, period, day("2027-01-01"))
		for _, key := range []string{"revenue_recognition", "service_period_start", "service_period_end"} {
			if _, set := p[key]; set {
				t.Fatalf("mode %q: an immediate plan's renewal sets %s: %#v", mode, key, p)
			}
		}
	}
	p := renewalInvoicePayload("sub-1", &lockedSubscription{Amount: 1200, RevenueRecognition: PlanRevenueDeferred}, period, day("2027-01-01"))
	if p["revenue_recognition"] != PlanRevenueDeferred || p["service_period_start"] != "2027-01-01" || p["service_period_end"] != "2027-12-31" {
		t.Fatalf("deferred payload = %#v", p)
	}
}

type postingProfileLookup struct {
	plugincaps.FinanceLookupPort
	profile map[string]string
	calls   int
}

func (l *postingProfileLookup) PostingAccounts(context.Context, string, string) (map[string]string, error) {
	l.calls++
	return l.profile, nil
}

func TestRequireDeferredRevenueAccount(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	newSvc := func(lookup plugincaps.FinanceLookupPort) *Service {
		reg := pluginkit.NewServiceRegistry()
		if lookup != nil {
			pluginkit.RegisterCapability(reg, pluginkit.FinanceLookupCapability, lookup)
		}
		return New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, TxMgr: testutil.NoOpTxManager{}}))
	}
	missing := &postingProfileLookup{profile: map[string]string{"sales_revenue": "rev"}}
	err := newSvc(missing).RequireDeferredRevenueAccount(ctx, map[string]any{"revenue_recognition": "deferred"})
	if err == nil || apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("no deferred revenue account: err = %v, want a validation error", err)
	}
	if err := newSvc(missing).RequireDeferredRevenueAccount(ctx, map[string]any{"revenue_recognition": "immediate"}); err != nil || missing.calls != 1 {
		t.Fatalf("an immediate plan needs no account: %v (lookups %d)", err, missing.calls)
	}
	mapped := &postingProfileLookup{profile: map[string]string{"deferred_revenue": "def"}}
	if err := newSvc(mapped).RequireDeferredRevenueAccount(ctx, map[string]any{"revenue_recognition": "deferred"}); err != nil {
		t.Fatalf("mapped account: %v", err)
	}
	if err := newSvc(nil).RequireDeferredRevenueAccount(ctx, map[string]any{"revenue_recognition": "deferred"}); err != nil {
		t.Fatalf("without finance the renewal decides: %v", err)
	}
}
