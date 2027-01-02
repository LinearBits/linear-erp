package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestNormalizeLoyaltyRewardRejectsNonFinitePointsCost(t *testing.T) {
	ctx := context.Background()
	for _, cost := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1} {
		create := map[string]any{"name": "Free Coffee", "points_cost": cost}
		if err := NormalizeLoyaltyRewardCreate(ctx, create); err == nil {
			t.Fatalf("NormalizeLoyaltyRewardCreate accepted points_cost=%v", cost)
		}
		update := map[string]any{"points_cost": cost}
		if err := NormalizeLoyaltyRewardUpdate(ctx, update); err == nil {
			t.Fatalf("NormalizeLoyaltyRewardUpdate accepted points_cost=%v", cost)
		}
	}
}

func TestGuardLoyaltyRewardUpdatePartialPatchOnRedeemedReward(t *testing.T) {
	ctx := context.Background()
	stored := map[string]any{
		"status":      "redeemed",
		"points_cost": 100.0,
		"redeemed_at": "2026-01-01T00:00:00Z",
	}
	if err := GuardLoyaltyRewardUpdate(ctx, map[string]any{"description": "updated note"}, stored); err != nil {
		t.Fatalf("partial update on redeemed reward failed: %v", err)
	}
	if err := GuardLoyaltyRewardUpdate(ctx, map[string]any{"points_cost": 50.0}, stored); err == nil {
		t.Fatal("expected points_cost change on redeemed reward to fail")
	}
	if err := GuardLoyaltyRewardUpdate(ctx, map[string]any{"redeemed_at": "2026-02-02T00:00:00Z"}, stored); err == nil {
		t.Fatal("expected redeemed_at change to fail")
	}
}

func TestRuledTierAndMoveToTierTrimWhitespaceAndSkipBlank(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	writtenRule{source: "company", output: map[string]any{"multiplier": 1.0, "tier": " gold "}, texts: []string{"silver", "gold"}}.register(t)
	if got := ruledTier(ctx, "Silver", "  gold  "); got != "gold" {
		t.Fatalf("ruledTier = %q, want %q", got, "gold")
	}
	if got := ruledTier(ctx, "Gold", "  gold  "); got != "" {
		t.Fatalf("ruledTier same tier = %q, want empty", got)
	}
	if got := ruledTier(ctx, "Silver", "   "); got != "" {
		t.Fatalf("ruledTier blank = %q, want empty", got)
	}

	repo := &tierRepository{account: &types.LoyaltyAccount{BaseModel: store.BaseModel{ID: "acc-1"}, CustomerID: "cust-1", Status: "active", Tier: "Bronze"}}
	svc := serviceOver(repo)
	if err := svc.MoveToTier(ctx, "t1", "cust-1", "   "); err != nil {
		t.Fatalf("MoveToTier blank: %v", err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("expected no tier save for blank tier, got %v", repo.saved)
	}
}

func TestQuoteEarnClampsNegativeAndIgnoresNonFiniteFixedPoints(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	writtenRule{source: "company", output: map[string]any{"multiplier": 1.0, "points_earned": -25.0, "points_fixed": true}}.register(t)
	if q := quoteEarn(ctx, "cust-1", 1, "Bronze", 0, 50, "pos"); q.Points != 0 {
		t.Fatalf("negative fixed points = %v, want 0", q.Points)
	}
	writtenRule{source: "company", output: map[string]any{"multiplier": 1.0, "points_earned": math.NaN(), "points_fixed": true}}.register(t)
	if q := quoteEarn(ctx, "cust-1", 1, "Bronze", 0, 50, "pos"); q.Points != 50 {
		t.Fatalf("NaN fixed points = %v, want fallback 50", q.Points)
	}
}

type restoreTrimRepo struct {
	types.Repository
	account      *types.LoyaltyAccount
	lastCustomer string
	lastSale     string
}

func (r *restoreTrimRepo) GetAccountForUpdate(_ context.Context, _, _, customerID string) (*types.LoyaltyAccount, error) {
	r.lastCustomer = customerID
	return r.account, nil
}

func (r *restoreTrimRepo) FindLedgerByReference(_ context.Context, _, _, _, _, _, _ string) (*types.LoyaltyLedger, error) {
	return nil, nil
}

func (r *restoreTrimRepo) SumSalePoints(_ context.Context, _, _, customerID, saleID string) (float64, float64, error) {
	r.lastCustomer = customerID
	r.lastSale = saleID
	return 0, 20, nil
}

func (r *restoreTrimRepo) SumSaleReturnPoints(context.Context, string, string, string, string) (float64, float64, error) {
	return 0, 0, nil
}

func (r *restoreTrimRepo) ReverseAtomic(context.Context, string, string, string, float64, float64) (string, float64, error) {
	return "acc-1", 10, nil
}

func (r *restoreTrimRepo) AddLedgerEntry(_ context.Context, entry *types.LoyaltyLedger) error {
	r.lastCustomer = entry.CustomerID
	r.lastSale = entry.TransactionID
	return nil
}

func TestRestoreReturnPointsTrimsIdentifiers(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := &restoreTrimRepo{account: &types.LoyaltyAccount{BaseModel: store.BaseModel{ID: "acc-1"}, CustomerID: "cust-1", Status: "active"}}
	svc := serviceOver(repo)
	given, err := svc.RestoreReturnPoints(ctx, "t1", " cust-1 ", " sale-1 ", " ret-1 ", 10)
	if err != nil {
		t.Fatalf("RestoreReturnPoints: %v", err)
	}
	if given != 10 || repo.lastCustomer != "cust-1" || repo.lastSale != "sale-1" {
		t.Fatalf("got given=%v customer=%q sale=%q", given, repo.lastCustomer, repo.lastSale)
	}
}
