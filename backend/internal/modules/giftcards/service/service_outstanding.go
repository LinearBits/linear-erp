package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cardExpired reports whether a card with this expiry can no longer be spent
// at now. An expiry stored at midnight (a date picked in a form) stays valid
// through that day in the company timezone.
func cardExpired(expiresAt *time.Time, now time.Time, loc *time.Location) bool {
	return expiresAt != nil && !expiresAt.After(now) && now.After(validitywindow.End(*expiresAt, loc))
}

// stillOwed reports whether a card's balance is still owed to its holder: an
// active card with value left that has not expired. A cancelled (voided), used
// up or expired card owes nothing.
func stillOwed(status string, balance float64, expiresAt *time.Time, now time.Time, loc *time.Location) bool {
	return strings.EqualFold(strings.TrimSpace(status), "ACTIVE") && balance > 0 && !cardExpired(expiresAt, now, loc)
}

// summarizeOutstanding adds up the held balances in currency: what is still
// owed, and the value left on cards that expired (marked EXPIRED, or still
// ACTIVE past their expiry because nobody has tried them since).
func summarizeOutstanding(currency string, held []types.HeldBalance, now time.Time, loc *time.Location) types.OutstandingSummary {
	decimals := money.Decimals(currency)
	var owed, expired int64
	out := types.OutstandingSummary{Currency: currency, AsOf: now.UTC()}
	for _, h := range held {
		if h.Balance <= 0 {
			continue
		}
		minor := money.ToMinor(h.Balance, decimals)
		switch {
		case stillOwed(h.Status, h.Balance, h.ExpiresAt, now, loc):
			owed += minor
			out.Cards += h.Cards
		case strings.EqualFold(h.Status, "EXPIRED"):
			expired += minor
			out.ExpiredCards += h.Cards
		case cardExpired(h.ExpiresAt, now, loc):
			expired += minor
			out.ExpiredCards += h.Cards
			out.LapsedCards += h.Cards
		}
	}
	out.Outstanding = money.FromMinor(owed, decimals)
	out.ExpiredValue = money.FromMinor(expired, decimals)
	return out
}

// OutstandingSummary implements types.Service: what the caller's company
// still owes on its gift cards, in its base currency (the currency cards are
// issued and spent in).
func (s *DefaultService) OutstandingSummary(ctx context.Context, tenantID string) (*types.OutstandingSummary, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.OutstandingSummary")
	defer span.End()
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	currency, loc, err := s.repo.CompanyDefaults(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if loc == nil {
		loc = time.UTC
	}
	held, err := s.repo.HeldBalances(ctx, tenantID, companyID, currency)
	if err != nil {
		return nil, logGiftCardInfraError(ctx, "giftcards.outstanding_failed", "outstanding_summary", "held_balances", err)
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	summary := summarizeOutstanding(currency, held, now(), loc)
	recognized, cards, err := s.repo.RecognizedBreakage(ctx, tenantID, companyID, currency)
	if err != nil {
		return nil, logGiftCardInfraError(ctx, "giftcards.outstanding_failed", "outstanding_summary", "recognized_breakage", err)
	}
	summary.RecognizedValue = money.Round(recognized, money.Decimals(currency))
	summary.RecognizedCards = cards
	summary.CanRecognizeBreakage = s.isManager(ctx)
	return &summary, nil
}
