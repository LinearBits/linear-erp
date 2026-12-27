package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	fxRevaluationReference = "fx-revaluation"
	fxReversalReference    = "fx-revaluation-reversal"
)

// RevalueForeignCurrency revalues the open foreign-currency receivables and
// payables at the rates in force on as_of (see revalueForeignCurrency).
func (s *DefaultService) RevalueForeignCurrency(ctx context.Context, req types.FXRevaluationRequest) (*types.FXRevaluationResult, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(req.AsOf))
	if err != nil {
		return nil, apperr.Validation("as_of must be a date (YYYY-MM-DD)")
	}
	var out *types.FXRevaluationResult
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, err = s.revalueForeignCurrency(txCtx, resolved.TenantID, resolved.CompanyID, day)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	return out, nil
}

// revalueForeignCurrency books, on day, the unrealized exchange difference on
// every open foreign-currency invoice, credit note and unapplied payment: its
// open balance at the rate in force that day less the same balance at the
// rate it was booked at, against the receivables or payables control account
// and exchange gain/loss. The entry is reversed the next day, so settlements
// still realize the difference against the booked rate.
// A day already revalued is brought up to date: what moved since (a period
// reopened, posted to and closed again) is booked as the difference between
// the revaluation due now and the one on the books, reversed the next day
// as well. With nothing moved, the call answers with the journal posted.
func (s *DefaultService) revalueForeignCurrency(ctx context.Context, tenantID, companyID string, day time.Time) (*types.FXRevaluationResult, error) {
	asOf := day.Format(time.DateOnly)
	out := &types.FXRevaluationResult{AsOf: asOf}
	existing, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey(fxRevaluationReference, asOf))
	if err != nil {
		return nil, fmt.Errorf("revaluation lookup: %w", err)
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}

	// Open as of the end of the company's day, as every other open-items read.
	endOfDay, err := s.asOfEndOfDay(ctx, companyID, asOf)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(base)
	var lines []types.TransactionLedger
	var net int64 // debits less credits of the control lines, in minor units
	rates := make(map[string]float64)
	for _, side := range []struct {
		name, symbol string
		debitNormal  bool
	}{
		{types.SideReceivable, "accounts_receivable", true},
		{types.SidePayable, "accounts_payable", false},
	} {
		items, err := s.financeRepo.OpenItems(ctx, tenantID, companyID, side.name, endOfDay)
		if err != nil {
			return nil, err
		}
		var diff int64
		for _, it := range items {
			cur := normalizeCurrencyCode(it.Currency)
			if cur == "" || cur == base || it.ForeignAmount == 0 {
				continue
			}
			rate, ok := rates[cur]
			if !ok {
				var found bool
				rate, _, found, err = s.rateInForce(ctx, tenantID, companyID, cur, base, day)
				if err != nil {
					return nil, err
				}
				if !found {
					return nil, apperr.Validation(fmt.Sprintf("there is no %s/%s exchange rate dated on or before %s to revalue %s", cur, base, asOf, it.Number))
				}
				rates[cur] = rate
			}
			revalued := money.ToMinor(it.ForeignAmount*rate, decimals)
			booked := money.ToMinor(it.Amount, decimals)
			diff += revalued - booked
			out.Items++
		}
		if diff == 0 && existing == nil {
			continue
		}
		account, err := s.postingAccount(ctx, tenantID, companyID, side.symbol)
		if err != nil {
			return nil, err
		}
		// A receivable worth more is a debit; a payable worth more a credit.
		debit := diff
		if !side.debitNormal {
			debit = -diff
		}
		if existing != nil {
			booked, err := s.financeRepo.ControlAccountRevaluationAsOf(ctx, tenantID, companyID, account, day)
			if err != nil {
				return nil, fmt.Errorf("revaluation on the books: %w", err)
			}
			debit -= money.ToMinor(booked, decimals)
		}
		if debit == 0 {
			continue
		}
		lines = append(lines, minorLine(account, debit, decimals))
		net += debit
	}
	if net == 0 && len(lines) == 0 {
		if existing != nil {
			out.JournalID, out.AlreadyPosted = existing.ID, true
		}
		return out, nil
	}
	if net != 0 {
		fxAccount, err := s.postingAccount(ctx, tenantID, companyID, "exchange_gain_loss")
		if err != nil {
			return nil, err
		}
		lines = append(lines, minorLine(fxAccount, -net, decimals))
	}

	key, description := asOf, "Foreign currency revaluation as of "+asOf
	if existing != nil {
		key, description = asOf+":"+uuid.NewString(), "Update of the foreign currency revaluation as of "+asOf
	}
	journal, err := s.postRevaluationJournal(ownJournal(ctx), tenantID, companyID, fxRevaluationReference, asOf, key, day,
		description, lines, decimals)
	if err != nil {
		return nil, err
	}
	reversed := make([]types.TransactionLedger, len(lines))
	for i, l := range lines {
		reversed[i] = types.TransactionLedger{AccountID: l.AccountID, Debit: l.Credit, Credit: l.Debit}
	}
	if _, err := s.postRevaluationJournal(ctx, tenantID, companyID, fxReversalReference, asOf, key, day.AddDate(0, 0, 1),
		"Reversal of the "+strings.ToLower(description[:1])+description[1:], reversed, decimals); err != nil {
		return nil, err
	}
	out.JournalID = journal.ID
	out.GainLoss = money.FromMinor(net, decimals)
	return out, nil
}

// minorLine is a ledger line of minor units on its debit (positive) or
// credit side.
func minorLine(account string, minor int64, decimals int) types.TransactionLedger {
	if minor >= 0 {
		return types.TransactionLedger{AccountID: account, Debit: money.FromMinor(minor, decimals)}
	}
	return types.TransactionLedger{AccountID: account, Credit: money.FromMinor(-minor, decimals)}
}

// postRevaluationJournal posts a revaluation (kind fx-revaluation) or its
// reversal (fx-revaluation-reversal) of the day asOf, deduplicated by key.
func (s *DefaultService) postRevaluationJournal(ctx context.Context, tenantID, companyID, kind, asOf, key string, date time.Time, description string, lines []types.TransactionLedger, decimals int) (*types.Journal, error) {
	var total float64
	for _, l := range lines {
		total += l.Debit
	}
	now := time.Now()
	journal := &types.Journal{
		BaseModel:       types.BaseModel{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		JournalType:     "fx_revaluation",
		Status:          "posted",
		ReferenceType:   fxRevaluationReference,
		ReferenceID:     asOf,
		ReferenceNumber: asOf,
		DedupeKey:       documentJournalKey(kind, key),
		TotalDebit:      money.Round(total, decimals),
		TotalCredit:     money.Round(total, decimals),
		IsAutoGenerated: true,
		Description:     description,
		PostedBy:        tenant.FromContext(ctx).UserID,
		JournalDate:     &date,
	}
	for i := range lines {
		lines[i].Status = "posted"
	}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return nil, err
	}
	return journal, nil
}
