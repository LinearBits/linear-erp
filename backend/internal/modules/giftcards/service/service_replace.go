package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cardReplacementReference links a replaced card's VOID row and its
// replacement's ISSUE row to each other.
const cardReplacementReference = "CARD_REPLACEMENT"

const maxReplaceReasonLen = 200

// ReplaceCard moves a lost, stolen or damaged card's balance to a new card
// (new number and PIN) and cancels the old one. The liability is unchanged,
// so nothing is posted to the ledger accounts. Managers only.
func (s *DefaultService) ReplaceCard(ctx context.Context, tenantID string, req types.ReplaceCardRequest) (*types.ReplaceCardResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ReplaceCard")
	defer span.End()
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(scope.CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	if strings.TrimSpace(req.CardID) == "" {
		return nil, apperr.Validation("gift card id is required")
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) > maxReplaceReasonLen {
		return nil, apperr.Validation("the reason is too long")
	}
	if err := s.requireManager(ctx, "replacing a gift card needs a manager"); err != nil {
		return nil, err
	}
	card, err := s.findCard(ctx, tenantID, companyID, strings.TrimSpace(req.CardID))
	if err != nil {
		return nil, err
	}

	var result *types.ReplaceCardResult
	replace := func(ctx context.Context) error {
		old, err := s.repo.LockByID(ctx, tenantID, card.ID)
		if err != nil {
			return err
		}
		if old == nil {
			return apperr.NotFound("GiftCard", "")
		}
		now := s.now().UTC()
		switch {
		case !strings.EqualFold(old.Status, "ACTIVE"):
			return apperr.Validation("only an active gift card can be replaced; this one is " + strings.ToLower(old.Status))
		case cardExpired(old.ExpiresAt, now, s.companyLocation(ctx, tenantID, old.CompanyID)):
			return apperr.Validation("the gift card has expired, so it cannot be replaced")
		}
		amount := money.Round(old.CurrentBalance, money.Decimals(old.Currency))
		if amount <= 0 {
			return apperr.Validation("the gift card has no balance to move; cancel it instead")
		}
		notes := "Replaces card " + maskCode(old.Code)
		if reason != "" {
			notes += " (" + reason + ")"
		}
		card, pin, err := s.issueNewCard(ctx, tenantID, companyID, newCardSpec{
			amount: amount, currency: old.Currency, customerID: old.CustomerID, issuedBy: scope.UserID,
			referenceType: cardReplacementReference, referenceID: old.ID, notes: notes, expiresAt: old.ExpiresAt,
		}, now)
		if err != nil {
			return err
		}
		was := *old
		newBalance, _, err := s.repo.VoidFundingAtomic(ctx, tenantID, old.ID, amount, true)
		if err != nil {
			return err
		}
		voidNotes := "Replaced by card " + maskCode(card.Code)
		if reason != "" {
			voidNotes += " (" + reason + ")"
		}
		if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
			Base:            types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
			GiftCardID:      old.ID,
			TransactionType: "VOID",
			Amount:          -amount,
			BalanceAfter:    newBalance,
			ReferenceType:   cardReplacementReference,
			ReferenceID:     card.ID,
			Notes:           voidNotes,
		}); err != nil {
			return err
		}
		if err := s.announceCard(ctx, was); err != nil {
			return err
		}
		result = &types.ReplaceCardResult{Replaced: old, Card: card, PIN: pin}
		return nil
	}
	if err := s.withTx(ctx, replace); err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		if errors.Is(err, types.ErrVoidNotApplied) {
			return nil, apperr.Conflict("the gift card's balance changed while replacing it; try again")
		}
		return nil, logGiftCardInfraError(ctx, "giftcards.replace_failed", "replace_card", "issue_and_cancel", err)
	}
	return result, nil
}
