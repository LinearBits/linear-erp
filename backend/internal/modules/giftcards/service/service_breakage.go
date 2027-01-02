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

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Breakage: the value left on a card whose expiry has passed is owed to no
// one, so it moves from the gift card liability to gift card breakage income
// (Dr gift card liability / Cr gift card breakage), and a BREAKAGE entry
// takes it off the card, which is EXPIRED with nothing on it. Extending the
// card's expiry again puts it back (BREAKAGE_REVERSAL and the opposite
// journal). Each card is recognised in its own transaction under its row
// lock, so a run that fails on one card leaves the others recognised, and a
// second run finds nothing left to take.

// acctGiftCardBreakage is the posting symbol of the income account.
const acctGiftCardBreakage = "gift_card_breakage"

// breakageReference is the ledger reference of a BREAKAGE entry (its own id,
// the journal's dedupe key) and of the reversal that undoes it.
const breakageReference = "BREAKAGE"

const breakagePageSize = 200

// breakageDue reports whether the card's value is left to recognise: it holds
// value and is EXPIRED, or ACTIVE past its expiry by the whole-day rule.
func breakageDue(card *types.GiftCard, now time.Time, loc *time.Location) bool {
	if card == nil || card.CurrentBalance <= 0 {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(card.Status)) {
	case "EXPIRED":
		return true
	case "ACTIVE":
		return cardExpired(card.ExpiresAt, now, loc)
	}
	return false
}

// RecognizeBreakage implements types.Service.
func (s *DefaultService) RecognizeBreakage(ctx context.Context, tenantID string) (*types.BreakageResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RecognizeBreakage")
	defer span.End()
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
	res, err := s.recognizeBreakage(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	// Nothing taken and every card refused for a reason the caller can act on
	// (no breakage account, a closed period): say that reason.
	if res.Cards == 0 && len(res.Failed) > 0 {
		return nil, apperr.Validation(res.Failed[0].Reason).WithDetails(map[string]any{
			"reason": "gift_card_breakage_refused",
			"failed": len(res.Failed),
		})
	}
	return res, nil
}

// AutoRecognizeBreakage implements types.BreakageRunner: the daily run for the
// scoped company, when its sales settings turn automatic breakage on.
func (s *DefaultService) AutoRecognizeBreakage(ctx context.Context) (*types.BreakageResult, bool, error) {
	scope := tenant.FromContext(ctx)
	tenantID, companyID := strings.TrimSpace(scope.TenantID), strings.TrimSpace(scope.CompanyID)
	if tenantID == "" || companyID == "" {
		return nil, false, apperr.Forbidden("gift card breakage requires tenant and company scope")
	}
	settings, err := s.loadSalesSettings(ctx, companyID)
	if err != nil {
		return nil, false, err
	}
	if !settings.GiftCardAutoBreakage {
		return nil, false, nil
	}
	res, err := s.recognizeBreakage(ctx, tenantID, companyID)
	return res, err == nil, err
}

// recognizeBreakage recognises every due card of the company, one by one.
func (s *DefaultService) recognizeBreakage(ctx context.Context, tenantID, companyID string) (*types.BreakageResult, error) {
	currency, loc, err := s.repo.CompanyDefaults(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if loc == nil {
		loc = time.UTC
	}
	now := s.now()
	decimals := money.Decimals(currency)
	res := &types.BreakageResult{Currency: currency, Failed: []types.BreakageFailure{}, AsOf: now.UTC()}
	var total int64
	after := ""
	for {
		cards, err := s.repo.BreakageCandidates(ctx, tenantID, companyID, now, after, breakagePageSize)
		if err != nil {
			return nil, logGiftCardInfraError(ctx, "giftcards.breakage_list_failed", "recognize_breakage", "list_candidates", err)
		}
		for i := range cards {
			card := &cards[i]
			if !breakageDue(card, now, loc) {
				continue
			}
			amount, err := s.recognizeCardBreakage(ctx, tenantID, companyID, card.ID, currency, now, loc)
			if err != nil {
				res.Failed = append(res.Failed, types.BreakageFailure{
					CardID: card.ID, CardNumber: maskCode(card.Code), Reason: breakageFailureReason(ctx, card, err),
				})
				continue
			}
			if amount > 0 {
				res.Cards++
				total += money.ToMinor(amount, decimals)
			}
		}
		if len(cards) < breakagePageSize {
			break
		}
		after = cards[len(cards)-1].ID
	}
	res.Amount = money.FromMinor(total, decimals)
	return res, nil
}

// breakageFailureReason is what the caller is told about a card left as it
// was: a refusal says why; anything else is logged and told plainly.
func breakageFailureReason(ctx context.Context, card *types.GiftCard, err error) string {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) {
		return appErr.Message
	}
	_ = logGiftCardInfraError(ctx, "giftcards.breakage_failed", "recognize_breakage", "recognize_card", err,
		slog.String("gift_card_id", card.ID))
	return "the card's expired balance could not be recognized; try again"
}

// recognizeCardBreakage takes the value left on one expired card to income in
// one transaction: the journal, the card emptied and marked EXPIRED, and its
// BREAKAGE entry. It rechecks the card under its row lock and returns 0 when
// nothing is left to take (another run got there first).
func (s *DefaultService) recognizeCardBreakage(ctx context.Context, tenantID, companyID, cardID, currency string, now time.Time, loc *time.Location) (float64, error) {
	var amount float64
	var taken *types.GiftCard
	err := s.withTx(ctx, func(ctx context.Context) error {
		amount, taken = 0, nil
		card, err := s.repo.LockByID(ctx, tenantID, cardID)
		if err != nil {
			return err
		}
		if !breakageDue(card, now, loc) {
			return nil
		}
		if !strings.EqualFold(strings.TrimSpace(card.Currency), currency) {
			return apperr.Validation(fmt.Sprintf("gift card %s is in %s, but this company keeps its books in %s", maskCode(card.Code), card.Currency, currency))
		}
		decimals := money.Decimals(currency)
		value := money.Round(card.CurrentBalance, decimals)
		if value <= 0 {
			return nil
		}
		if err := s.postLockedBreakage(ctx, tenantID, companyID, card, value, now, loc); err != nil {
			return err
		}
		amount, taken = value, card
		return nil
	})
	if err != nil {
		return 0, err
	}
	if taken != nil {
		s.auditBreakage(ctx, "gift_card_breakage", taken, amount)
	}
	return amount, nil
}

func (s *DefaultService) postLockedBreakage(ctx context.Context, tenantID, companyID string, card *types.GiftCard, value float64, now time.Time, loc *time.Location) error {
	entryID := uuid.New().String()
	description := "Gift card " + maskCode(card.Code) + " expired: unused balance recognized as income"
	if err := s.postBreakageJournal(ctx, companyID, card, value, now, loc, false, entryID, description); err != nil {
		return err
	}
	was := *card
	if err := s.repo.ExpireForBreakage(ctx, tenantID, card.ID); err != nil {
		if errors.Is(err, types.ErrBreakageNotApplied) {
			return apperr.Conflict("the gift card changed while its expired balance was being recognized; try again")
		}
		return err
	}
	stamp := now.UTC()
	if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
		Base:            types.Base{ID: entryID, TenantID: tenantID, CompanyID: companyID, CreatedAt: stamp, UpdatedAt: stamp},
		GiftCardID:      card.ID,
		TransactionType: types.LedgerBreakage,
		Amount:          -value,
		BalanceAfter:    0,
		ReferenceType:   breakageReference,
		ReferenceID:     entryID,
		Notes:           "Expired: unused balance recognized as income",
	}); err != nil {
		return err
	}
	if err := s.announceCard(ctx, was); err != nil {
		return err
	}
	return nil
}

// postBreakageJournal books breakage (Dr gift card liability / Cr gift card
// breakage) or, reversing, its opposite, dated the company's day.
func (s *DefaultService) postBreakageJournal(
	ctx context.Context,
	companyID string,
	card *types.GiftCard,
	amount float64,
	now time.Time,
	loc *time.Location,
	reversal bool,
	breakageID, description string,
) error {
	debit, credit := acctGiftCardLiability, acctGiftCardBreakage
	debitNote, creditNote := "Value no longer owed on an expired gift card", "Unused balance of an expired gift card"
	journalType, dedupe := "gift_card_breakage", "giftcard-breakage:"+breakageID
	if reversal {
		debit, credit = acctGiftCardBreakage, acctGiftCardLiability
		//nolint:gosec // G101: journal entry note string, not credentials.
		debitNote, creditNote = "Expired gift card balance restored", "Gift card value owed to the holder again"
		journalType, dedupe = "gift_card_breakage_reversal", "giftcard-breakage-reversal:"+breakageID
	}
	res, err := s.finance.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   companyID,
		Date:        companyday.Date(now, loc),
		Description: description,
		Lines: []plugincaps.JournalLine{
			{AccountID: debit, Debit: amount, Description: debitNote},
			{AccountID: credit, Credit: amount, Description: creditNote},
		},
		ReferenceType:   "gift_card",
		ReferenceID:     card.ID,
		ReferenceNumber: maskCode(card.Code),
		JournalType:     journalType,
		DedupeKey:       dedupe,
	})
	if err != nil {
		return err
	}
	if !res.Posted {
		msg := "the expired balance of gift card " + maskCode(card.Code) + " was not recognized: the journal entry was refused"
		if reversal {
			msg = "the expired balance of gift card " + maskCode(card.Code) + " was not restored: the journal entry was refused"
		}
		if len(res.ValidationErrors) > 0 {
			msg += " (" + strings.Join(res.ValidationErrors, "; ") + ")"
		}
		return apperr.Validation(msg)
	}
	return nil
}

// reinstateExpiredCard brings an EXPIRED card back when its expiry is
// extended (or removed), inside the update's transaction with the card locked:
// data is that update. Value that breakage took to income goes back on the card
// (journal Dr gift card breakage / Cr gift card liability and a
// BREAKAGE_REVERSAL entry), which takes a manager. The card is ACTIVE with
// value on it, else EXHAUSTED.
func (s *DefaultService) reinstateExpiredCard(ctx context.Context, tenantID string, card *types.GiftCard, data map[string]any, now time.Time, loc *time.Location) error {
	openCtx := ctx
	if scope := tenant.FromContext(ctx); strings.TrimSpace(scope.CompanyID) == "" && card.CompanyID != "" {
		scope.CompanyID = card.CompanyID
		openCtx = tenant.WithScope(ctx, scope)
	}
	open, err := s.repo.OpenBreakage(openCtx, tenantID, card.ID)
	if err != nil {
		return err
	}
	if open != nil {
		if err := s.requireManager(ctx, "this card's expired balance was recognized as income; a manager must extend its expiry to restore the balance"); err != nil {
			return err
		}
		amount := money.Round(math.Abs(open.Amount), money.Decimals(card.Currency))
		if amount > 0 {
			description := "Gift card " + maskCode(card.Code) + " expiry extended: expired balance restored"
			if err := s.postBreakageJournal(ctx, card.CompanyID, card, amount, now, loc, true, open.ID, description); err != nil {
				return err
			}
		}
		card.CurrentBalance = money.Round(card.CurrentBalance+amount, money.Decimals(card.Currency))
		data["balance"] = card.CurrentBalance
		stamp := now.UTC()
		if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
			Base:            types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: card.CompanyID, CreatedAt: stamp, UpdatedAt: stamp},
			GiftCardID:      card.ID,
			TransactionType: types.LedgerBreakageReversal,
			Amount:          amount,
			BalanceAfter:    card.CurrentBalance,
			ReferenceType:   breakageReference,
			ReferenceID:     open.ID,
			Notes:           "Expiry extended: expired balance restored",
		}); err != nil {
			return err
		}
		s.auditBreakage(ctx, "gift_card_breakage_reversal", card, amount)
	}
	data["status"] = "EXHAUSTED"
	if card.CurrentBalance > 0 {
		data["status"] = "ACTIVE"
	}
	return nil
}

// auditBreakage records who (or which run) moved a card's expired value.
func (s *DefaultService) auditBreakage(ctx context.Context, action string, card *types.GiftCard, amount float64) {
	userID := tenant.FromContext(ctx).UserID
	logging.DomainEvent(ctx, "giftcards."+action,
		slog.String("gift_card_id", card.ID),
		slog.Float64("amount", amount),
		slog.String("user_id", userID),
	)
	if s.CompositeService == nil {
		return
	}
	s.WriteAudit(ctx, action, card.ID, map[string]any{"amount": amount, "user_id": userID})
}

// loadSalesSettings reads the company's sales settings.
func (s *DefaultService) loadSalesSettings(ctx context.Context, companyID string) (salessettings.Settings, error) {
	if s.salesSettings != nil {
		return s.salesSettings(ctx, companyID)
	}
	if s.CompositeService == nil {
		return salessettings.Defaults(), nil
	}
	return salessettings.Load(ctx, s.Repo(), companyID)
}

// policyExpiry is the expiry the company's gift card validity (Settings,
// Sales & CRM) gives a card issued at issuedAt: the end of the same day N
// months later in the company timezone (the month's last day when it is
// shorter), or nil when cards never expire.
func (s *DefaultService) policyExpiry(ctx context.Context, tenantID, companyID string, issuedAt time.Time) (*time.Time, error) {
	settings, err := s.loadSalesSettings(ctx, companyID)
	if err != nil {
		return nil, err
	}
	if settings.GiftCardValidityMonths <= 0 {
		return nil, nil
	}
	loc := s.companyLocation(ctx, tenantID, companyID)
	day := validityDay(issuedAt, settings.GiftCardValidityMonths, loc)
	normalized, err := s.normalizeExpiry(ctx, tenantID, companyID, day)
	if err != nil {
		return nil, err
	}
	expiry, ok := normalized.(time.Time)
	if !ok {
		return nil, nil
	}
	return &expiry, nil
}

// validityDay is the calendar day (YYYY-MM-DD) months after issuedAt's day in
// loc, kept within the month: 31 January plus one month is 28 (or 29) February.
func validityDay(issuedAt time.Time, months int, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := issuedAt.In(loc).Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	if last := first.AddDate(0, 1, -1).Day(); d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}
