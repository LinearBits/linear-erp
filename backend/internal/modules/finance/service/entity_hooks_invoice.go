package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// guardSaleInvoiceUpdate refuses a generic edit of a sale's invoice
// (sales/POS checkout): its content, and cancelling or voiding it.
func (s *DefaultService) guardSaleInvoiceUpdate(ctx context.Context, id string, merged map[string]any) error {
	old, err := hookRow(s.Repo().Get(ctx, "Invoice", id))
	if err != nil {
		return err
	}
	if old == nil || !invoiceIsPOSSale(old) {
		return nil
	}
	if changed := invoiceLockedChanges(ctx, old, merged, saleInvoiceLockedFields); len(changed) > 0 {
		return apperr.Conflict("this invoice belongs to a sale; " + strings.Join(changed, ", ") + " change only through a return or void of the sale")
	}
	switch lowerStatus(merged["status"]) {
	case "cancelled", "voided":
		if lowerStatus(old["status"]) != lowerStatus(merged["status"]) {
			return apperr.Conflict("this invoice belongs to a sale; void or return the sale instead")
		}
	}
	return nil
}

// invoiceLeavesIssue reports a save that moves an issued invoice back to draft.
// Draft is the only status whose lines can be edited, and issuing already
// posted the journal and issued the stock, so a save may not reopen it: cancel
// the invoice and create a new one.
func invoiceLeavesIssue(oldStatus, newStatus string) bool {
	if newStatus != "draft" {
		return false
	}
	return oldStatus != "" && oldStatus != "draft"
}

// guardIssuedInvoiceStatus refuses to reopen an issued invoice as a draft.
func (s *DefaultService) guardIssuedInvoiceStatus(ctx context.Context, id string, merged map[string]any) error {
	if lowerStatus(merged["status"]) != "draft" {
		return nil
	}
	old, err := hookRow(s.Repo().Get(ctx, "Invoice", id))
	if err != nil {
		return err
	}
	if old == nil {
		return nil
	}
	if invoiceLeavesIssue(lowerStatus(old["status"]), "draft") {
		return apperr.Conflict("an issued invoice cannot go back to draft; cancel it and create a new invoice")
	}
	return nil
}

// invoicePartyValidator requires the counterparty that matches the invoice
// kind: a customer on sales documents, a supplier on purchase documents.
func invoicePartyValidator(_ context.Context, data map[string]any) error {
	switch invoicekind.Classify(crud.Stringify(data["invoice_type"])) {
	case invoicekind.Purchase, invoicekind.PurchaseCredit:
		if strings.TrimSpace(crud.Stringify(data["supplier_id"])) == "" {
			return apperr.Validation("supplier_id is required for purchase invoices")
		}
	default:
		if strings.TrimSpace(crud.Stringify(data["customer_id"])) == "" {
			return apperr.Validation("customer_id is required")
		}
	}
	return nil
}

// invoiceBeforeVoid reverses a journaled invoice when it is voided or
// cancelled, so AR/AP, revenue and tax do not keep a dead document. An invoice
// with payments applied must have them voided first.
func (s *DefaultService) invoiceBeforeVoid(ctx context.Context, id string, merged map[string]any) error {
	newStatus := lowerStatus(merged["status"])
	if newStatus != "voided" && newStatus != "cancelled" {
		return nil
	}
	// Lock the invoice before looking for its journal: a concurrent
	// processInvoiceAccounting holds this lock while it posts, so the lookup
	// below sees its journal and reverses it instead of voiding around it.
	old, err := s.lockInvoiceForWrite(ctx, id)
	if err != nil || old == nil {
		return err
	}
	tenantID, companyID := crud.Stringify(old["tenant_id"]), crud.Stringify(old["company_id"])
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	oldStatus := lowerStatus(old["status"])
	if !invoiceStatusPostable(oldStatus) || oldStatus == "" {
		return nil
	}
	return s.reverseIssuedInvoice(ctx, id, old, resolved)
}

func (s *DefaultService) lockInvoiceForWrite(ctx context.Context, id string) (map[string]any, error) {
	lockFilters := map[string]any{"id": id, "__skip_total": true}
	if scope := tenant.FromContext(ctx); scope.TenantID != "" {
		lockFilters["tenant_id"] = scope.TenantID
		if scope.CompanyID != "" {
			lockFilters["company_id"] = scope.CompanyID
		}
	}
	locked, _, err := s.invoices.Repo().ListForUpdate(ctx, "Invoice", lockFilters, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock invoice: %w", err)
	}
	if len(locked) == 0 {
		return nil, nil
	}
	return locked[0], nil
}

func (s *DefaultService) reverseIssuedInvoice(ctx context.Context, id string, old map[string]any, resolved tenant.ResolvedScope) error {
	if err := s.withdrawCancelledEInvoice(ctx, resolved, id); err != nil {
		return err
	}
	kind := invoicekind.Classify(crud.Stringify(old["invoice_type"]))
	// An applied credit note's amount_paid is the part applied to invoices, not
	// a payment. Give that back, then void. A payment applied to the note still
	// has to be voided first. The voided note keeps its balance, as a cancelled
	// invoice does (invoices_amount_settlement_chk); nothing counts a voided
	// document's balance.
	if kind.IsCredit() {
		// Part of the note paid back to the party cannot be given back here:
		// the refund is voided first.
		if err := s.refusePaidBackCredit(ctx, resolved.TenantID, resolved.CompanyID, types.AllocationCreditNote, id, "credit note"); err != nil {
			return err
		}
		if err := s.voidAllocations(ctx, resolved.TenantID, resolved.CompanyID, types.AllocationCreditNote, id); err != nil {
			return err
		}
		fresh, err := s.invoices.Repo().Get(ctx, "Invoice", id)
		if err != nil {
			return fmt.Errorf("reload credit note: %w", err)
		}
		if fresh != nil {
			old["amount_paid"] = fresh["amount_paid"]
			old["balance_due"] = fresh["balance_due"]
		}
	}
	// A deposit of the invoice's order is held for the order again.
	if kind == invoicekind.Sales {
		if err := s.giveBackInvoiceDeposits(ctx, resolved.TenantID, resolved.CompanyID, old); err != nil {
			return err
		}
	}
	if conv.ToFloat64(old["amount_paid"]) > 0.00005 {
		return apperr.Validation("void the payments applied to this invoice before voiding it")
	}
	// A live credit note keeps its own reversal of revenue and AR (and its
	// returned stock): reversing the whole invoice under it would undo that
	// part twice, and leave the note crediting a dead invoice.
	if !kind.IsCredit() {
		credited, _, _, err := s.creditedSoFar(ctx, resolved.TenantID, resolved.CompanyID, id, "")
		if err != nil {
			return err
		}
		if credited > 0.00005 {
			return apperr.Validation("cancel the credit notes issued against this invoice before voiding it")
		}
	}
	// A web sales invoice's goods go back to stock; a credit note's returned
	// goods go back out.
	switch kind := invoicekind.Classify(crud.Stringify(old["invoice_type"])); {
	case kind == invoicekind.Sales && !invoiceIsPOSSale(old) && invoiceHasProductLines(old):
		// The order, the customer and then the stock, as the order's deliveries
		// and invoices lock them.
		order, err := s.lockLinkedSalesOrder(ctx, old)
		if err != nil {
			return err
		}
		if err := s.lockInvoiceCustomer(ctx, old); err != nil {
			return err
		}
		if err := s.lockOrderStock(ctx, order, id); err != nil {
			return err
		}
		if err := s.invoiceStock.RestockVoidedInvoice(ctx, old); err != nil {
			return fmt.Errorf("restock cancelled invoice: %w", err)
		}
	case kind == invoicekind.SalesCredit && invoiceHasProductLines(old):
		if err := s.lockInvoiceCustomer(ctx, old); err != nil {
			return err
		}
		if err := s.invoiceStock.UnstockVoidedCreditNote(ctx, old); err != nil {
			return fmt.Errorf("reverse returned goods of cancelled credit note: %w", err)
		}
	}
	err := s.unbillInvoiceSources(ctx, kind, old)
	if err != nil {
		return err
	}
	switch kind {
	case invoicekind.Purchase:
		err = s.withdrawBillAssets(ctx, resolved, id)
	case invoicekind.PurchaseCredit:
		err = s.restoreCreditedAssets(ctx, resolved, old)
	}
	if err != nil {
		return err
	}
	original, err := s.financeRepo.GetJournalByDedupeKey(ctx, resolved.TenantID, resolved.CompanyID, documentJournalKey("invoice", id))
	if err != nil {
		return fmt.Errorf("invoice journal lookup: %w", err)
	}
	if original == nil {
		return s.reopenLinkedSalesOrder(ctx, old)
	}
	prior, err := s.financeRepo.GetJournalByDedupeKey(ctx, resolved.TenantID, resolved.CompanyID, documentJournalKey("invoice_void", id))
	if err != nil {
		return fmt.Errorf("invoice reversal lookup: %w", err)
	}
	if prior != nil {
		if err := s.voidInvoiceTaxEntries(ctx, kind, id); err != nil {
			return err
		}
		return s.reopenLinkedSalesOrder(ctx, old)
	}
	lines, err := s.reversalLinesForJournal(ctx, resolved.TenantID, resolved.CompanyID, original.ID)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		if err := s.voidInvoiceTaxEntries(ctx, kind, id); err != nil {
			return err
		}
		return s.reopenLinkedSalesOrder(ctx, old)
	}
	var total float64
	for _, l := range lines {
		total += l.Debit
	}
	now := time.Now()
	// Dated the day it is voided, as a payment void is: statements, open
	// items and aging take the document off the account at its void instant,
	// so the receivable/payable control account must too. A document dated
	// ahead is reversed on its own day, never before it posted.
	postedAt := s.voidDay(ctx, resolved.CompanyID)
	if original.JournalDate != nil && original.JournalDate.After(postedAt) {
		postedAt = s.accountingDay(ctx, resolved.CompanyID, *original.JournalDate, true)
	}
	number := crud.Stringify(old["invoice_number"])
	journal := &types.Journal{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  resolved.TenantID,
			CompanyID: resolved.CompanyID,
			CreatedAt: now,
			UpdatedAt: now,
		},
		JournalType:     "reversal",
		Status:          "posted",
		ReferenceType:   "invoice",
		ReferenceID:     id,
		DedupeKey:       documentJournalKey("invoice_void", id),
		ReferenceNumber: number,
		TotalDebit:      total,
		TotalCredit:     total,
		IsAutoGenerated: true,
		Description:     "Reversal journal for voided invoice " + number,
		JournalDate:     &postedAt,
	}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return err
	}
	if err := s.voidInvoiceTaxEntries(ctx, kind, id); err != nil {
		return err
	}
	return s.reopenLinkedSalesOrder(ctx, old)
}

// invoiceBeforeDelete allows deleting drafts only. Invoices are not generically
// voidable (that skipped the journal reversal), so the list offers delete: an
// issued invoice deleted that way would leave its receivable, revenue and tax
// in the ledger with no document behind them. It is cancelled or voided by a
// status update instead, which reverses its journal.
func (s *DefaultService) invoiceBeforeDelete(ctx context.Context, id string) error {
	old, err := s.lockInvoiceForWrite(ctx, id)
	if err != nil {
		return err
	}
	if old == nil {
		return nil
	}
	switch lowerStatus(old["status"]) {
	case "", "draft":
		// A draft bill waiting for its approval chain takes its request with it.
		if isSupplierBill(old) {
			if err := route.CancelPendingApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordSupplierBill, id); err != nil {
				return err
			}
		}
	default:
		return apperr.Conflict("an issued invoice cannot be deleted; cancel or void it instead")
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(old["tenant_id"]), crud.Stringify(old["company_id"]))
	if err != nil {
		return err
	}
	j, err := s.financeRepo.GetJournalByDedupeKey(ctx, resolved.TenantID, resolved.CompanyID, documentJournalKey("invoice", id))
	if err != nil {
		return fmt.Errorf("invoice journal lookup: %w", err)
	}
	if j != nil {
		return apperr.Conflict("a journaled invoice cannot be deleted; void it instead")
	}
	return nil
}
