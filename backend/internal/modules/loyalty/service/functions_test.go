package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func loyaltyDomainWithStubs(t *testing.T) *DomainService {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("LoyaltyLedger", map[string]any{"id": "ledger-1"})
	repo.Seed("LoyaltyReward", map[string]any{"id": "reward-1", "name": "Free Coffee", "status": "available"})
	registry := pluginkit.NewServiceRegistry()
	return NewDomain(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}))
}

func TestRegisterFunctions_redeemReward(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, loyaltyDomainWithStubs(t), nil)
	out, err := reg.Dispatch(context.Background(), "redeemReward", json.RawMessage(`{"id":"reward-1"}`))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "redeemed" || m["redeemed_at"] == nil {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestRegisterFunctions_RegistersExpectedFunctions(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewDomain(depstest.Complete(pluginkit.ServiceDeps{})), nil)
	for _, fn := range []string{"redeemReward"} {
		if !reg.Has(fn) {
			t.Fatalf("function %q not registered", fn)
		}
	}
}

type rewardPointsStub struct {
	types.Service
	ref, customer string
	cost          float64
	err           error
}

func (s *rewardPointsStub) RedeemPoints(_ context.Context, _, customer string, cost float64, kind, id string) error {
	s.ref, s.customer, s.cost = kind+"/"+id, customer, cost
	return s.err
}

func TestRedeemRewardChargesTheSelectedCustomer(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("LoyaltyReward", map[string]any{
		"id": "reward-2", "name": "TV", "status": "available", "points_cost": 5000.0,
		"tenant_id": tenant.FromContext(ctx).TenantID,
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	reg := functions.NewRegistry()
	points := &rewardPointsStub{err: apperr.Validation("insufficient points")}
	RegisterFunctions(reg, NewDomain(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry})), points)
	if _, err := reg.Dispatch(ctx, "redeemReward", json.RawMessage(`{"id":"reward-2"}`)); err == nil || !strings.Contains(err.Error(), "costs 5000 points; choose the customer") {
		t.Fatalf("a reward with a points cost must not be redeemed for free; err = %v", err)
	}
	req := json.RawMessage(`{"id":"reward-2","customer_id":"customer-1"}`)
	if _, err := reg.Dispatch(ctx, "redeemReward", req); err == nil || !strings.Contains(err.Error(), "insufficient") {
		t.Fatalf("an insufficient balance must prevent redemption; err = %v", err)
	}
	row, err := repo.Get(ctx, "LoyaltyReward", "reward-2")
	if err != nil || row["status"] != "available" {
		t.Fatalf("reward after failed debit = %#v, %v", row, err)
	}
	points.err = nil
	out, err := reg.Dispatch(ctx, "redeemReward", req)
	if err != nil || out.(map[string]any)["status"] != "redeemed" {
		t.Fatalf("reward after successful debit = %#v, %v", out, err)
	}
	if points.ref != "LOYALTY_REWARD/reward-2" || points.customer != "customer-1" || points.cost != 5000 {
		t.Fatalf("incorrect debit: %+v", points)
	}
	points.ref = ""
	if _, err := reg.Dispatch(ctx, "redeemReward", req); err == nil || points.ref != "" {
		t.Fatalf("a redeemed reward cannot debit again: %+v, %v", points, err)
	}
}

func TestRedeemRewardChecksExpiry(t *testing.T) {
	svc := loyaltyDomainWithStubs(t)
	expired := map[string]any{"id": "reward-1", "name": "Coffee", "status": "available", "expires_at": time.Now().UTC().Add(-time.Minute)}
	if err := svc.RedeemReward(context.Background(), expired, "", nil); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired reward redemption = %v", err)
	}
	if expired["status"] != "available" || expired["redeemed_at"] != nil {
		t.Fatalf("expired reward mutated: %#v", expired)
	}
	future := map[string]any{"id": "reward-1", "name": "Coffee", "status": "available", "expires_at": time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}
	if err := svc.RedeemReward(context.Background(), future, "", nil); err != nil || future["status"] != "redeemed" || future["redeemed_at"] == nil {
		t.Fatalf("future reward redemption = %#v, %v", future, err)
	}
}

func TestRejectLoyaltyLedgerAmountChange(t *testing.T) {
	for _, tt := range []struct {
		patch   map[string]any
		wantErr bool
	}{
		{map[string]any{"status": "awarded", "awarded_at": "2026-09-25T00:00:00Z"}, false},
		{map[string]any{"notes": "fixed typo"}, false},
		{map[string]any{"points": 99999.0}, true},
		{map[string]any{"balance_after": 1.0}, true},
		{map[string]any{"reference_id": "sale-9"}, true},
	} {
		if err := RejectLoyaltyLedgerAmountChange(context.Background(), tt.patch); (err != nil) != tt.wantErr {
			t.Fatalf("patch %v: err = %v, wantErr %v", tt.patch, err, tt.wantErr)
		}
	}
}

func TestPointsOutstandingCountsEveryActiveAccount(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	for i := range 250 {
		repo.Seed("LoyaltyAccount", map[string]any{
			"id": fmt.Sprintf("acc-%d", i), "status": "active", "total_points": 10.0,
			"tenant_id": tenant.FromContext(ctx).TenantID,
		})
	}
	repo.Seed("LoyaltyAccount", map[string]any{
		"id": "acc-off", "status": "suspended", "total_points": 9000.0,
		"tenant_id": tenant.FromContext(ctx).TenantID,
	})
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewDomain(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry})), nil)
	out, err := reg.Dispatch(ctx, "getLoyaltyPointsOutstanding", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(pointsOutstanding).Points; got != 2500 {
		t.Fatalf("outstanding = %v, want 2500 over the 250 active accounts", got)
	}
}
