package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type invalidPointsRepository struct{ types.Repository }

func (invalidPointsRepository) GetAccountForUpdate(context.Context, string, string, string) (*types.LoyaltyAccount, error) {
	return nil, errors.New("invalid points reached repository access")
}

func TestPointMutationsRejectNonFiniteValuesBeforeRepositoryAccess(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), invalidPointsRepository{}).(*DefaultService)
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	for _, operation := range []struct {
		name string
		run  func(float64) error
	}{
		{"award", func(points float64) error {
			return svc.AwardPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1")
		}},
		{"redeem", func(points float64) error {
			return svc.RedeemPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1")
		}},
		{"restore return", func(points float64) error {
			_, err := svc.RestoreReturnPoints(ctx, "tenant-1", "customer-1", "sale-1", "return-1", points)
			return err
		}},
		{"reverse return share", func(share float64) error {
			return svc.ReverseReturn(ctx, "tenant-1", "customer-1", "sale-1", "return-1", share, true)
		}},
	} {
		for _, value := range []struct {
			name   string
			points float64
		}{
			{"NaN", math.NaN()}, {"positive infinity", math.Inf(1)}, {"negative infinity", math.Inf(-1)},
		} {
			t.Run(operation.name+"/"+value.name, func(t *testing.T) {
				err := operation.run(value.points)
				if err == nil || !apperr.IsClientStatus(err) {
					t.Fatalf("non-finite points must fail validation before repository access, got %v", err)
				}
			})
		}
	}
}

func TestAwardAndRedeemUseLedgerPointPrecision(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	for _, tc := range []struct {
		name     string
		txType   string
		recorded float64
		run      func(*DefaultService, context.Context, float64) error
	}{
		{"award", "EARN", 0.0001, func(s *DefaultService, ctx context.Context, points float64) error {
			return s.AwardPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1")
		}},
		{"redeem", "REDEEM", -0.0001, func(s *DefaultService, ctx context.Context, points float64) error {
			return s.RedeemPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replay := &retryLedgerRepository{
				account: &types.LoyaltyAccount{Status: "active"},
				ledger:  &types.LoyaltyLedger{TransactionType: tc.txType, ReferenceType: "SALE", ReferenceID: "sale-1", Points: tc.recorded},
			}
			if err := tc.run(&DefaultService{repo: replay, txMgr: testutil.NoOpTxManager{}}, ctx, 0.00005); err != nil ||
				replay.awards != 0 || replay.redeems != 0 || replay.ledgerWrites != 0 {
				t.Fatalf("rounded replay err=%v awards=%d redeems=%d ledger writes=%d", err, replay.awards, replay.redeems, replay.ledgerWrites)
			}
			fresh := &retryLedgerRepository{account: &types.LoyaltyAccount{Status: "active"}}
			if err := tc.run(&DefaultService{repo: fresh, txMgr: testutil.NoOpTxManager{}}, ctx, 0.00005); err != nil ||
				fresh.writtenLedger == nil || fresh.writtenLedger.Points != tc.recorded {
				t.Fatalf("rounded write err=%v ledger=%+v", err, fresh.writtenLedger)
			}
		})
	}
}

func TestAwardAndRedeemRejectUnrepresentablePoints(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{}), invalidPointsRepository{}).(*DefaultService)
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	for _, points := range []float64{0.00001, 10000000000} {
		if err := svc.AwardPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1"); !apperr.IsBadRequest(err) {
			t.Fatalf("award %v returned %v, want validation", points, err)
		}
		if err := svc.RedeemPoints(ctx, "tenant-1", "customer-1", points, "SALE", "sale-1"); !apperr.IsBadRequest(err) {
			t.Fatalf("redeem %v returned %v, want validation", points, err)
		}
	}
}

type inactiveFirstAwardRepository struct{ retryLedgerRepository }

func (*inactiveFirstAwardRepository) AwardAtomic(context.Context, string, string, string, string, float64) (string, float64, error) {
	return "", 0, types.ErrRedeemNotApplied
}

func (*inactiveFirstAwardRepository) CreateAccount(context.Context, *types.LoyaltyAccount) (string, float64, error) {
	return "", 0, types.ErrInactiveAccount
}

func TestAwardRejectsAccountCreatedInactiveAfterInitialLookup(t *testing.T) {
	repo := &inactiveFirstAwardRepository{}
	svc := &DefaultService{repo: repo, txMgr: testutil.NoOpTxManager{}}
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	if err := svc.AwardPoints(ctx, "tenant-1", "customer-1", 5, "SALE", "sale-1"); !apperr.IsBadRequest(err) || repo.ledgerWrites != 0 {
		t.Fatalf("inactive account award err=%v ledger writes=%d", err, repo.ledgerWrites)
	}
}
