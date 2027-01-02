package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecognizeReviewedBreakage posts only the company-currency balances the manager approved.
// A single ordered locking read fixes the candidate set before any journal is written.
func (s *DefaultService) RecognizeReviewedBreakage(ctx context.Context, tenantID string, review types.BreakageReview) (*types.BreakageResult, error) {
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	if err := s.requireManager(ctx, "recognizing expired gift card balances as income needs a manager"); err != nil {
		return nil, err
	}
	if review.Cards <= 0 || review.Amount <= 0 || math.IsNaN(review.Amount) || math.IsInf(review.Amount, 0) || strings.TrimSpace(review.Currency) == "" {
		return nil, apperr.Validation("review the expired card count, amount and currency before posting")
	}
	reviewCurrency := strings.ToUpper(strings.TrimSpace(review.Currency))
	var posted []types.GiftCard
	var result types.BreakageResult
	err = s.withTx(ctx, func(txCtx context.Context) error {
		currency, loc, err := s.repo.CompanyDefaults(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		currency = strings.ToUpper(strings.TrimSpace(currency))
		if loc == nil {
			loc = time.UTC
		}
		now := s.now()
		candidates, err := s.repo.LockBreakageCandidates(txCtx, tenantID, companyID, now)
		if err != nil {
			return err
		}
		posted = posted[:0]
		decimals := money.Decimals(currency)
		var total int64
		for _, card := range candidates {
			if breakageDue(&card, now, loc) && strings.EqualFold(strings.TrimSpace(card.Currency), currency) {
				posted = append(posted, card)
				total += money.ToMinor(card.CurrentBalance, decimals)
			}
		}
		amount := money.FromMinor(total, decimals)
		if len(posted) != review.Cards ||
			money.Round(review.Amount, decimals) != review.Amount ||
			money.ToMinor(review.Amount, decimals) != total ||
			currency != reviewCurrency {
			return apperr.Conflict("Expired gift card balances changed. Review the latest figures before recognizing income.")
		}
		for i := range posted {
			card := &posted[i]
			if err := s.postLockedBreakage(txCtx, tenantID, companyID, card, money.Round(card.CurrentBalance, decimals), now, loc); err != nil {
				return err
			}
		}
		result = types.BreakageResult{Currency: currency, Cards: int64(len(posted)), Amount: amount, Failed: []types.BreakageFailure{}, AsOf: now.UTC()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range posted {
		s.auditBreakage(ctx, "gift_card_breakage", &posted[i], posted[i].CurrentBalance)
	}
	return &result, nil
}
