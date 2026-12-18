package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	goodwillReferenceType = "goodwill"
	maxGoodwillCredit     = 100000.0

	acctGoodwillExpense         = "customer_goodwill_expense"
	acctCustomerCreditLiability = "customer_credit_liability"
)

// IssueGoodwillStoreCredit gives a customer store credit not tied to a return
// (a manager's goodwill gesture). It needs a manager and a reason, and books
// Dr customer goodwill expense / Cr customer credit liability in the same
// transaction as the credit; if the ledger refuses, nothing is issued.
func (s *DefaultService) IssueGoodwillStoreCredit(ctx context.Context, req types.IssueGoodwillStoreCreditRequest) (*types.IssueGoodwillStoreCreditResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IssueGoodwillStoreCredit")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "IssueGoodwillStoreCredit")

	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	amount := req.Amount
	if !(amount > 0) || math.IsInf(amount, 0) {
		return nil, apperr.Validation("amount must be positive")
	}
	if amount > maxGoodwillCredit {
		return nil, apperr.Validation("goodwill store credit is limited to 100000 per credit")
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) < 3 {
		return nil, apperr.Validation("a reason is required for goodwill store credit")
	}
	resolved, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resolved.CompanyID) == "" {
		return nil, apperr.Forbidden("goodwill store credit requires company scope")
	}
	// Store credit is kept in the company currency's minor units.
	decimals, err := plugincaps.CompanyDecimals(ctx, s.crud, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	if amount = money.Round(amount, decimals); amount <= 0 {
		return nil, apperr.Validation("amount must be positive")
	}
	if err := s.requireManager(ctx); err != nil {
		return nil, err
	}
	// The key makes a retry return the first credit instead of issuing twice.
	refID := strings.TrimSpace(req.IdempotencyKey)
	if refID == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	post := s.financePost
	out := &types.IssueGoodwillStoreCreditResponse{Success: true}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		res, ierr := s.IssueStoreCredit(txCtx, plugincaps.StoreCreditRequest{
			TenantID:        resolved.TenantID,
			CompanyID:       resolved.CompanyID,
			CustomerID:      customerID,
			Amount:          amount,
			ReferenceType:   goodwillReferenceType,
			ReferenceID:     refID,
			TransactionType: "goodwill",
			PaymentMethod:   "goodwill",
			Notes:           "Goodwill: " + reason,
		})
		if ierr != nil {
			return ierr
		}
		out.TransactionID = res.TransactionID
		out.StoreCreditBalance = res.BalanceAfter
		out.Idempotent = res.Idempotent
		// A replay re-posts under the same dedupe key, which finance answers
		// with the entry it already has.
		jr, perr := post.PostJournalEntry(txCtx, plugincaps.JournalEntryRequest{
			CompanyID: resolved.CompanyID,
			// The company's calendar day, as the sales postings carry.
			Date:        companyday.Today(txCtx, s.crud, resolved.CompanyID, time.Now()).Add(12 * time.Hour),
			Description: "Goodwill store credit: " + reason,
			Lines: []plugincaps.JournalLine{
				{AccountID: acctGoodwillExpense, Debit: amount, Description: "Customer goodwill"},
				{AccountID: acctCustomerCreditLiability, Credit: amount, Description: "Store credit owed to customer"},
			},
			ReferenceType: goodwillReferenceType,
			ReferenceID:   res.TransactionID,
			JournalType:   "adjustment",
			DedupeKey:     "store-credit-goodwill:" + refID,
		})
		if perr != nil {
			return perr
		}
		if !jr.Posted {
			msg := strings.Join(jr.ValidationErrors, "; ")
			if msg == "" {
				msg = "journal was not posted"
			}
			return apperr.Validation("the ledger refused the goodwill posting: " + msg)
		}
		out.JournalID = jr.EntryID
		return nil
	})
	if err != nil {
		return nil, err
	}
	logging.DomainEvent(ctx, "customers.store_credit.goodwill_issued",
		slog.String("customer_id", customerID),
		slog.String("transaction_id", out.TransactionID),
		slog.Float64("amount", amount),
		slog.String("reason", reason),
		slog.String("issued_by", tenant.FromContext(ctx).UserID),
		slog.Bool("replay", out.Idempotent),
	)
	return out, nil
}

// requireManager refuses callers whose role may not approve orders (cashiers).
func (s *DefaultService) requireManager(ctx context.Context) error {
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "customer", plugincaps.ActionEdit)
	if err != nil {
		return err
	}
	if !limits.CanApproveOrders {
		return apperr.Forbidden("goodwill store credit requires a manager")
	}
	return nil
}
