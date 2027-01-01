package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// VoidSisterPayment takes a payment between companies back in both sets of
// books on the same day, from either company. Voiding it again answers with
// the voided payment. One the other company has paid back since is kept: the
// repayment is taken back first.
func (s *DefaultService) VoidSisterPayment(ctx context.Context, req types.VoidSisterPaymentRequest) (*types.SisterPayment, error) {
	ctx = s.ContextWithOp(ctx, "VoidSisterPayment")
	id, reason := strings.TrimSpace(req.PaymentID), strings.TrimSpace(req.Reason)
	switch {
	case id == "":
		return nil, apperr.Validation("payment_id is required")
	case reason == "":
		return nil, apperr.Validation("Say why the payment is taken back.")
	case len([]rune(reason)) > 1000:
		return nil, apperr.Validation("Keep the reason under 1000 characters.")
	}
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	var p *types.IntercompanyPayment
	var both sides
	var repeated bool
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		repeated = false
		if err := s.financeRepo.LockIntercompany(txCtx, own.tenantID); err != nil {
			return err
		}
		if p, err = s.financeRepo.LockIntercompanyPayment(txCtx, own.tenantID, id); err != nil {
			return fmt.Errorf("load payment: %w", err)
		}
		if p == nil || (p.CompanyID != own.id && p.PartnerCompanyID != own.id) {
			return apperr.NotFound("IntercompanyPayment", id)
		}
		other := p.PartnerCompanyID
		if other == own.id {
			other = p.CompanyID
		}
		there, err := s.sisterDesk(txCtx, own, other)
		if apperr.IsForbidden(err) {
			return apperr.Forbidden("This payment is booked in another company too, where you have no role. Ask someone who works in both.")
		}
		if err != nil {
			return err
		}
		both = sides{payer: own.in(txCtx), receiver: there.in(txCtx)}
		if p.CompanyID != own.id {
			both.payer, both.receiver = both.receiver, both.payer
		}
		if err := s.requireBothBooks(both, plugincaps.ActionEdit, p.Kind); err != nil {
			return err
		}
		if p.Status == types.SisterPaymentVoided {
			repeated = true
			return nil
		}
		return s.voidIntercompanyPayment(txCtx, both, p, reason)
	})
	if err != nil {
		return nil, err
	}
	if !repeated {
		s.afterSisterPayment(ctx, sides{payer: both.payer.in(ctx), receiver: both.receiver.in(ctx)}, p, "void_sister_payment")
	}
	return s.sisterPaymentViewOrFallback(ctx, own, p, repeated), nil
}

func (s *DefaultService) voidIntercompanyPayment(ctx context.Context, both sides, p *types.IntercompanyPayment, reason string) error {
	if p.Kind != types.SisterPaysBack {
		repaid, err := s.financeRepo.RepaidAfter(ctx, p)
		if err != nil {
			return err
		}
		if repaid {
			return apperr.Conflict("Money was paid back after this payment. Take the repayment back first.")
		}
	}
	posted, now := *p, time.Now()
	var err error
	if p.VoidJournalID, err = s.reverseSisterJournal(both.payer, p, p.JournalID, p.Number, reason, now); err != nil {
		return err
	}
	if p.Kind == types.SisterPaysBill {
		voided, err := s.VoidPaymentAccounting(context.WithValue(both.receiver.ctx, sisterPaymentKey{}, p.PartnerDueAccountID), types.VoidPaymentAccountingRequest{
			PaymentID: p.PartnerPaymentID, TenantID: p.TenantID, CompanyID: both.receiver.id, Reason: reason,
		})
		if err != nil {
			return err
		}
		p.PartnerVoidJournalID = voided.JournalID
	} else if p.PartnerVoidJournalID, err = s.reverseSisterJournal(both.receiver, p, p.PartnerJournalID, p.PartnerNumber, reason, now); err != nil {
		return err
	}
	p.Status, p.VoidReason, p.VoidedAt, p.VoidedByID = types.SisterPaymentVoided, reason, &now, both.payer.user
	if err := s.financeRepo.MarkIntercompanyPaymentVoided(ctx, p); err != nil {
		return err
	}
	for _, side := range []struct {
		desk                  companyDesk
		number, journal, void string
	}{{both.payer, p.Number, p.JournalID, p.VoidJournalID}, {both.receiver, p.PartnerNumber, p.PartnerJournalID, p.PartnerVoidJournalID}} {
		// The statement line either side was matched to is some other movement.
		if err := s.unmatchLinesOfJournal(side.desk.ctx, tenant.ResolvedScope{Scope: tenant.FromContext(side.desk.ctx)}, side.journal); err != nil {
			return err
		}
		if err := s.recordAudit(side.desk.ctx, p.TenantID, side.desk.id, "IntercompanyPayment", p.ID, "void_sister_payment", map[string]any{
			"number": side.number, "void_journal_id": side.void, "reason": reason,
		}); err != nil {
			return err
		}
		if err := crud.PublishStatusChange(side.desk.ctx, sisterPaymentEntity, p.ID,
			sisterPaymentEvent(&posted, side.desk.id), sisterPaymentEvent(p, side.desk.id)); err != nil {
			return err
		}
	}
	return nil
}

// reverseSisterJournal mirrors one side's journal, dated the day it is taken
// back as a voided payment is, so both companies' books move on the same day.
func (s *DefaultService) reverseSisterJournal(d companyDesk, p *types.IntercompanyPayment, journalID, number, reason string, now time.Time) (string, error) {
	lines, err := s.reversalLinesForJournal(d.ctx, p.TenantID, d.id, journalID)
	if err != nil {
		return "", err
	}
	reversal, err := s.postReversal(d.ctx, p.TenantID, d.id, lines, reversalPosting{
		created: now, date: s.voidDay(d.ctx, d.id), referenceType: intercompanyReference, referenceID: p.ID, number: number,
		key: documentJournalKey("intercompany_payment_void", p.ID), description: "Void of " + number, reason: reason,
	})
	if err != nil {
		return "", err
	}
	return reversal.ID, nil
}

const sisterPaymentsPage = 50

// GetSisterPayments lists what the company at work and its sister companies
// paid for each other, newest first.
func (s *DefaultService) GetSisterPayments(ctx context.Context, req types.SisterPaymentsRequest) (*types.SisterPayments, error) {
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	page := min(max(req.Page, 1), 10_000)
	rows, err := s.financeRepo.IntercompanyPayments(ctx, own.tenantID, own.id, sisterPaymentsPage+1, (page-1)*sisterPaymentsPage)
	if err != nil {
		return nil, err
	}
	out := &types.SisterPayments{More: len(rows) > sisterPaymentsPage}
	if out.More {
		rows = rows[:sisterPaymentsPage]
	}
	out.Items, err = s.sisterPaymentViews(ctx, own, rows)
	return out, err
}

// sisterPaymentViewOrFallback returns the committed payment view, falling
// back to the persisted row if enriching names/permissions fails after commit.
func (s *DefaultService) sisterPaymentViewOrFallback(ctx context.Context, own companyDesk, p *types.IntercompanyPayment, repeated bool) *types.SisterPayment {
	out, err := s.sisterPaymentViews(ctx, own, []types.IntercompanyPayment{*p})
	if err == nil && len(out) > 0 {
		out[0].AlreadyRecorded = repeated
		return &out[0]
	}
	slog.WarnContext(ctx, "finance.intercompany_payment.view_failed",
		slog.String("payment_id", p.ID),
		slog.Any("err", err),
	)
	paid := p.CompanyID == own.id
	view := types.SisterPayment{
		ID: p.ID, Paid: paid, Kind: p.Kind, Status: p.Status,
		Date: p.Date.Format(time.DateOnly), Amount: p.Amount, Currency: p.Currency,
		Reference: p.Reference, Notes: p.Notes, VoidReason: p.VoidReason,
		Number: p.Number, JournalID: p.JournalID,
		AlreadyRecorded: repeated,
	}
	if !paid {
		view.Number, view.JournalID, view.BillID = p.PartnerNumber, p.PartnerJournalID, p.BillID
	}
	return &view
}

// sisterPaymentViews are payments as the company at the desk sees them.
func (s *DefaultService) sisterPaymentViews(ctx context.Context, own companyDesk, rows []types.IntercompanyPayment) ([]types.SisterPayment, error) {
	type partner struct {
		known   bool
		name    string
		canVoid map[bool]bool // by whether it holds a bill's payment
	}
	partners := map[string]partner{}
	names := map[string]string{}
	name := func(entity, field, id string) (string, error) {
		if id == "" {
			return "", nil
		}
		if known, ok := names[id]; ok {
			return known, nil
		}
		found, err := s.partyName(ctx, own, entity, field, id)
		names[id] = found
		return found, err
	}
	out := make([]types.SisterPayment, 0, len(rows))
	for _, p := range rows {
		paid := p.CompanyID == own.id
		view := types.SisterPayment{
			ID: p.ID, Paid: paid, Kind: p.Kind, Status: p.Status, Date: p.Date.Format(time.DateOnly), Amount: p.Amount, Currency: p.Currency,
			Reference: p.Reference, Notes: p.Notes, VoidReason: p.VoidReason, Number: p.Number, JournalID: p.JournalID,
		}
		other, account := p.PartnerCompanyID, p.AccountID
		if !paid {
			view.Number, view.JournalID, view.BillID = p.PartnerNumber, p.PartnerJournalID, p.BillID
			other, account = p.CompanyID, p.PartnerAccountID
		}
		var err error
		if view.Account, err = name("Account", "account_name", account); err != nil {
			return nil, err
		}
		if view.BillNumber, err = name("Invoice", "invoice_number", view.BillID); err != nil {
			return nil, err
		}
		known, seen := partners[other]
		if !seen {
			there, err := s.sisterDesk(ctx, own, other)
			if err != nil && !apperr.IsForbidden(err) {
				return nil, err
			}
			if err == nil {
				books := s.may(own, "journalentry", plugincaps.ActionEdit) && s.may(there, "journalentry", plugincaps.ActionEdit)
				known = partner{known: true, name: there.name, canVoid: map[bool]bool{false: books, true: books && s.may(there, "payment", plugincaps.ActionEdit)}}
			}
			partners[other] = known
		}
		if known.known {
			view.Known, view.CompanyID, view.Name = true, other, known.name
			mine := paid || p.Kind != types.SisterPaysBill || s.may(own, "payment", plugincaps.ActionEdit)
			view.CanVoid = p.Status == types.SisterPaymentPosted && mine && known.canVoid[paid && p.Kind == types.SisterPaysBill]
		}
		out = append(out, view)
	}
	return out, nil
}

// maxSisterChoices caps each list a payment for the other company is booked on.
const maxSisterChoices = 200

// GetSisterPaymentChoices reads what a payment for another company can be
// booked on there: its open bills, expense accounts and money accounts, and
// what this company owes it.
func (s *DefaultService) GetSisterPaymentChoices(ctx context.Context, req types.SisterPaymentChoicesRequest) (*types.SisterPaymentChoices, error) {
	own, err := s.ownDesk(ctx)
	if err != nil {
		return nil, err
	}
	there, err := s.sisterDesk(ctx, own, req.CompanyID)
	if err != nil {
		return nil, err
	}
	if err := s.requireAt(there, plugincaps.ActionCreate, "journalentry"); err != nil {
		return nil, err
	}
	out := &types.SisterPaymentChoices{
		Currency: there.currency, Bills: []types.SisterBillChoice{}, Expenses: []types.SisterAccountChoice{}, MoneyAccounts: []types.SisterAccountChoice{},
	}
	if out.OwedByUs, err = s.owedBetween(ctx, own.tenantID, there.id, own.id); err != nil {
		return nil, err
	}
	rows, err := s.Repo().ListData(there.ctx, "Account", map[string]any{
		"tenant_id": there.tenantID, "company_id": there.id, "is_active": true, "deleted_at": nil, "__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	slices.SortFunc(rows, func(a, b map[string]any) int {
		return strings.Compare(crud.Stringify(a["account_code"]), crud.Stringify(b["account_code"]))
	})
	for _, a := range rows {
		choice := types.SisterAccountChoice{ID: crud.Stringify(a["id"]), Code: crud.Stringify(a["account_code"]), Name: crud.Stringify(a["account_name"])}
		switch {
		case transferAccounts.has(a):
			out.MoneyAccounts = append(out.MoneyAccounts, choice)
		case strings.EqualFold(crud.Stringify(a["account_type"]), "expense"):
			out.Expenses = append(out.Expenses, choice)
		}
	}
	if !s.may(there, "payment", plugincaps.ActionCreate) {
		return out, nil
	}
	back, err := s.sisterLinkTo(there, own.id)
	if err != nil {
		return nil, err
	}
	out.Bills, err = s.financeRepo.OpenBillsToPay(there.ctx, there.tenantID, there.id, back.SupplierID, maxSisterChoices)
	return out, err
}
