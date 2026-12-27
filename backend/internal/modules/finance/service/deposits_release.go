package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxDepositReason = 500

// ReleaseDeposit lets go of money held for a document: it settles an invoice,
// goes back to the customer, or stays with the company for a reason.
//
// A refund an active customer_refund chain covers waits for its approvers when
// it is paid from an account; nothing leaves the deposit before they decide. At
// a till there is nobody to wait for, so it is refused there.
func (s *DefaultService) ReleaseDeposit(ctx context.Context, req plugincaps.ReleaseDepositRequest) (*plugincaps.DepositRelease, error) {
	ctx = s.ContextWithOp(ctx, "ReleaseDeposit")
	owner, err := validDepositOwner(req.For)
	if err != nil {
		return nil, err
	}
	req.For = owner
	if req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey); req.IdempotencyKey == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	req.Reason, req.DepositID = strings.TrimSpace(req.Reason), strings.TrimSpace(req.DepositID)
	if len([]rune(req.Reason)) > maxDepositReason {
		return nil, apperr.Validation(fmt.Sprintf("the reason must be at most %d characters", maxDepositReason))
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return nil, err
	}
	if req.Amount != 0 {
		if req.Amount, err = d.amount(req.Amount); err != nil {
			return nil, err
		}
	}
	day, err := s.depositDay(ctx, d.companyID, req.Day)
	if err != nil {
		return nil, err
	}
	var out *plugincaps.DepositRelease
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		switch req.Outcome {
		case plugincaps.DepositApplied:
			out, err = s.settleWithDeposit(txCtx, d, req)
		case plugincaps.DepositKept:
			out, err = s.keepDeposit(txCtx, d, req, day)
		case plugincaps.DepositRefunded:
			out, err = s.refundDeposit(txCtx, d, req, day)
		case plugincaps.DepositSold:
			out, err = s.sellDeposit(txCtx, d, req, day)
		default:
			err = apperr.Validation(`a deposit is "applied", "refunded", "kept" or "sold"`)
		}
		if err != nil || out.Replayed {
			return err
		}
		if owner.Type == plugincaps.DepositForSalesOrder {
			return s.syncOrderPaymentStatus(txCtx, d.tenantID, d.companyID, owner.ID, true)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !out.Replayed {
		logging.LogAuditTrail(ctx, "finance.deposit."+req.Outcome, "Payment", out.RefundID, "release_deposit",
			slog.String("reference_type", owner.Type), slog.String("reference_id", owner.ID), slog.String("status", out.Status))
	}
	return out, nil
}

// lockedDeposits locks the deposits a release takes from: the one it names, or
// all of the document's.
func (s *DefaultService) lockedDeposits(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest) ([]*heldDeposit, error) {
	all, err := s.depositsOf(ctx, d, req.For, true)
	if err != nil || req.DepositID == "" {
		return all, err
	}
	for _, h := range all {
		if h.id == req.DepositID {
			return []*heldDeposit{h}, nil
		}
	}
	return nil, apperr.NotFound("Deposit", req.DepositID)
}

// releasedBefore answers a repeated request that applied or kept deposits.
func releasedBefore(deposits []*heldDeposit, d depositScope, req plugincaps.ReleaseDepositRequest) (*plugincaps.DepositRelease, error) {
	var amount float64
	found := false
	for _, h := range deposits {
		for _, u := range h.uses {
			if u.IdempotencyKey != req.IdempotencyKey+":"+h.id {
				continue
			}
			if u.Kind != req.Outcome || u.InvoiceID != strings.TrimSpace(req.InvoiceID) || u.SaleID != strings.TrimSpace(req.SaleID) {
				return nil, apperr.Conflict("idempotency_key already belongs to a different use of the deposit")
			}
			found, amount = true, amount+u.Amount
		}
	}
	if !found {
		return nil, nil
	}
	if req.Amount > 0 && d.minor(req.Amount) != d.minor(amount) {
		return nil, apperr.Conflict("idempotency_key already belongs to a different use of the deposit")
	}
	return &plugincaps.DepositRelease{Amount: d.round(amount), Status: "completed", Held: heldTotal(deposits, d), Replayed: true}, nil
}

// releaseAmount is how much a release takes: what it asks for, or all that is
// held and not promised to a refund that waits for approval.
func (s *DefaultService) releaseAmount(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, deposits []*heldDeposit, except string) (float64, error) {
	held := heldTotal(deposits, d)
	waiting, err := s.depositRefundsAwaiting(ctx, d, req.For, except)
	if err != nil {
		return 0, err
	}
	free := d.round(math.Max(held-waiting, 0))
	switch {
	case held <= 0:
		return 0, apperr.Validation("No money is held for this document any more.")
	case free <= 0:
		return 0, apperr.Validation(fmt.Sprintf("A refund of %s is waiting for approval. Decide it first.", d.text(waiting)))
	case req.Amount == 0:
		return free, nil
	case d.minor(req.Amount) > d.minor(free):
		message := fmt.Sprintf("The amount is more than the %s still held.", d.text(free))
		if waiting > 0 {
			message = fmt.Sprintf("The amount is more than the %s still held. A refund of %s is waiting for approval.", d.text(free), d.text(waiting))
		}
		return 0, apperr.Validation(message)
	}
	return req.Amount, nil
}

// refuseBeforeDeposits refuses to let go of money before it came in.
func refuseBeforeDeposits(deposits []*heldDeposit, take float64, day time.Time) error {
	for _, h := range deposits {
		if take <= 0 {
			return nil
		}
		if h.held <= 0 {
			continue
		}
		if day.Before(h.day) {
			return apperr.Validation(fmt.Sprintf("Deposit %s was taken on %s. Use that date or a later one.", h.number, h.day.Format(time.DateOnly)))
		}
		take -= h.held
	}
	return nil
}

// settleWithDeposit applies deposits to an issued invoice.
func (s *DefaultService) settleWithDeposit(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest) (*plugincaps.DepositRelease, error) {
	req.InvoiceID = strings.TrimSpace(req.InvoiceID)
	if req.InvoiceID == "" {
		return nil, apperr.Validation("invoice_id is required")
	}
	deposits, err := s.lockedDeposits(ctx, d, req)
	if err != nil {
		return nil, err
	}
	if replay, err := releasedBefore(deposits, d, req); err != nil || replay != nil {
		return replay, err
	}
	amount, err := s.releaseAmount(ctx, d, req, deposits, "")
	if err != nil {
		return nil, err
	}
	inv, err := s.lockInvoiceRow(ctx, d.tenantID, d.companyID, req.InvoiceID)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, apperr.NotFound("Invoice", req.InvoiceID)
	}
	if invoicekind.Classify(crud.Stringify(inv["invoice_type"])) != invoicekind.Sales {
		return nil, apperr.Validation("a deposit settles a sales invoice")
	}
	due, err := invoiceSettlementAmount(inv, "balance_due")
	if err != nil {
		return nil, err
	}
	if req.Amount == 0 {
		amount = d.round(math.Min(amount, due))
	}
	if amount <= 0 {
		return nil, apperr.Validation("nothing is owed on this invoice")
	}
	if d.minor(amount) > d.minor(due) {
		return nil, apperr.Validation(fmt.Sprintf("the amount is more than the %s owed on the invoice", d.text(due)))
	}
	if err := s.applyDeposits(ctx, d, deposits, inv, amount, req.IdempotencyKey); err != nil {
		return nil, err
	}
	if err := s.refreshPartyBalances(ctx, d.tenantID, d.companyID, crud.Stringify(inv["customer_id"]), "", false); err != nil {
		return nil, err
	}
	return &plugincaps.DepositRelease{Amount: amount, Status: "completed", Held: heldTotal(deposits, d)}, nil
}

// keepDeposit makes held money the company's own: the liability becomes income
// on the account chosen. Tax booked when the deposit came in stays due.
func (s *DefaultService) keepDeposit(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, day time.Time) (*plugincaps.DepositRelease, error) {
	if req.Reason == "" {
		return nil, apperr.Validation("Say why the deposit is kept.")
	}
	req.InvoiceID = ""
	deposits, err := s.lockedDeposits(ctx, d, req)
	if err != nil {
		return nil, err
	}
	if replay, err := releasedBefore(deposits, d, req); err != nil || replay != nil {
		return replay, err
	}
	account, err := s.incomeAccount(ctx, d, req.AccountID)
	if err != nil {
		return nil, err
	}
	amount, err := s.releaseAmount(ctx, d, req, deposits, "")
	if err != nil {
		return nil, err
	}
	if err := refuseBeforeDeposits(deposits, amount, day); err != nil {
		return nil, err
	}
	accountID := crud.Stringify(account["id"])
	err = s.takeFromDeposits(ctx, d, deposits, amount, func(h *heldDeposit, use types.DepositUse) error {
		use.Kind, use.UsedOn, use.AccountID, use.Reason = plugincaps.DepositKept, day, accountID, req.Reason
		use.IdempotencyKey = req.IdempotencyKey + ":" + h.id
		if err := s.financeRepo.CreateDepositUse(ctx, &use); err != nil {
			return fmt.Errorf("record kept deposit: %w", err)
		}
		what := "Deposit " + h.number + " kept: " + req.Reason
		net := d.round(use.Amount - use.TaxAmount)
		return s.postDepositJournal(ownJournal(ctx), d, depositJournal{
			key: documentJournalKey("deposit_use", use.ID), paymentID: h.id, number: h.number, day: day, description: what,
			registerID: strings.TrimSpace(req.RegisterID),
		}, []types.TransactionLedger{
			{AccountID: h.liability, AccountType: depositLiability, CustomerID: crud.Stringify(h.row["customer_id"]), Debit: net, Notes: what},
			{AccountID: accountID, AccountType: accountSubtype(account), Credit: net, Notes: what},
		})
	})
	if err != nil {
		return nil, err
	}
	return &plugincaps.DepositRelease{Amount: amount, Status: "completed", Held: heldTotal(deposits, d)}, nil
}

// sellDeposit lets a till sale take held money as its tender. The sale's own
// journal takes it off the liability, so nothing is posted here; the use says
// where the money went, and is taken back with the sale's void.
func (s *DefaultService) sellDeposit(ctx context.Context, d depositScope, req plugincaps.ReleaseDepositRequest, day time.Time) (*plugincaps.DepositRelease, error) {
	if req.SaleID = strings.TrimSpace(req.SaleID); req.SaleID == "" {
		return nil, apperr.Validation("sale_id is required")
	}
	req.InvoiceID = ""
	deposits, err := s.lockedDeposits(ctx, d, req)
	if err != nil {
		return nil, err
	}
	if replay, err := releasedBefore(deposits, d, req); err != nil || replay != nil {
		return replay, err
	}
	amount, err := s.releaseAmount(ctx, d, req, deposits, "")
	if err != nil {
		return nil, err
	}
	if err := refuseBeforeDeposits(deposits, amount, day); err != nil {
		return nil, err
	}
	err = s.takeFromDeposits(ctx, d, deposits, amount, func(h *heldDeposit, use types.DepositUse) error {
		if use.TaxAmount > 0 {
			return apperr.Validation(fmt.Sprintf("Deposit %s booked tax when it came in, so it settles an invoice, not a till sale.", h.number))
		}
		use.Kind, use.UsedOn, use.SaleID = plugincaps.DepositSold, day, req.SaleID
		use.IdempotencyKey = req.IdempotencyKey + ":" + h.id
		if err := s.financeRepo.CreateDepositUse(ctx, &use); err != nil {
			return fmt.Errorf("record sold deposit: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &plugincaps.DepositRelease{Amount: amount, Status: "completed", Held: heldTotal(deposits, d)}, nil
}

// takeFromDeposits takes amount out of the deposits, oldest first, and hands
// each part to record.
func (s *DefaultService) takeFromDeposits(ctx context.Context, d depositScope, deposits []*heldDeposit, amount float64, record func(*heldDeposit, types.DepositUse) error) error {
	left := amount
	for _, h := range deposits {
		take := d.round(math.Min(h.held, left))
		if take <= 0 {
			continue
		}
		use := types.DepositUse{
			TenantID: d.tenantID, CompanyID: d.companyID, DepositID: h.id, Amount: take, TaxAmount: h.taxOf(take, d),
			CreatedBy: tenant.FromContext(ctx).UserID,
		}
		if err := record(h, use); err != nil {
			return err
		}
		h.use(use, d)
		left = d.round(left - take)
	}
	return nil
}

// incomeAccount is an active income account of the company.
func (s *DefaultService) incomeAccount(ctx context.Context, d depositScope, ref string) (map[string]any, error) {
	if ref = strings.TrimSpace(ref); ref == "" {
		return nil, apperr.Validation("Choose the income account the kept money goes to.")
	}
	account, err := s.activeChartAccount(ctx, d.tenantID, d.companyID, ref, "income account")
	if err != nil {
		return nil, err
	}
	switch lowerStatus(account["account_type"]) {
	case "revenue", "income", "other_income":
		return account, nil
	}
	return nil, apperr.Validation("A kept deposit goes to an income account.")
}
