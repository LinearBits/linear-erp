package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

const (
	saleReferenceType       = "SALE"
	saleVoidTransactionType = "VOID"
)

// ReverseSale takes back the points a voided sale earned and returns the
// points it redeemed, then writes one VOID ledger row for the sale. The VOID
// row makes a retry a no-op and stops AwardPoints from crediting the sale later.
func (s *DefaultService) ReverseSale(ctx context.Context, tenantID, customerID, saleID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReverseSale")
	defer span.End()
	if strings.TrimSpace(customerID) == "" || strings.TrimSpace(saleID) == "" {
		return apperr.Validation("customer_id and sale_id are required")
	}
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.reverse_scope_resolution_failed", "reverse_sale", err)
	}
	tenantID = resolved.TenantID
	companyID := resolved.CompanyID

	reverse := func(ctx context.Context) error {
		// Lock first so a concurrent return of the same sale cannot be counted
		// by neither or both of the two reversals.
		account, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil {
			return err
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, saleVoidTransactionType, saleReferenceType, saleID)
		if err != nil {
			return err
		}
		if existing != nil {
			return nil
		}
		earned, redeemed, err := s.repo.SumSalePoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		// What returns of this sale already took back or gave back is not
		// moved again.
		reversed, restored, err := s.repo.SumSaleReturnPoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		earned = max(earned-reversed, 0)
		redeemed = max(redeemed-restored, 0)
		var accountID string
		var oldBalance, newBalance float64
		if account != nil {
			accountID = account.ID
			oldBalance = account.TotalPoints
			newBalance = oldBalance
		}
		if earned > 0 || redeemed > 0 {
			accountID, newBalance, err = s.repo.ReverseAtomic(ctx, tenantID, companyID, customerID, earned, redeemed)
			if errors.Is(err, types.ErrRedeemNotApplied) {
				return fmt.Errorf("sale %s has loyalty movements but no account to reverse: %w", saleID, err)
			}
			if err != nil {
				return err
			}
		}
		// The balance stops at zero: when the customer already spent the
		// earned points, the row records what was taken, as a return's does.
		points, notes := redeemed-earned, "Sale voided"
		if applied := roundPoints(newBalance - oldBalance); applied != roundPoints(points) {
			notes = fmt.Sprintf("Sale voided; %.4f points not reversed (insufficient balance)", applied-points)
			points = applied
		}
		now := time.Now().UTC()
		return s.repo.AddLedgerEntry(ctx, &types.LoyaltyLedger{
			BaseModel: store.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			AccountID:       accountID,
			CustomerID:      customerID,
			TransactionType: saleVoidTransactionType,
			Points:          points,
			BalanceAfter:    newBalance,
			ReferenceType:   saleReferenceType,
			ReferenceID:     saleID,
			Notes:           notes,
		})
	}
	if err := s.withTx(ctx, reverse); err != nil {
		return logLoyaltyInfraError(ctx, "loyalty.reverse_transaction_failed", "reverse_sale", "transaction", err,
			slog.String("customer_id_hash", logging.EventID(customerID)),
		)
	}
	return nil
}

const (
	returnReferenceType          = "RETURN"
	returnTransactionType        = "RETURN"
	returnRestoreTransactionType = "RETURN_RESTORE"
)

// ReturnPointsToReverse is the share of a sale's earned (or redeemed) points a
// return moves: points × returnedShare, capped at what earlier returns left,
// rounded to the ledger's 4 decimal places.
func ReturnPointsToReverse(earned, alreadyReversed, returnedShare float64) float64 {
	if earned <= 0 || returnedShare <= 0 {
		return 0
	}
	returnedShare = min(returnedShare, 1)
	remaining := earned - alreadyReversed
	if remaining <= 0 {
		return 0
	}
	return roundPoints(min(earned*returnedShare, remaining))
}

// ReverseReturn settles a completed return against the points of the sale it
// refunds, in one transaction on the row-locked account:
//   - redeemed points are given back pro rata when restoreRedeemed (the caller
//     decides: points that paid as a tender come back as money through the
//     refund, points that bought a discount do not) — a RETURN_RESTORE row;
//   - earned points are taken back pro rata — a RETURN row.
//
// Both rows reference RETURN/<returnID> with transaction_id = the sale, so a
// redelivered event is a no-op, and both are capped by what earlier returns of
// the sale already moved. A return of a sale whose earn has not landed yet
// writes no RETURN row; the sale's earn replays its returns (see the
// SaleCreated subscriber). The balance never goes negative: when the customer
// already spent the points only the balance is taken and the shortfall is noted.
func (s *DefaultService) ReverseReturn(ctx context.Context, tenantID, customerID, saleID, returnID string, returnedShare float64, restoreRedeemed bool) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReverseReturn")
	defer span.End()
	if math.IsNaN(returnedShare) || math.IsInf(returnedShare, 0) {
		return apperr.Validation("returned share must be finite")
	}
	if strings.TrimSpace(customerID) == "" || strings.TrimSpace(saleID) == "" || strings.TrimSpace(returnID) == "" {
		return apperr.Validation("customer_id, sale_id and return_id are required")
	}
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.return_scope_resolution_failed", "reverse_return", err)
	}
	tenantID = resolved.TenantID
	companyID := resolved.CompanyID

	reverse := func(ctx context.Context) error {
		acc, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil || acc == nil {
			return err
		}
		voided, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, saleVoidTransactionType, saleReferenceType, saleID)
		if err != nil || voided != nil {
			return err
		}
		earned, redeemed, err := s.repo.SumSalePoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		reversed, restored, err := s.repo.SumSaleReturnPoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		accountID, balance := acc.ID, acc.TotalPoints
		now := time.Now().UTC()
		record := func(txType string, points float64, notes string) error {
			return s.repo.AddLedgerEntry(ctx, &types.LoyaltyLedger{
				BaseModel: store.BaseModel{
					ID:        uuid.New().String(),
					TenantID:  tenantID,
					CompanyID: companyID,
					CreatedAt: now,
					UpdatedAt: now,
				},
				AccountID:       accountID,
				CustomerID:      customerID,
				TransactionType: txType,
				Points:          points,
				BalanceAfter:    balance,
				ReferenceType:   returnReferenceType,
				ReferenceID:     returnID,
				TransactionID:   saleID,
				Notes:           notes,
			})
		}
		done := func(txType string) (bool, error) {
			row, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, txType, returnReferenceType, returnID)
			if err == nil && row != nil && row.TransactionID != saleID {
				return false, apperr.Conflict("return reference belongs to a different sale")
			}
			return row != nil, err
		}

		// Restore before reversing, so points given back can cover the earn
		// the return takes back.
		if restoreRedeemed {
			already, err := done(returnRestoreTransactionType)
			if err != nil {
				return err
			}
			if give := ReturnPointsToReverse(redeemed, restored, returnedShare); !already && give > 0 {
				if accountID, balance, err = s.repo.ReverseAtomic(ctx, tenantID, companyID, customerID, 0, give); err != nil {
					return err
				}
				if err := record(returnRestoreTransactionType, give, "Redeemed points restored for return"); err != nil {
					return err
				}
			}
		}

		already, err := done(returnTransactionType)
		if err != nil || already {
			return err
		}
		target := ReturnPointsToReverse(earned, reversed, returnedShare)
		if target <= 0 {
			return nil
		}
		applied := roundPoints(min(target, max(balance, 0)))
		if applied > 0 {
			if accountID, balance, err = s.repo.ReverseAtomic(ctx, tenantID, companyID, customerID, applied, 0); err != nil {
				return err
			}
		}
		notes := "Points reversed for return"
		if applied < target {
			notes = fmt.Sprintf("Points reversed for return; %.4f points not reversed (insufficient balance)", target-applied)
		}
		return record(returnTransactionType, -applied, notes)
	}
	if err := s.withTx(ctx, reverse); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		return logLoyaltyInfraError(ctx, "loyalty.return_reverse_failed", "reverse_return", "transaction", err,
			slog.String("customer_id_hash", logging.EventID(customerID)),
		)
	}
	return nil
}

// RestoreReturnPoints gives back up to points of the points a sale redeemed
// as a tender, for a return that refunds that tender portion as points. It is
// a RETURN_RESTORE row (reference RETURN/<returnID>, transaction_id = sale):
// the balance and total_redeemed move back, total_earned — the tier basis —
// does not. Capped by what the sale redeemed less what earlier returns
// restored, idempotent per return; reports the points actually given back.
func (s *DefaultService) RestoreReturnPoints(ctx context.Context, tenantID, customerID, saleID, returnID string, points float64) (float64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RestoreReturnPoints")
	defer span.End()
	if strings.TrimSpace(customerID) == "" || strings.TrimSpace(saleID) == "" || strings.TrimSpace(returnID) == "" {
		return 0, apperr.Validation("customer_id, sale_id and return_id are required")
	}
	if !validPointAmount(points) {
		return 0, apperr.Validation("points must be finite and greater than zero")
	}
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return 0, loyaltyScopeError(ctx, "loyalty.restore_scope_resolution_failed", "restore_return_points", err)
	}
	tenantID = resolved.TenantID
	companyID := resolved.CompanyID

	var given float64
	restore := func(ctx context.Context) error {
		acc, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil {
			return err
		}
		if acc == nil {
			return apperr.Validation("the customer has no active loyalty account to give the points back to")
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, returnRestoreTransactionType, returnReferenceType, returnID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.TransactionID != saleID {
				return apperr.Conflict("return reference belongs to a different sale")
			}
			given = math.Abs(existing.Points)
			return nil
		}
		voided, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, saleVoidTransactionType, saleReferenceType, saleID)
		if err != nil {
			return err
		}
		if voided != nil {
			return apperr.Conflict("voided sale cannot restore redeemed points")
		}
		_, redeemed, err := s.repo.SumSalePoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		_, restored, err := s.repo.SumSaleReturnPoints(ctx, tenantID, companyID, customerID, saleID)
		if err != nil {
			return err
		}
		give := roundPoints(min(points, redeemed-restored))
		if give <= 0 {
			return nil
		}
		accountID, balance, err := s.repo.ReverseAtomic(ctx, tenantID, companyID, customerID, 0, give)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := s.repo.AddLedgerEntry(ctx, &types.LoyaltyLedger{
			BaseModel: store.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			AccountID:       accountID,
			CustomerID:      customerID,
			TransactionType: returnRestoreTransactionType,
			Points:          give,
			BalanceAfter:    balance,
			ReferenceType:   returnReferenceType,
			ReferenceID:     returnID,
			TransactionID:   saleID,
			Notes:           "Redeemed points refunded for return",
		}); err != nil {
			return err
		}
		given = give
		return nil
	}
	if err := s.withTx(ctx, restore); err != nil {
		if apperr.IsClientStatus(err) {
			return 0, err
		}
		return 0, logLoyaltyInfraError(ctx, "loyalty.restore_return_points_failed", "restore_return_points", "transaction", err,
			slog.String("customer_id_hash", logging.EventID(customerID)),
		)
	}
	return given, nil
}
