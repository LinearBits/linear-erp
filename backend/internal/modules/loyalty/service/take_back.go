package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// takeBackTransactionType records a correction as a void of earned points:
// the points leave the balance and the customer's lifetime earnings, so tier
// standing follows the corrected figure (a redemption would count as spend).
const takeBackTransactionType = "VOID"

// TakeBackPoints corrects points awarded by mistake. It refuses more than the
// balance holds, and a retry with the same reference does nothing more.
func (s *DefaultService) TakeBackPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.TakeBackPoints")
	defer span.End()
	var err error
	if points, err = normalizePointAmount(points); err != nil {
		return err
	}
	referenceType, referenceID = canonicalLoyaltyReference(referenceType, referenceID)
	if referenceType == "" || referenceID == "" {
		return apperr.Validation("taking points back needs reference_type and reference_id")
	}
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.take_back_scope_resolution_failed", "take_back_points", err)
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID

	takeBack := func(ctx context.Context) error {
		account, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil {
			return err
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, takeBackTransactionType, referenceType, referenceID)
		if err != nil {
			return err
		}
		if existing != nil {
			if !sameRecordedPoints(existing.Points, -points) {
				return apperr.Conflict("this reference already took back a different number of points")
			}
			return nil
		}
		if account == nil || roundPoints(account.TotalPoints) < roundPoints(points) {
			return apperr.Validation("the customer's balance is smaller than the points to take back")
		}
		accountID, newBalance, err := s.repo.ReverseAtomic(ctx, tenantID, companyID, customerID, points, 0)
		if errors.Is(err, types.ErrRedeemNotApplied) {
			return apperr.Validation("the customer's loyalty account is not active")
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		return s.repo.AddLedgerEntry(ctx, &types.LoyaltyLedger{
			BaseModel:       store.BaseModel{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
			AccountID:       accountID,
			CustomerID:      customerID,
			TransactionType: takeBackTransactionType,
			Points:          -points,
			BalanceAfter:    newBalance,
			ReferenceType:   referenceType,
			ReferenceID:     referenceID,
			Notes:           "Points taken back",
		})
	}
	if err := s.withTx(ctx, takeBack); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		return logLoyaltyInfraError(ctx, "loyalty.take_back_transaction_failed", "take_back_points", "transaction", err)
	}
	return nil
}
