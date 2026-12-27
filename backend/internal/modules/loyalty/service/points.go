package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/loyaltyprogram"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

func (s *DefaultService) AwardPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.AwardPoints")

	// Idempotency: if an award for this exact (customer, reference) tuple already
	// exists, a retry must not credit points again.
	defer span.End()
	var err error
	if points, err = normalizePointAmount(points); err != nil {
		return err
	}
	// The reference is the idempotency key: a retry must not credit twice.
	referenceType, referenceID = canonicalLoyaltyReference(referenceType, referenceID)
	if referenceType == "" || referenceID == "" {
		return apperr.Validation("a points award needs reference_type and reference_id")
	}

	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.award_scope_resolution_failed", "award_points", err)
	}
	tenantID = resolved.TenantID
	companyID := resolved.CompanyID

	now := time.Now().UTC()
	loggedTxErr := false
	logAwardErr := func(ctx context.Context, event, step string, err error, attrs ...slog.Attr) error {
		loggedTxErr = true
		return logLoyaltyInfraError(ctx, event, "award_points", step, err, attrs...)
	}

	// award credits the account and records the ledger entry. The account
	// credit uses an atomic conditional UPDATE (total_points = total_points + $1)
	// so concurrent/retried awards cannot lose updates; on first award the row
	// does not exist yet, so we fall back to creating it. Wrapping both the
	// account write and the ledger insert in one transaction keeps the balance
	// and audit trail consistent — neither can exist without the other.
	award := func(ctx context.Context) error {
		// Serialise with ReverseSale/ReverseReturn, which lock the account
		// before reading the sale's rows.
		account, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil {
			return logAwardErr(ctx, "loyalty.award_account_lock_failed", "lock_account", err,
				slog.String("customer_id_hash", logging.EventID(customerID)),
			)
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "EARN", referenceType, referenceID)
		if err != nil {
			return logAwardErr(
				ctx, "loyalty.award_reference_lookup_failed", "lookup_reference", err,
				slog.String("customer_id_hash", logging.EventID(customerID)),
				slog.String("reference_type", referenceType),
				slog.String("reference_id_hash", logging.EventID(referenceID)),
			)
		}
		// A voided sale's or invoice's earn can arrive after its void (subscribers
		// run asynchronously); the VOID row blocks it.
		if (strings.EqualFold(referenceType, saleReferenceType) || strings.EqualFold(referenceType, invoiceReferenceType)) && referenceID != "" {
			voided, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, saleVoidTransactionType, referenceType, referenceID)
			if err != nil {
				return logAwardErr(ctx, "loyalty.award_void_lookup_failed", "lookup_void", err,
					slog.String("customer_id_hash", logging.EventID(customerID)),
				)
			}
			if voided != nil {
				return nil
			}
		}
		if existing != nil {
			if !sameRecordedPoints(existing.Points, points) {
				return apperr.Conflict("this reference already awarded a different number of points")
			}
			return nil
		}
		if account != nil && !strings.EqualFold(strings.TrimSpace(account.Status), "active") {
			return apperr.Validation("loyalty account is not active")
		}

		accountID, newBalance, err := s.repo.AwardAtomic(ctx, tenantID, companyID, customerID, "", points)
		if err != nil {
			if !errors.Is(err, types.ErrRedeemNotApplied) {
				return logAwardErr(
					ctx, "loyalty.award_account_update_failed", "award_points_atomic", err,
					slog.String("customer_id_hash", logging.EventID(customerID)),
				)
			}
			// No existing account: create one seeded with this award.
			acc := &types.LoyaltyAccount{
				BaseModel: store.BaseModel{
					ID:        uuid.New().String(),
					TenantID:  tenantID,
					CompanyID: companyID,
					CreatedAt: now,
					UpdatedAt: now,
				},
				CustomerID:  customerID,
				Status:      "active",
				TotalPoints: points,
				TotalEarned: points,
				Tier:        defaultLoyaltyTier,
			}
			createdID, createdBalance, err := s.repo.CreateAccount(ctx, acc)
			if err != nil {
				if errors.Is(err, types.ErrInactiveAccount) {
					return apperr.Validation("loyalty account is not active")
				}
				if apperr.IsClientStatus(err) {
					return err
				}
				return logAwardErr(
					ctx, "loyalty.award_account_create_failed", "create_account", err,
					slog.String("customer_id_hash", logging.EventID(customerID)),
				)
			}
			// CreateAccount upserts: on a concurrent first-award it returns the
			// surviving account's id and merged balance, not the local uuid.
			accountID = createdID
			newBalance = createdBalance
		}

		ledger := &types.LoyaltyLedger{
			BaseModel: store.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			AccountID:       accountID,
			CustomerID:      customerID,
			TransactionType: "EARN",
			Points:          points,
			BalanceAfter:    newBalance,
			ReferenceType:   referenceType,
			ReferenceID:     referenceID,
			Notes:           "Points awarded",
		}
		if err := s.repo.AddLedgerEntry(ctx, ledger); err != nil {
			return logAwardErr(
				ctx, "loyalty.award_ledger_entry_failed", "write_ledger", err,
				slog.String("account_id", accountID),
				slog.String("customer_id_hash", logging.EventID(customerID)),
			)
		}
		return nil
	}

	if err := s.withTx(ctx, award); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		if !loggedTxErr {
			return logLoyaltyInfraError(ctx, "loyalty.award_transaction_failed", "award_points", "transaction", err)
		}
		return err
	}
	return nil
}

func (s *DefaultService) RedeemPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RedeemPoints")

	// Idempotency: if a redemption for this exact (customer, reference) tuple
	// already exists, a retry (timeout, double-click, at-least-once queue) must
	// not deduct points again. Return success without re-redeeming.
	defer span.End()
	var err error
	if points, err = normalizePointAmount(points); err != nil {
		return err
	}
	// The reference is the idempotency key: a retry must not deduct twice.
	referenceType, referenceID = canonicalLoyaltyReference(referenceType, referenceID)
	if referenceType == "" || referenceID == "" {
		return apperr.Validation("a points redemption needs reference_type and reference_id")
	}

	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return loyaltyScopeError(ctx, "loyalty.redeem_scope_resolution_failed", "redeem_points", err)
	}
	tenantID = resolved.TenantID
	companyID := resolved.CompanyID
	loggedTxErr := false
	logRedeemErr := func(ctx context.Context, event, step string, err error, attrs ...slog.Attr) error {
		loggedTxErr = true
		return logLoyaltyInfraError(ctx, event, "redeem_points", step, err, attrs...)
	}

	redeem := func(ctx context.Context) error {
		// The account lock serializes redemptions of one customer, so the
		// reference lookup below sees a concurrent retry's committed row.
		account, err := s.repo.GetAccountForUpdate(ctx, tenantID, companyID, customerID)
		if err != nil {
			return logRedeemErr(ctx, "loyalty.redeem_account_lock_failed", "lock_account", err,
				slog.String("customer_id_hash", logging.EventID(customerID)),
			)
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, companyID, customerID, "REDEEM", referenceType, referenceID)
		if err != nil {
			return logRedeemErr(
				ctx, "loyalty.redeem_reference_lookup_failed", "lookup_reference", err,
				slog.String("customer_id_hash", logging.EventID(customerID)),
				slog.String("reference_type", referenceType),
				slog.String("reference_id_hash", logging.EventID(referenceID)),
			)
		}
		if existing != nil {
			if !sameRecordedPoints(existing.Points, -points) {
				return apperr.Conflict("this reference already redeemed a different number of points")
			}
			return nil
		}
		if account != nil {
			rate, err := loyaltyprogram.RedemptionRate(ctx, s.Repo(), tenantID, companyID)
			if err != nil {
				return logRedeemErr(ctx, "loyalty.redeem_rate_lookup_failed", "lookup_program", err)
			}
			if err := validateLoyaltyRedemptionPolicy(ctx, customerID, points, points*rate, account.TotalPoints, account.Tier); err != nil {
				return err
			}
		}

		// Atomic conditional deduction: deduct only if the balance is sufficient.
		// A single row-level UPDATE makes concurrent/retried redemptions safe — two
		// callers can no longer both succeed against the same points (double-spend).
		accountID, newBalance, err := s.repo.RedeemAtomic(ctx, tenantID, companyID, customerID, points)
		if err != nil {
			if errors.Is(err, types.ErrRedeemNotApplied) {
				return apperr.Validation("insufficient points balance or loyalty account is not active")
			}
			return logRedeemErr(
				ctx, "loyalty.redeem_account_update_failed", "redeem_points_atomic", err,
				slog.String("customer_id_hash", logging.EventID(customerID)),
			)
		}

		// Add ledger entry
		ledger := &types.LoyaltyLedger{
			BaseModel: store.BaseModel{
				ID:        uuid.New().String(),
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: time.Now().UTC(),
				UpdatedAt: time.Now().UTC(),
			},
			AccountID:       accountID,
			CustomerID:      customerID,
			TransactionType: "REDEEM",
			Points:          -points,
			BalanceAfter:    newBalance,
			ReferenceType:   referenceType,
			ReferenceID:     referenceID,
			Notes:           "Points redeemed",
		}
		if err := s.repo.AddLedgerEntry(ctx, ledger); err != nil {
			return logRedeemErr(
				ctx, "loyalty.redeem_ledger_entry_failed", "write_ledger", err,
				slog.String("account_id", accountID),
				slog.String("customer_id_hash", logging.EventID(customerID)),
			)
		}
		return nil
	}

	if err := s.withTx(ctx, redeem); err != nil {
		if apperr.IsClientStatus(err) {
			return err
		}
		if !loggedTxErr {
			return logLoyaltyInfraError(ctx, "loyalty.redeem_transaction_failed", "redeem_points", "transaction", err)
		}
		return err
	}
	return nil
}

const loyaltyValidateRedemptionLogicKey = "loyalty.validate_redemption"

// validateLoyaltyRedemptionPolicy asks the redemption rule about points that
// are worth value in money.
func validateLoyaltyRedemptionPolicy(ctx context.Context, customerID string, pointsToRedeem, value, pointsBalance float64, tier string) error {
	r, ok := logicinvoke.ResolveOptional(ctx, loyaltyValidateRedemptionLogicKey, map[string]any{
		"customer_id":      customerID,
		"points_to_redeem": pointsToRedeem,
		"points_balance":   pointsBalance,
		"redemption_value": value,
		"customer_tier":    ruleTier(tier),
	})
	if !ok || !r.UsedLogic {
		return nil
	}
	if r.Error != "" || len(r.Output) == 0 {
		return logicinvoke.Refused(ctx, loyaltyValidateRedemptionLogicKey,
			apperr.Validation("the rule about spending points gave no answer, so none can be spent. Try again, or correct the rule"))
	}
	if valid, found := logicinvoke.BoolOutput(r.Output, "valid"); found && !valid {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			reason = "these points cannot be spent: the rule about spending points does not allow it"
		}
		return logicinvoke.Refused(ctx, loyaltyValidateRedemptionLogicKey, apperr.Validation(reason))
	}
	return nil
}
