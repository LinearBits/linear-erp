package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math"
	"math/big"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const giftCardPINDigits = 6

// generatePIN draws a numeric PIN from crypto/rand.
func generatePIN() (string, error) {
	max := big.NewInt(10)
	var sb strings.Builder
	for i := 0; i < giftCardPINDigits; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(byte('0' + n.Int64()))
	}
	return sb.String(), nil
}

func hashPIN(pin string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// cardCurrency is the currency a new card is issued in: the company base
// currency, in which checkout sells and the ledger and drawers are kept. A
// requested currency other than the base is refused.
func (s *DefaultService) cardCurrency(ctx context.Context, tenantID, companyID, requested string) (string, error) {
	base, _, err := s.repo.CompanyDefaults(ctx, tenantID, companyID)
	if err != nil {
		return "", err
	}
	base = strings.ToUpper(strings.TrimSpace(base))
	if base == "" {
		return "", apperr.Validation("the company has no base currency")
	}
	if requested = strings.ToUpper(strings.TrimSpace(requested)); requested != "" && requested != base {
		return "", apperr.Validation(fmt.Sprintf("gift cards are issued in the company currency %s, not %s", base, requested))
	}
	return base, nil
}

// requireBaseCurrency refuses to move value on a card that is not in the
// company base currency.
func (s *DefaultService) requireBaseCurrency(ctx context.Context, tenantID string, card *types.GiftCard) error {
	base, err := s.cardCurrency(ctx, tenantID, card.CompanyID, "")
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(card.Currency), base) {
		return apperr.Validation(fmt.Sprintf("gift card is in %s, but this company trades in %s", card.Currency, base))
	}
	return nil
}

func requireReference(referenceType, referenceID, what string) (string, string, error) {
	referenceType = strings.TrimSpace(referenceType)
	referenceID = strings.TrimSpace(referenceID)
	if referenceType == "" || referenceID == "" {
		return "", "", apperr.Validation(what + " requires reference_type and reference_id")
	}
	return referenceType, referenceID, nil
}

func validAmount(amount float64) bool {
	return amount > 0 && !math.IsInf(amount, 0) && !math.IsNaN(amount)
}

// companyLocation returns the company's timezone; lookup failures degrade to
// UTC so a settings read cannot block redemption.
func (s *DefaultService) companyLocation(ctx context.Context, tenantID, companyID string) *time.Location {
	_, loc, err := s.repo.CompanyDefaults(ctx, tenantID, companyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "giftcards.company_defaults_failed", logging.ErrorAttr(err))
	}
	if loc == nil {
		loc = time.UTC
	}
	return loc
}

// expiryCheck applies the whole-day rule in the company timezone: an expiry
// stored at midnight (a date picked in a form) stays valid through that day.
// cutoff is what the atomic UPDATE compares expiry_date against; it is moved
// just below the stored expiry while the whole-day rule keeps the card valid.
func (s *DefaultService) expiryCheck(ctx context.Context, tenantID string, card *types.GiftCard, now time.Time) (expired bool, cutoff time.Time) {
	if card.ExpiresAt == nil {
		return false, now
	}
	if card.ExpiresAt.After(now) {
		return false, now
	}
	loc := s.companyLocation(ctx, tenantID, card.CompanyID)
	if cardExpired(card.ExpiresAt, now, loc) {
		return true, now
	}
	return false, card.ExpiresAt.Add(-time.Microsecond)
}

// normalizeExpiry turns a submitted expiry (date-only or timestamp) into the
// last valid instant of that day in the company timezone.
func (s *DefaultService) normalizeExpiry(ctx context.Context, tenantID, companyID string, raw any) (any, error) {
	var text string
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case time.Time:
		text = v.Format(time.RFC3339Nano)
	case *time.Time:
		if v == nil {
			return nil, nil
		}
		text = v.Format(time.RFC3339Nano)
	default:
		text = strings.TrimSpace(fmt.Sprint(v))
	}
	if text == "" {
		return nil, nil
	}
	loc := s.companyLocation(ctx, tenantID, companyID)
	end, err := validitywindow.ParseBound(text, loc, true)
	if err != nil {
		return nil, apperr.Validation("expiry_date is not a valid date")
	}
	return end.UTC(), nil
}

const expiryBeforeTodayMessage = "the expiry cannot be before today; to end a gift card early, cancel it"

// refuseExpiryBeforeToday refuses an edit that would leave a live card
// already expired under the till's whole-day rule: breakage would then take
// its balance to income. An expired or cancelled card is left to its own
// rules, and a nil expiry (cleared) always passes.
func (s *DefaultService) refuseExpiryBeforeToday(ctx context.Context, tenantID, companyID string, card *types.GiftCard, expiry any) error {
	end, ok := expiry.(time.Time)
	if !ok {
		return nil
	}
	if card != nil {
		switch strings.ToUpper(strings.TrimSpace(card.Status)) {
		case "EXPIRED", "CANCELLED":
			return nil
		}
	}
	now := s.now()
	loc := s.companyLocation(ctx, tenantID, companyID)
	if card != nil && cardExpired(card.ExpiresAt, now, loc) {
		return nil
	}
	if cardExpired(&end, now, loc) {
		return apperr.Validation(expiryBeforeTodayMessage)
	}
	return nil
}

func (s *DefaultService) markExpired(ctx context.Context, tenantID string, card *types.GiftCard) {
	expired, cutoff := s.expiryCheck(ctx, tenantID, card, s.now().UTC())
	if !expired {
		return
	}
	was := *card
	card.Status = "EXPIRED"
	if updateErr := s.withTx(db.WithoutTx(ctx), func(ctx context.Context) error {
		if marked, err := s.repo.MarkExpired(ctx, tenantID, card.ID, cutoff); err != nil || !marked {
			return err
		}
		return s.announceCard(rulehooks.Settled(ctx), was)
	}); updateErr != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "giftcards.expiry_status_update_failed",
			slog.String("card_id", card.ID),
			logging.ErrorAttr(updateErr),
		)
	}
}
