package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ChargeCardByID redeems amount from the card for the reference (a sale),
// inside the caller's transaction. The redemption token VerifyCard issued for
// the card after a correct PIN is spent with the charge, so a card is charged
// only after its PIN was entered; a retry of the same reference is a no-op.
func (s *DefaultService) ChargeCardByID(ctx context.Context, tenantID, cardID, redemptionToken string, amount float64, referenceType, referenceID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ChargeCardByID")
	defer span.End()
	if !validAmount(amount) {
		return apperr.Validation("charge amount must be greater than zero")
	}
	// The reference is the idempotency key: without it a retried charge (POS
	// timeout, double tap) would debit the card twice.
	referenceType, referenceID, err := requireReference(referenceType, referenceID, "gift card charge")
	if err != nil {
		return err
	}
	cardID = strings.TrimSpace(cardID)
	if cardID == "" {
		return apperr.Validation("gift card id is required")
	}
	redemptionToken = strings.TrimSpace(redemptionToken)
	if redemptionToken == "" {
		return errVerificationRequired(cardID)
	}
	tenantID, err = resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return apperr.Forbidden("gift card operations require company scope")
	}
	var card *types.GiftCard
	markExpired := false

	charge := func(ctx context.Context) error {
		// Idempotency: a retry (timeout, double-click, at-least-once queue) of a
		// charge for the same (card, reference) must not debit again. The
		// reference lock serializes concurrent retries, so the lookup sees the
		// first one's row instead of both debiting.
		if err := s.repo.LockKey(ctx, referenceLockKey(tenantID, companyID, referenceType, referenceID+"#"+cardID)); err != nil {
			return err
		}
		locked, err := s.repo.LockByID(ctx, tenantID, cardID)
		if err != nil {
			return err
		}
		if locked == nil {
			return apperr.NotFound("GiftCard", "")
		}
		card = locked
		if err := assertGiftCardCompanyScope(ctx, card); err != nil {
			return err
		}
		if err := s.requireBaseCurrency(ctx, tenantID, card); err != nil {
			return err
		}
		decimals := money.Decimals(card.Currency)
		if math.Abs(money.Round(amount, decimals)-amount) > 1e-9 {
			return apperr.Validation(fmt.Sprintf("a gift card charge must be a whole number of %s minor units", card.Currency))
		}
		existing, err := s.repo.FindLedgerByReference(ctx, tenantID, card.ID, "REDEEM", referenceType, referenceID)
		if err != nil {
			return err
		}
		if existing != nil {
			if !sameAmount(existing.Amount, amount, decimals) {
				return apperr.Conflict("this gift card was already charged a different amount for this reference")
			}
			return nil
		}
		now := s.now().UTC()
		expired, cutoff := s.expiryCheck(ctx, tenantID, card, now)
		if strings.ToUpper(strings.TrimSpace(card.Status)) != "ACTIVE" {
			return apperr.Validation(fmt.Sprintf("gift card is not active (status: %s)", card.Status))
		}
		if expired {
			markExpired = true
			return apperr.Validation("gift card is expired")
		}
		if card.CurrentBalance < amount {
			return apperr.Validation("insufficient gift card balance")
		}
		if _, err := approval.Consume(ctx, redemptionToken, tenantID, companyID, approval.Binding{
			Action: approval.ActionRedeemGiftCard, ResourceID: card.ID,
		}, now); err != nil {
			switch {
			case errors.Is(err, approval.ErrNonceClaim):
				return err
			case errors.Is(err, approval.ErrExpired):
				return apperr.Validation("the gift card check has expired; enter the card's PIN again").
					WithDetails(map[string]any{"reason": "gift_card_verification_expired", "resource_id": card.ID})
			default:
				return errVerificationRequired(card.ID)
			}
		}
		oldStatus := card.Status
		newBalance, newStatus, err := s.repo.ChargeAtomic(ctx, tenantID, card.ID, amount, cutoff)
		if err != nil {
			return err
		}
		card.CurrentBalance = newBalance
		card.Status = newStatus
		note := "Redeemed"
		if strings.TrimSpace(referenceType) != "" {
			note = "Redeemed (" + strings.TrimSpace(referenceType) + ")"
		}
		if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
			Base:            types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
			GiftCardID:      card.ID,
			TransactionType: "REDEEM",
			Amount:          -amount,
			BalanceAfter:    newBalance,
			ReferenceType:   referenceType,
			ReferenceID:     referenceID,
			Notes:           note,
		}); err != nil {
			return err
		}
		return s.publishCardEvent(rulehooks.Settled(ctx), events.GiftCardRedeemed, events.RecordUpdated, oldStatus, card, amount, referenceType, referenceID)
	}

	if err := s.withTx(ctx, charge); err != nil {
		if markExpired {
			s.markExpired(ctx, tenantID, card)
		}
		if errors.Is(err, types.ErrChargeNotApplied) {
			return apperr.Validation("gift card could not be charged (inactive, expired or insufficient balance)")
		}
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return err
		}
		return logGiftCardInfraError(
			ctx, "giftcards.charge_transaction_failed", "charge_card_by_id", "charge_and_write_ledger", err,
			slog.String("gift_card_id", cardID),
			slog.String("reference_type", referenceType),
			slog.String("reference_id_hash", logging.EventID(referenceID)),
		)
	}
	return nil
}

func errVerificationRequired(cardID string) error {
	return apperr.Forbidden("enter the gift card's PIN to redeem it").
		WithDetails(map[string]any{"reason": "gift_card_verification_required", "resource_id": cardID})
}

func (s *DefaultService) LoadCard(ctx context.Context, tenantID string, req types.LoadRequest) (*types.LoadResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LoadCard")
	defer span.End()
	if !validAmount(req.Amount) {
		return nil, apperr.Validation("load amount must be greater than zero")
	}
	referenceType, referenceID, err := requireReference(req.ReferenceType, req.ReferenceID, "gift card load")
	if err != nil {
		return nil, err
	}
	tenantID, err = resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(scope.CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	plan, err := s.resolveFunding(ctx, req.Funding)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.Code)
	var card *types.GiftCard
	var cardID string
	var decimals int
	var amount float64
	var out *types.LoadResult
	load := func(ctx context.Context) error {
		out = nil
		card = nil
		cardID = ""
		if err := s.repo.LockKey(ctx, referenceLockKey(tenantID, companyID, referenceType, referenceID)); err != nil {
			return err
		}
		var err error
		card, err = s.repo.GetByCode(ctx, tenantID, companyID, code)
		if err != nil {
			return err
		}
		if card == nil {
			return apperr.NotFound("GiftCard", "")
		}
		cardID = card.ID
		if err := assertGiftCardCompanyScope(ctx, card); err != nil {
			return err
		}
		if err := s.requireBaseCurrency(ctx, tenantID, card); err != nil {
			return err
		}
		decimals = money.Decimals(card.Currency)
		amount = money.Round(req.Amount, decimals)
		if amount <= 0 {
			return apperr.Validation("load amount must be greater than zero")
		}
		prior, err := s.repo.ListFundingForReference(ctx, tenantID, referenceType, referenceID, false)
		if err != nil {
			return err
		}
		if len(prior) > 0 {
			if len(prior) != 1 || prior[0].TransactionType != "LOAD" || prior[0].GiftCardID != card.ID {
				return apperr.Conflict("this top-up reference was already used for another gift card")
			}
			if !sameAmount(prior[0].Amount, amount, decimals) {
				return apperr.Conflict("this top-up reference was already used for a different amount")
			}
			if !plan.matchesLedger(prior[0], "Top-up", "") {
				return apperr.Conflict("this top-up reference was already used with different funding")
			}
			out = &types.LoadResult{Card: card, Idempotent: true}
			if current, err := s.repo.GetByID(ctx, tenantID, card.ID); err == nil && current != nil {
				out.Card = current
			}
			return nil
		}
		locked, err := s.repo.LockByID(ctx, tenantID, card.ID)
		if err != nil {
			return err
		}
		if locked == nil || locked.Code != card.Code {
			return apperr.NotFound("GiftCard", "")
		}
		status := strings.ToUpper(strings.TrimSpace(locked.Status))
		if status != "ACTIVE" && status != "EXHAUSTED" {
			return apperr.Validation(fmt.Sprintf("gift card is not eligible for load (status: %s)", locked.Status))
		}
		now := s.now().UTC()
		expired, cutoff := s.expiryCheck(ctx, tenantID, locked, now)
		if expired {
			return errGiftCardExpired
		}
		was := *locked
		newBalance, newStatus, err := s.repo.LoadAtomic(ctx, tenantID, locked.ID, amount, cutoff)
		if err != nil {
			return err
		}
		locked.CurrentBalance = newBalance
		locked.Status = newStatus
		if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
			Base:               types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
			GiftCardID:         locked.ID,
			TransactionType:    "LOAD",
			Amount:             amount,
			BalanceAfter:       newBalance,
			ReferenceType:      referenceType,
			ReferenceID:        referenceID,
			Notes:              plan.ledgerNote("Top-up"),
			FundingRequestHash: plan.requestHash(""),
		}); err != nil {
			return err
		}
		if err := s.announceCard(ctx, was); err != nil {
			return err
		}
		paymentID, journalID, err := s.recordFunding(ctx, tenantID, companyID, locked, amount, plan, "load",
			"giftcard-load:"+locked.ID+":"+referenceType+":"+referenceID)
		if err != nil {
			return err
		}
		out = &types.LoadResult{Card: locked, PaymentID: paymentID, JournalEntryID: journalID}
		return nil
	}

	if err := s.withTx(ctx, load); err != nil {
		if errors.Is(err, errGiftCardExpired) {
			if card != nil {
				s.markExpired(ctx, tenantID, card)
			}
			return nil, apperr.Validation("gift card is expired")
		}
		if pgerr.IsUniqueViolation(err) && card != nil {
			existing, lookupErr := s.repo.FindLedgerByReference(ctx, tenantID, cardID, "LOAD", referenceType, referenceID)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if existing != nil && sameAmount(existing.Amount, amount, decimals) && plan.matchesLedger(*existing, "Top-up", "") {
				out := &types.LoadResult{Card: card, Idempotent: true}
				if current, getErr := s.repo.GetByID(ctx, tenantID, cardID); getErr == nil && current != nil {
					out.Card = current
				}
				return out, nil
			}
			return nil, apperr.Conflict("gift card load collided with an existing unique record")
		}
		if errors.Is(err, types.ErrLoadNotApplied) {
			return nil, apperr.Validation("gift card could not be loaded (inactive or expired)")
		}
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, logGiftCardInfraError(
			ctx, "giftcards.load_transaction_failed", "load_card", "load_and_write_ledger", err,
			slog.String("gift_card_id", cardID),
			slog.String("reference_type", referenceType),
			slog.String("reference_id_hash", logging.EventID(referenceID)),
		)
	}
	if !out.Idempotent {
		s.auditFunding(ctx, "load", out.Card, amount, plan, out.PaymentID)
	}
	return out, nil
}

// errGiftCardExpired aborts a load transaction so the expiry flip can run
// after it (outside the rolled-back transaction).
var errGiftCardExpired = errors.New("gift card expired")

// sameAmount compares a ledger amount with an amount in minor units of the
// card currency (decimals).
func sameAmount(ledgerAmount, amount float64, decimals int) bool {
	if ledgerAmount < 0 {
		ledgerAmount = -ledgerAmount
	}
	return money.ToMinor(ledgerAmount, decimals) == money.ToMinor(amount, decimals)
}

// RefundCharges credits back every REDEEM recorded against the reference (a
// sale charges each card under "<saleID>" or "<saleID>:<cardID>"). Each charge
// gets one REFUND row with the same reference, so a retry skips it.
func (s *DefaultService) RefundCharges(ctx context.Context, tenantID, referenceType, referenceID string) (float64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RefundCharges")
	defer span.End()
	if strings.TrimSpace(referenceType) == "" || strings.TrimSpace(referenceID) == "" {
		return 0, apperr.Validation("refund reference is required")
	}
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return 0, apperr.Forbidden("gift card operations require company scope")
	}

	var restored float64
	refund := func(ctx context.Context) error {
		restored = 0
		if err := s.repo.LockKey(ctx, referenceLockKey(tenantID, scope.CompanyID, referenceType, referenceID+"#refund")); err != nil {
			return err
		}
		charges, err := s.repo.ListRedemptionsForReference(ctx, tenantID, referenceType, referenceID)
		if err != nil {
			return err
		}
		// Lock cards in deterministic order to avoid AB-BA deadlocks across
		// concurrent multi-card refunds.
		slices.SortFunc(charges, func(a, b types.GiftCardLedger) int {
			if c := strings.Compare(a.GiftCardID, b.GiftCardID); c != 0 {
				return c
			}
			return strings.Compare(a.ID, b.ID)
		})
		now := s.now().UTC()
		for _, charge := range charges {
			amount := charge.Amount
			if amount < 0 {
				amount = -amount
			}
			if amount <= 0 || charge.GiftCardID == "" {
				continue
			}
			existing, err := s.repo.FindLedgerByReference(ctx, tenantID, charge.GiftCardID, "REFUND", charge.ReferenceType, charge.ReferenceID)
			if err != nil {
				return err
			}
			if existing != nil {
				continue
			}
			was := types.GiftCard{Base: types.Base{ID: charge.GiftCardID}}
			// An archived card is locked under deleted_at IS NULL so it keeps
			// both its company-zone expiry check and true prior state.
			cutoff := now
			if card, err := s.lockGiftCardForUpdate(ctx, tenantID, was.ID, true); err != nil {
				return err
			} else if card != nil {
				was = *card
				_, cutoff = s.expiryCheck(ctx, tenantID, card, now)
			}
			newBalance, _, err := s.repo.RefundAtomic(ctx, tenantID, charge.GiftCardID, amount, cutoff)
			if err != nil {
				return err
			}
			if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
				Base: types.Base{
					ID:        uuid.New().String(),
					TenantID:  tenantID,
					CompanyID: scope.CompanyID,
					CreatedAt: now,
					UpdatedAt: now,
				},
				GiftCardID:      charge.GiftCardID,
				TransactionType: "REFUND",
				Amount:          amount,
				BalanceAfter:    newBalance,
				ReferenceType:   charge.ReferenceType,
				ReferenceID:     charge.ReferenceID,
				Notes:           "Refunded on sale void",
			}); err != nil {
				return err
			}
			if err := s.announceCard(rulehooks.Settled(ctx), was); err != nil {
				return err
			}
			restored = money.Round(restored+amount, money.MaxDecimals)
		}
		return nil
	}

	if err := s.withTx(ctx, refund); err != nil {
		// A cancelled or expired card can never be spent again: value put
		// back on it would be stranded. The goods go back through a return,
		// refunded in cash or store credit.
		if errors.Is(err, types.ErrRefundNotApplied) {
			return 0, apperr.Conflict("a gift card this sale charged is cancelled, expired or gone, so the sale cannot be voided; return the goods and refund in cash or store credit instead")
		}
		return 0, logGiftCardInfraError(
			ctx, "giftcards.refund_transaction_failed", "refund_charges", "refund_and_write_ledger", err,
			slog.String("reference_type", referenceType),
			slog.String("reference_id_hash", logging.EventID(referenceID)),
		)
	}
	return restored, nil
}
