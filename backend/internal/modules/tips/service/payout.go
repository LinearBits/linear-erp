package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Symbolic accounts of the payout journal, the same ones the POS sale journal
// credits the tip to and takes cash into.
const (
	acctTipsPayable = "tips_payable"
	acctCash        = "cash"
	acctBank        = "bank"
)

const (
	maxPayoutNotes = 500
	maxPayoutKey   = 200
)

type payoutInput struct {
	EmployeeID string
	UpTo       time.Time
	Method     string
	Notes      string
	Key        string
	RegisterID string
	SessionID  string
}

// normalizePayoutRequest validates a payoutTips request.
func normalizePayoutRequest(req tipstypes.PayoutTipsRequest) (payoutInput, error) {
	in := payoutInput{
		EmployeeID: strings.TrimSpace(req.EmployeeID),
		Method:     strings.ToLower(strings.TrimSpace(req.Method)),
		Notes:      strings.TrimSpace(req.Notes),
		Key:        strings.TrimSpace(req.IdempotencyKey),
		RegisterID: strings.TrimSpace(req.RegisterID),
		SessionID:  strings.TrimSpace(req.SessionID),
	}
	if in.EmployeeID == "" {
		return payoutInput{}, apperr.Validation("employee_id is required")
	}
	upTo, err := time.Parse(time.DateOnly, strings.TrimSpace(req.UpTo))
	if err != nil {
		return payoutInput{}, apperr.Validation("up_to must be a YYYY-MM-DD date")
	}
	in.UpTo = upTo
	if in.Method != "cash" && in.Method != "bank" {
		return payoutInput{}, apperr.Validation("method must be cash or bank")
	}
	if in.Method == "cash" && (in.RegisterID == "" || in.SessionID == "") {
		return payoutInput{}, apperr.Validation("a cash payout needs the open register session it is paid from (register_id and session_id)")
	}
	if len(in.Notes) > maxPayoutNotes {
		return payoutInput{}, apperr.Validation("notes must be at most 500 characters")
	}
	if in.Key == "" {
		return payoutInput{}, apperr.Validation("idempotency_key is required")
	}
	if len(in.Key) > maxPayoutKey {
		return payoutInput{}, apperr.Validation("idempotency_key must be at most 200 characters")
	}
	return in, nil
}

// payoutID is the payout's id: derived from the request key so a retry finds
// the payout the first attempt recorded.
func payoutID(tenantID, companyID, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("tip-payout:"+tenantID+":"+companyID+":"+key)).String()
}

// sumTips totals the entries to pay. Each amount counts at the currency's
// minor units, as the sale journal credited it to tips payable, so the payout
// clears exactly that.
func sumTips(rows []tipRow) (decimal.Decimal, string, error) {
	total := decimal.Zero
	currency := ""
	for _, r := range rows {
		c := strings.ToUpper(strings.TrimSpace(r.Currency))
		if currency == "" {
			currency = c
		} else if c != currency {
			return decimal.Zero, "", apperr.Validation("the employee's unpaid tips are in more than one currency; pay them out separately")
		}
		total = total.Add(r.Amount.Round(currencyPlaces(c)))
	}
	return total, currency, nil
}

func currencyPlaces(currency string) int32 {
	return int32(money.Decimals(currency))
}

// payoutJournalLines relieves tips payable against the cash or bank account
// the tips are paid from.
func payoutJournalLines(method string, total float64, desc string) []plugincaps.JournalLine {
	paidFrom := acctCash
	if method == "bank" {
		paidFrom = acctBank
	}
	return []plugincaps.JournalLine{
		{AccountID: acctTipsPayable, Debit: total, Description: desc},
		{AccountID: paidFrom, Credit: total, Description: desc},
	}
}

// PayoutTips pays an employee every unpaid, unvoided tip dated on or before
// up_to. In one transaction it locks those entries, posts Dr tips payable /
// Cr cash or bank and marks them paid under one payout id. A retry with the
// same idempotency key returns the first payout. While finance is not built
// or is off for the tenant the journal is deferred to the outbox: the entries
// are paid with no payout journal (JournalPending) until finance posts it and
// RecordPayoutJournal links it.
func (s *Service) PayoutTips(ctx context.Context, req tipstypes.PayoutTipsRequest) (*tipstypes.PayoutTipsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "tips.Service.PayoutTips")
	defer span.End()

	in, err := normalizePayoutRequest(req)
	if err != nil {
		return nil, err
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Forbidden("tip payout requires company scope")
	}
	id := payoutID(scope.TenantID, scope.CompanyID, in.Key)

	var out *tipstypes.PayoutTipsResponse
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		prior, found, err := s.store.lockPayout(txCtx, scope.TenantID, scope.CompanyID, id)
		if err != nil {
			return fmt.Errorf("lock tip payout: %w", err)
		}
		if found {
			if prior.EmployeeID != in.EmployeeID {
				return apperr.Conflict("idempotency_key was already used for another employee's payout")
			}
			if prior.Method != "" && prior.Method != in.Method {
				return apperr.Conflict("idempotency_key was already used for a different payout method")
			}
			out = &tipstypes.PayoutTipsResponse{
				PayoutID: id, Count: prior.Count, Total: prior.Total.Round(currencyPlaces(prior.Currency)).InexactFloat64(),
				Currency: prior.Currency, JournalID: prior.JournalID, JournalPending: prior.JournalID == "", Idempotent: true,
			}
			return nil
		}
		rows, err := s.store.lockUnpaid(txCtx, scope.TenantID, scope.CompanyID, in.EmployeeID, in.UpTo)
		if err != nil {
			return fmt.Errorf("lock unpaid tips: %w", err)
		}
		if len(rows) == 0 {
			return apperr.Validation("the employee has no unpaid tips up to " + in.UpTo.Format(time.DateOnly))
		}
		total, currency, err := sumTips(rows)
		if err != nil {
			return err
		}
		if !total.IsPositive() {
			return apperr.Validation("the employee's unpaid tips total zero")
		}
		amount := total.InexactFloat64()
		if policy := EvaluateTipGuardPolicy(txCtx, "payout", 0, 0, amount); policy.usedLogic && !policy.allowed {
			msg := "tip payout is blocked by company tips policy"
			if policy.reason != "" {
				msg += " (" + strings.ReplaceAll(policy.reason, "_", " ") + ")"
			}
			return apperr.Validation(msg)
		}
		desc := "Tip payout to employee " + in.EmployeeID + " up to " + in.UpTo.Format(time.DateOnly)
		if in.Notes != "" {
			desc += ": " + in.Notes
		}
		// The payout is journaled on the company's calendar day, as the sale
		// journal that booked the tips is: a payout just after local midnight
		// belongs to the new local day (and its period), not the UTC one.
		postedOn := companyday.Today(txCtx, s.companies, scope.CompanyID, s.now()).Add(12 * time.Hour)
		post, err := s.finance.PostJournalEntry(txCtx, plugincaps.JournalEntryRequest{
			CompanyID:     scope.CompanyID,
			Date:          postedOn,
			Description:   desc,
			Lines:         payoutJournalLines(in.Method, amount, desc),
			DedupeKey:     "tip_payout:" + id,
			ReferenceType: "tip_payout",
			ReferenceID:   id,
			JournalType:   "payment",
			CostSource:    plugincaps.CostSource{RegisterID: in.RegisterID, EmployeeID: in.EmployeeID},
		})
		if err != nil {
			return err
		}
		if !post.Posted {
			msg := strings.Join(post.ValidationErrors, "; ")
			if msg == "" {
				msg = "journal was not posted"
			}
			return apperr.Validation("the ledger refused the tip payout: " + msg)
		}
		// A deferred journal has no id yet; the ledger always returns one.
		journalID := strings.TrimSpace(post.EntryID)
		if journalID == "" && !post.Deferred {
			return apperr.Validation("the ledger did not return a tip payout journal")
		}
		if in.Method == "cash" {
			// The cash leaves the paying session's drawer, so its close
			// expects that much less.
			if _, err := s.posOps.AdjustRegisterCash(txCtx, plugincaps.AdjustRegisterCashOpsRequest{
				RegisterID:     in.RegisterID,
				SessionID:      in.SessionID,
				Type:           "tip_payout",
				Amount:         amount,
				Reason:         "tip_payout",
				TenantID:       scope.TenantID,
				CompanyID:      scope.CompanyID,
				ReferenceType:  "tip_payout",
				ReferenceID:    id,
				Notes:          desc,
				IdempotencyKey: "tip-payout-cash:" + id,
			}); err != nil {
				return err
			}
		}
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		if err := s.store.markPaid(txCtx, paidMark{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, IDs: ids,
			PayoutID: id, Method: in.Method, JournalID: journalID, PaidBy: scope.UserID,
		}); err != nil {
			return fmt.Errorf("mark tips paid: %w", err)
		}
		if err := publishTipsPaid(txCtx, rows, in, scope, id, journalID); err != nil {
			return fmt.Errorf("publish tip payout events: %w", err)
		}
		out = &tipstypes.PayoutTipsResponse{
			PayoutID: id, Count: len(rows), Total: amount, Currency: currency, JournalID: journalID,
			JournalPending: journalID == "",
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// publishTipsPaid publishes, in the payout's transaction, each entry's move
// from unpaid to paid as its record change (entity.status_changed), so a
// workflow can start on a tip payout like on any other status move. The
// payout writes the table directly, past the entry's service.
func publishTipsPaid(ctx context.Context, rows []tipRow, in payoutInput, scope tenant.ResolvedScope, payoutID, journalID string) error {
	for _, r := range rows {
		before := map[string]any{
			"id": r.ID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID,
			"employee_id": in.EmployeeID, "amount": r.Amount.String(), "currency": r.Currency,
			"status": tipstypes.StatusUnpaid,
		}
		after := map[string]any{
			"status": tipstypes.StatusPaid, "payout_id": payoutID, "payout_method": in.Method,
			"payout_journal_id": nilIfBlank(journalID), "paid_by_id": scope.UserID,
		}
		if err := crud.PublishStatusChange(ctx, tipstypes.EntityTipEntry, r.ID, before, after); err != nil {
			return err
		}
	}
	return nil
}

func nilIfBlank(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// RecordPayoutJournal links the journal finance posted for a payout that
// deferred it (finance.journal_request_posted) to the payout's paid entries,
// in its own transaction (or the caller's). Only entries still without a
// journal change, so a redelivery changes nothing; it returns how many did.
func (s *Service) RecordPayoutJournal(ctx context.Context, payoutID, journalID string) (int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "tips.Service.RecordPayoutJournal")
	defer span.End()

	payoutID, journalID = strings.TrimSpace(payoutID), strings.TrimSpace(journalID)
	if payoutID == "" || journalID == "" {
		return 0, apperr.Validation("a payout journal needs the payout and the journal")
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return 0, apperr.Forbidden("recording a tip payout journal requires company scope")
	}
	var n int64
	err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		n, err = s.store.setPayoutJournal(txCtx, scope.TenantID, scope.CompanyID, payoutID, journalID)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("record tip payout journal: %w", err)
	}
	return n, nil
}
