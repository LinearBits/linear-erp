package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ApplyToOpenInvoices settles the order's issued, unpaid invoices with what its
// deposits hold.
func (s *DefaultService) ApplyToOpenInvoices(ctx context.Context, orderID string) error {
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	return s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.applyOrderDeposits(txCtx, d, orderID); err != nil {
			return err
		}
		return s.syncOrderPaymentStatus(txCtx, d.tenantID, d.companyID, orderID, false)
	})
}

// applyOrderDeposits settles a sales order's issued, unpaid invoices with what
// the order's deposits hold: the oldest invoice first, from the oldest deposit.
func (s *DefaultService) applyOrderDeposits(ctx context.Context, d depositScope, orderID string) error {
	owner := plugincaps.DepositOwner{Type: plugincaps.DepositForSalesOrder, ID: orderID}
	// Most orders have no deposit: they lock nothing more.
	deposits, err := s.depositsOf(ctx, d, owner, false)
	if err != nil || heldTotal(deposits, d) <= 0 {
		return err
	}
	if err := s.lockDepositOwner(ctx, d, owner); err != nil {
		return err
	}
	customerID := crud.Stringify(deposits[0].row["customer_id"])
	if _, err := s.lockDepositCustomer(ctx, d, customerID); err != nil {
		return err
	}
	if deposits, err = s.depositsOf(ctx, d, owner, true); err != nil {
		return err
	}
	invoices, _, err := s.invoices.Repo().ListForUpdate(ctx, "Invoice", map[string]any{
		"tenant_id": d.tenantID, "company_id": d.companyID, "sales_order_id": orderID, "invoice_type": invoicekind.TypeSales,
		"status": map[string]any{"$in": payableInvoiceStatuses}, "balance_due": map[string]any{"$gt": 0}, "__skip_total": true, "__full_row": true,
	}, 500, 0)
	if err != nil {
		return fmt.Errorf("list the order's invoices: %w", err)
	}
	sortByDate(invoices)
	for _, inv := range invoices {
		if documentCurrency(inv, d.base) != d.base || crud.Stringify(inv["customer_id"]) != customerID {
			continue
		}
		if err := s.applyDeposits(ctx, d, deposits, inv, math.MaxFloat64, ""); err != nil {
			return err
		}
	}
	return s.refreshPartyBalances(ctx, d.tenantID, d.companyID, customerID, "", false)
}

// applyDeposits settles up to limit of a locked invoice from the given locked
// deposits, oldest first.
func (s *DefaultService) applyDeposits(ctx context.Context, d depositScope, deposits []*heldDeposit, inv map[string]any, limit float64, key string) error {
	if currency := documentCurrency(inv, d.base); currency != d.base {
		return apperr.Validation(fmt.Sprintf("a deposit is in %s and cannot settle an invoice in %s", d.base, currency))
	}
	customerID := crud.Stringify(inv["customer_id"])
	number := crud.Stringify(inv["invoice_number"])
	for _, h := range deposits {
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return err
		}
		take := d.round(math.Min(math.Min(h.held, due), limit))
		if take <= 0 {
			continue
		}
		if other := crud.Stringify(h.row["customer_id"]); other != customerID {
			return apperr.Validation(fmt.Sprintf("deposit %s was paid by another customer than the invoice's", h.number))
		}
		useKey := ""
		if key != "" {
			useKey = key + ":" + h.id
		}
		on, err := s.depositUseDay(ctx, d, h.day, inv)
		if err != nil {
			return err
		}
		a, err := s.allocate(ctx, d.tenantID, d.companyID, inv, types.AllocationPayment, h.id, take, on, useKey)
		if err != nil {
			return err
		}
		use := types.DepositUse{
			TenantID: d.tenantID, CompanyID: d.companyID, DepositID: h.id, Kind: plugincaps.DepositApplied,
			Amount: take, TaxAmount: h.taxOf(take, d), UsedOn: a.AllocatedOn, InvoiceID: a.InvoiceID, AllocationID: a.ID,
			IdempotencyKey: useKey, CreatedBy: tenant.FromContext(ctx).UserID,
		}
		if err := s.financeRepo.CreateDepositUse(ctx, &use); err != nil {
			return fmt.Errorf("record applied deposit: %w", err)
		}
		receivable, err := s.postingAccount(ctx, d.tenantID, d.companyID, "accounts_receivable")
		if err != nil {
			return err
		}
		what := "Deposit " + h.number + " applied to invoice " + number
		if err := s.postDepositJournal(ctx, d, depositJournal{
			key: documentJournalKey("deposit_use", use.ID), paymentID: h.id, number: h.number, day: a.AllocatedOn, description: what,
		}, append(h.releaseLines(use, d, what), types.TransactionLedger{
			AccountID: receivable, AccountType: "accounts_receivable", CustomerID: customerID, Credit: take, Notes: what,
		})); err != nil {
			return err
		}
		h.use(use, d)
		if limit != math.MaxFloat64 {
			limit = d.round(limit - take)
		}
	}
	return nil
}

// depositUseDay is the day a deposit settles an invoice: the first day both were
// there, or today when the books of that day are closed since.
func (s *DefaultService) depositUseDay(ctx context.Context, d depositScope, taken time.Time, inv map[string]any) (time.Time, error) {
	return s.openPostingDay(ctx, d.tenantID, d.companyID, notBeforeInvoice(taken, inv))
}

// openPostingDay is day, or today when the books of that day are closed.
func (s *DefaultService) openPostingDay(ctx context.Context, tenantID, companyID string, day time.Time) (time.Time, error) {
	closed, err := s.checkPostingPeriod(ctx, tenantID, companyID, day)
	var refusal *apperr.AppError
	switch {
	case errors.As(err, &refusal) && refusal.Code == apperr.CodeValidation, err == nil && closed != nil:
		return s.voidDay(ctx, companyID), nil
	case err != nil:
		return time.Time{}, err
	}
	return day, nil
}

// releaseLines take a use off what the company owes: the liability, and the tax
// booked with it.
func (h *heldDeposit) releaseLines(u types.DepositUse, d depositScope, note string) []types.TransactionLedger {
	lines := []types.TransactionLedger{{
		AccountID: h.liability, AccountType: depositLiability, CustomerID: crud.Stringify(h.row["customer_id"]),
		Debit: d.round(u.Amount - u.TaxAmount), Notes: note,
	}}
	if u.TaxAmount > 0 {
		lines = append(lines, types.TransactionLedger{AccountID: h.taxAccount, AccountType: "sales_tax_payable", Debit: u.TaxAmount, Notes: note})
	}
	return lines
}

// takeBackDepositUse holds a used part of a deposit again: its journal is
// reversed, and an invoice it settled is owed again. A refunded part has no
// journal of its own; its payment's is reversed by who voids the refund.
func (s *DefaultService) takeBackDepositUse(ctx context.Context, d depositScope, u types.DepositUse, reason string) error {
	taken, err := s.financeRepo.VoidDepositUse(ctx, d.tenantID, d.companyID, u.ID, tenant.FromContext(ctx).UserID)
	if err != nil {
		return fmt.Errorf("take back deposit use: %w", err)
	}
	if !taken || u.Kind == plugincaps.DepositRefunded {
		return nil
	}
	if u.AllocationID != "" {
		if err := s.voidOneAllocation(ctx, d.tenantID, d.companyID, u.AllocationID); err != nil {
			return err
		}
	}
	original, err := s.postedJournalByDedupeKey(ctx, d.tenantID, d.companyID, documentJournalKey("deposit_use", u.ID))
	if err != nil {
		return fmt.Errorf("deposit journal lookup: %w", err)
	}
	if original == nil {
		return nil
	}
	lines, err := s.reversalLinesForJournal(ctx, d.tenantID, d.companyID, original.ID)
	if err != nil {
		return err
	}
	description := "Reversal: " + original.Description
	if reason = strings.TrimSpace(reason); reason != "" {
		description += " (" + reason + ")"
	}
	_, err = s.postReversal(ctx, d.tenantID, d.companyID, lines, reversalPosting{
		created: time.Now(), date: s.voidDay(ctx, d.companyID), referenceType: "payment", referenceID: u.DepositID,
		number: original.ReferenceNumber, key: documentJournalKey("deposit_use_void", u.ID), description: description,
	})
	return err
}

// voidOneAllocation gives one allocation's amount back to its invoice.
func (s *DefaultService) voidOneAllocation(ctx context.Context, tenantID, companyID, allocationID string) error {
	a, err := s.financeRepo.VoidInvoiceAllocation(ctx, tenantID, companyID, allocationID)
	if err != nil {
		return fmt.Errorf("void allocation: %w", err)
	}
	if a == nil {
		return nil
	}
	return s.giveBackAllocation(ctx, tenantID, companyID, *a)
}

// giveBackInvoiceDeposits takes the deposits off an invoice that is being
// voided: the money is held for its order again. inv is brought to what is
// left paid.
func (s *DefaultService) giveBackInvoiceDeposits(ctx context.Context, tenantID, companyID string, inv map[string]any) error {
	id := crud.Stringify(inv["id"])
	uses, err := s.financeRepo.LiveDepositUsesOfInvoice(ctx, tenantID, companyID, id)
	if err != nil {
		return fmt.Errorf("deposits on the invoice: %w", err)
	}
	if len(uses) == 0 {
		return nil
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	for _, u := range uses {
		if err := s.takeBackDepositUse(ctx, d, u, "invoice "+crud.Stringify(inv["invoice_number"])+" voided"); err != nil {
			return err
		}
	}
	fresh, err := s.invoices.Repo().Get(ctx, "Invoice", id)
	if err != nil {
		return fmt.Errorf("reload invoice: %w", err)
	}
	inv["amount_paid"], inv["balance_due"] = fresh["amount_paid"], fresh["balance_due"]
	return nil
}

// OrderMoney is what a sales order's issued invoices bill and what of it is
// settled.
func (s *DefaultService) OrderMoney(ctx context.Context, orderID string) (plugincaps.OrderMoney, error) {
	d, err := s.depositScope(ctx)
	if err != nil {
		return plugincaps.OrderMoney{}, err
	}
	o, err := s.financeRepo.OrderSettlement(ctx, d.tenantID, d.companyID, orderID)
	if err != nil {
		return plugincaps.OrderMoney{}, fmt.Errorf("order settlement: %w", err)
	}
	return plugincaps.OrderMoney{Invoiced: d.round(o.Invoiced), Settled: d.round(o.Settled)}, nil
}

// syncOrderPaymentStatus writes how much of a sales order is paid for: what its
// deposits hold and what its issued invoices have settled, against its total. A
// fully invoiced order is paid once none of its invoices is owed.
//
// touch writes the order also when nothing changed. Whoever moves an order's
// deposits passes it, so another transaction that read the order before (one
// issuing its invoice, or taking a second deposit) fails to lock it and runs
// again with the money in sight.
func (s *DefaultService) syncOrderPaymentStatus(ctx context.Context, tenantID, companyID, orderID string, touch bool) error {
	if orderID = strings.TrimSpace(orderID); orderID == "" {
		return nil
	}
	order, err := s.Repo().Get(ctx, "SalesOrder", orderID)
	if err != nil && !apperr.IsNotFound(err) {
		return fmt.Errorf("load sales order: %w", err)
	}
	if order == nil || !rowInScope(order, tenantID, companyID) {
		return nil
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return err
	}
	settled, err := s.financeRepo.OrderSettlement(ctx, tenantID, companyID, orderID)
	if err != nil {
		return fmt.Errorf("order settlement: %w", err)
	}
	deposits, err := s.depositsOf(ctx, d, plugincaps.DepositOwner{Type: plugincaps.DepositForSalesOrder, ID: orderID}, false)
	if err != nil {
		return err
	}
	paid := d.minor(settled.Settled) + d.minor(heldTotal(deposits, d))
	total := d.minor(conv.ToFloat64(order["total"]))
	status := "unpaid"
	switch {
	case lowerStatus(order["status"]) == "invoiced" && settled.Invoices > 0 && d.minor(settled.Due) == 0,
		total > 0 && paid >= total:
		status = "paid"
	case paid > 0:
		status = "partially_paid"
	}
	if !touch && crud.Stringify(order["payment_status"]) == status {
		return nil
	}
	if _, err := s.Repo().Update(ctx, "SalesOrder", orderID, map[string]any{"payment_status": status}); err != nil {
		return fmt.Errorf("record the order's payment status: %w", err)
	}
	return s.announce(ctx, "SalesOrder", orderID, "", order, nil)
}
