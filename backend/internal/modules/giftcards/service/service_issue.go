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

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func referenceLockKey(tenantID, companyID, referenceType, referenceID string) string {
	return "ref:" + tenantID + ":" + companyID + ":" + referenceType + ":" + referenceID
}

// IssueForReference issues a new card (or loads CardNumber) for an external
// reference, inside the caller's transaction when there is one.
func (s *DefaultService) IssueForReference(ctx context.Context, tenantID string, req types.IssueRequest) (*types.IssueResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IssueForReference")
	defer span.End()
	if !validAmount(req.Amount) {
		return nil, apperr.Validation("gift card amount must be greater than zero")
	}
	referenceType, referenceID, err := requireReference(req.ReferenceType, req.ReferenceID, "gift card issue")
	if err != nil {
		return nil, err
	}
	tenantID, err = resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	currency, err := s.cardCurrency(ctx, tenantID, companyID, req.Currency)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(currency)
	amount := money.Round(req.Amount, decimals)
	if amount <= 0 {
		return nil, apperr.Validation("gift card amount must be greater than zero")
	}
	cardNumber := strings.TrimSpace(req.CardNumber)
	customerID := strings.TrimSpace(req.CustomerID)
	requestHash := (fundingPlan{mode: "checkout", reference: cardNumber}).requestHash(customerID)

	var result *types.IssueResult
	var expired *types.GiftCard
	issue := func(ctx context.Context) error {
		result, expired = nil, nil
		if err := s.repo.LockKey(ctx, referenceLockKey(tenantID, companyID, referenceType, referenceID)); err != nil {
			return err
		}
		prior, err := s.repo.ListFundingForReference(ctx, tenantID, referenceType, referenceID, false)
		if err != nil {
			return err
		}
		if len(prior) > 0 {
			if len(prior) != 1 {
				return apperr.Conflict("this reference funded more than one gift card")
			}
			card, err := s.repo.GetByID(ctx, tenantID, prior[0].GiftCardID)
			if err != nil {
				return err
			}
			if card == nil || card.CompanyID != companyID {
				return apperr.Conflict("the gift card issued for this reference no longer exists")
			}
			if !sameAmount(prior[0].Amount, amount, decimals) {
				return apperr.Conflict("this gift card reference was already used for a different amount")
			}
			reloaded := prior[0].TransactionType == "LOAD"
			if (reloaded && cardNumber != card.Code) || (!reloaded && cardNumber != "") {
				return apperr.Conflict("this gift card reference was already used for a different card")
			}
			if !reloaded && customerID != "" {
				matchesCustomer := prior[0].FundingRequestHash == requestHash
				if prior[0].FundingRequestHash == "" {
					matchesCustomer = customerID == card.CustomerID
				}
				if !matchesCustomer {
					return apperr.Conflict("this gift card reference was already issued for a different customer")
				}
			}
			result = &types.IssueResult{Card: card, Reloaded: reloaded, Idempotent: true, PINWithheld: !reloaded}
			return nil
		}
		now := s.now().UTC()
		if cardNumber != "" {
			card, err := s.loadForReference(ctx, tenantID, companyID, cardNumber, amount, currency, referenceType, referenceID, now)
			if errors.Is(err, errGiftCardExpired) {
				expired = card
			}
			if err != nil {
				return err
			}
			result = &types.IssueResult{Card: card, Reloaded: true}
			return nil
		}
		expiresAt, err := s.policyExpiry(ctx, tenantID, companyID, now)
		if err != nil {
			return err
		}
		card, pin, err := s.issueNewCard(ctx, tenantID, companyID, newCardSpec{
			amount: amount, currency: currency, customerID: customerID,
			issuedBy: strings.TrimSpace(req.IssuedBy), referenceType: referenceType, referenceID: referenceID,
			notes: "Issued for " + referenceType, fundingRequestHash: requestHash,
			expiresAt: expiresAt,
		}, now)
		if err != nil {
			return err
		}
		result = &types.IssueResult{Card: card, PIN: pin}
		return nil
	}
	if err := s.withTx(ctx, issue); err != nil {
		if expired != nil {
			s.markExpired(ctx, tenantID, expired)
			return nil, apperr.Validation("gift card is expired")
		}
		if errors.Is(err, types.ErrLoadNotApplied) {
			return nil, apperr.Validation("gift card could not be loaded (inactive or expired)")
		}
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, logGiftCardInfraError(
			ctx, "giftcards.issue_for_reference_failed", "issue_for_reference", "issue_and_write_ledger", err,
			slog.String("reference_type", referenceType),
			slog.String("reference_id_hash", logging.EventID(referenceID)),
		)
	}
	return result, nil
}

func (s *DefaultService) loadForReference(
	ctx context.Context,
	tenantID, companyID, cardNumber string,
	amount float64,
	currency, referenceType, referenceID string,
	now time.Time,
) (*types.GiftCard, error) {
	found, err := s.repo.GetByCode(ctx, tenantID, companyID, cardNumber)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, apperr.NotFound("GiftCard", "")
	}
	card, err := s.repo.LockByID(ctx, tenantID, found.ID)
	if err != nil {
		return nil, err
	}
	if card == nil || card.Code != found.Code {
		return nil, apperr.NotFound("GiftCard", "")
	}
	status := strings.ToUpper(strings.TrimSpace(card.Status))
	if status != "ACTIVE" && status != "EXHAUSTED" {
		return nil, apperr.Validation(fmt.Sprintf("gift card is not eligible for load (status: %s)", card.Status))
	}
	if !strings.EqualFold(currency, card.Currency) {
		return nil, apperr.Validation(fmt.Sprintf("gift card is in %s, not %s", card.Currency, currency))
	}
	expired, cutoff := s.expiryCheck(ctx, tenantID, card, now)
	if expired {
		return card, errGiftCardExpired
	}
	was := *card
	newBalance, newStatus, err := s.repo.LoadAtomic(ctx, tenantID, card.ID, amount, cutoff)
	if err != nil {
		return nil, err
	}
	card.CurrentBalance = newBalance
	card.Status = newStatus
	if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
		Base:            types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		GiftCardID:      card.ID,
		TransactionType: "LOAD",
		Amount:          amount,
		BalanceAfter:    newBalance,
		ReferenceType:   referenceType,
		ReferenceID:     referenceID,
		Notes:           "Loaded for " + referenceType,
	}); err != nil {
		return nil, err
	}
	return card, s.announceCard(ctx, was)
}

type newCardSpec struct {
	amount             float64
	currency           string
	customerID         string
	issuedBy           string
	referenceType      string
	referenceID        string
	notes              string
	fundingRequestHash string
	expiresAt          *time.Time
}

// issueNewCard creates a card with a server-generated code and PIN, stores the
// PIN hash and writes the ISSUE ledger row. It must run inside a transaction.
func (s *DefaultService) issueNewCard(ctx context.Context, tenantID, companyID string, spec newCardSpec, now time.Time) (*types.GiftCard, string, error) {
	code, err := s.claimNewCode(ctx, tenantID, companyID)
	if err != nil {
		return nil, "", err
	}
	pin, err := generatePIN()
	if err != nil {
		return nil, "", fmt.Errorf("generate gift card pin: %w", err)
	}
	pinHash, err := hashPIN(pin)
	if err != nil {
		return nil, "", fmt.Errorf("hash gift card pin: %w", err)
	}
	card := &types.GiftCard{
		Base:           types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		Code:           code,
		InitialBalance: spec.amount,
		CurrentBalance: spec.amount,
		Currency:       spec.currency,
		Status:         "ACTIVE",
		CustomerID:     spec.customerID,
		ExpiresAt:      spec.expiresAt,
		IssuedAt:       &now,
		IssuedBy:       spec.issuedBy,
	}
	if err := s.repo.Create(ctx, card); err != nil {
		if pgerr.IsUniqueViolation(err) {
			return nil, "", apperr.Conflict("a gift card with this number already exists")
		}
		return nil, "", err
	}
	if err := s.repo.SetPinHash(ctx, tenantID, card.ID, pinHash); err != nil {
		return nil, "", err
	}
	if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
		Base:               types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		GiftCardID:         card.ID,
		TransactionType:    "ISSUE",
		Amount:             spec.amount,
		BalanceAfter:       spec.amount,
		ReferenceType:      spec.referenceType,
		ReferenceID:        spec.referenceID,
		Notes:              spec.notes,
		FundingRequestHash: spec.fundingRequestHash,
	}); err != nil {
		return nil, "", err
	}
	if err := s.publishCardEvent(ctx, events.GiftCardIssued, events.RecordCreated, "", card, spec.amount, spec.referenceType, spec.referenceID); err != nil {
		return nil, "", err
	}
	return card, pin, nil
}

// claimNewCode draws codes until one is free in the company. card_number has
// no unique index, so the per-code advisory lock plus the lookup is the guard.
func (s *DefaultService) claimNewCode(ctx context.Context, tenantID, companyID string) (string, error) {
	for attempt := 0; attempt < 5; attempt++ {
		candidate, err := generateCode()
		if err != nil {
			return "", fmt.Errorf("generate gift card code: %w", err)
		}
		if err := s.claimCode(ctx, tenantID, companyID, candidate); err != nil {
			if apperr.IsConflict(err) {
				continue
			}
			return "", err
		}
		return candidate, nil
	}
	return "", fmt.Errorf("could not generate a unique gift card code")
}

type codeUsageChecker interface {
	CodeInUse(ctx context.Context, tenantID, companyID, code string) (bool, error)
}

// claimCode locks the code for the rest of the transaction and fails with a
// conflict when the company already has a card using it (including archived cards).
func (s *DefaultService) claimCode(ctx context.Context, tenantID, companyID, code string) error {
	if err := s.repo.LockKey(ctx, "code:"+tenantID+":"+companyID+":"+code); err != nil {
		return err
	}
	if checker, ok := s.repo.(codeUsageChecker); ok {
		inUse, err := checker.CodeInUse(ctx, tenantID, companyID, code)
		if err != nil {
			return err
		}
		if inUse {
			return apperr.Conflict("a gift card with this number already exists")
		}
		return nil
	}
	existing, err := s.repo.GetByCode(ctx, tenantID, companyID, code)
	if err != nil {
		return err
	}
	if existing != nil {
		return apperr.Conflict("a gift card with this number already exists")
	}
	return nil
}

// VoidIssue takes back the value a reference loaded onto cards. It refuses
// when a card no longer holds that value (the customer already spent it).
func (s *DefaultService) VoidIssue(ctx context.Context, tenantID, referenceType, referenceID string) (float64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.VoidIssue")
	defer span.End()
	referenceType, referenceID, err := requireReference(referenceType, referenceID, "gift card void")
	if err != nil {
		return 0, err
	}
	tenantID, err = resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		return 0, apperr.Forbidden("gift card operations require company scope")
	}
	currency, err := s.cardCurrency(ctx, tenantID, companyID, "")
	if err != nil {
		return 0, err
	}
	decimals := money.Decimals(currency)

	var voided float64
	void := func(ctx context.Context) error {
		voided = 0
		if err := s.repo.LockKey(ctx, referenceLockKey(tenantID, companyID, referenceType, referenceID)); err != nil {
			return err
		}
		rows, err := s.repo.ListFundingForReference(ctx, tenantID, referenceType, referenceID, true)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, row := range rows {
			amount := money.Round(math.Abs(row.Amount), decimals)
			if amount <= 0 || row.GiftCardID == "" {
				continue
			}
			existing, err := s.repo.FindLedgerByReference(ctx, tenantID, row.GiftCardID, "VOID", row.ReferenceType, row.ReferenceID)
			if err != nil {
				return err
			}
			if existing != nil {
				continue
			}
			card, err := s.repo.LockByID(ctx, tenantID, row.GiftCardID)
			if err != nil {
				return err
			}
			if card == nil {
				return apperr.Conflict("a gift card sold on this sale no longer exists")
			}
			if card.CurrentBalance+0.000001 < amount {
				return apperr.Validation(fmt.Sprintf(
					"gift card %s has already been used (balance %s, sold %s); it cannot be voided",
					maskCode(card.Code), money.Text(card.CurrentBalance, money.Decimals(card.Currency)), money.Text(amount, money.Decimals(card.Currency)),
				))
			}
			was := *card
			cancel := row.TransactionType == "ISSUE" && money.Round(card.CurrentBalance-amount, decimals) <= 0
			newBalance, _, err := s.repo.VoidFundingAtomic(ctx, tenantID, card.ID, amount, cancel)
			if err != nil {
				return err
			}
			if err := s.repo.AddLedgerEntry(ctx, &types.GiftCardLedger{
				Base:            types.Base{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
				GiftCardID:      card.ID,
				TransactionType: "VOID",
				Amount:          -amount,
				BalanceAfter:    newBalance,
				ReferenceType:   row.ReferenceType,
				ReferenceID:     row.ReferenceID,
				Notes:           "Voided with " + referenceType,
			}); err != nil {
				return err
			}
			if err := s.announceCard(rulehooks.Settled(ctx), was); err != nil {
				return err
			}
			voided += amount
		}
		return nil
	}
	if err := s.withTx(ctx, void); err != nil {
		if errors.Is(err, types.ErrVoidNotApplied) {
			return 0, apperr.Validation("a gift card sold on this sale has already been used; it cannot be voided")
		}
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return 0, err
		}
		return 0, logGiftCardInfraError(
			ctx, "giftcards.void_issue_failed", "void_issue", "void_and_write_ledger", err,
			slog.String("reference_type", referenceType),
			slog.String("reference_id_hash", logging.EventID(referenceID)),
		)
	}
	return money.Round(voided, decimals), nil
}

// maskCode keeps the last four characters of a card number for messages.
func maskCode(code string) string {
	code = strings.TrimSpace(code)
	if len(code) <= 4 {
		return code
	}
	return "…" + code[len(code)-4:]
}
