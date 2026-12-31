package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// applyCustomerCredits settles a customer's open sales invoices with the
// credits on their account, so an invoice never shows unpaid while the
// customer's balance says it is covered: issued credit notes first (a credit
// note goes to the invoice it credits first: credited_invoice_id, else the
// invoice number in its reference), then receipts
// with an unapplied part, each oldest first onto the invoices oldest due
// first in the same currency. It runs in the caller's transaction.
func (s *DefaultService) applyCustomerCredits(ctx context.Context, tenantID, companyID, customerID string) error {
	if strings.TrimSpace(customerID) == "" {
		return nil
	}
	// The customer first: concurrent settlements of one customer take turns
	// (AllocatePaymentToOpenInvoices locks it the same way).
	if _, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{
		"id": customerID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0); err != nil {
		return err
	}
	notes, err := s.listOpenInvoicesForUpdate(ctx, tenantID, companyID, "customer_id", customerID, invoicekind.TypeCreditNote)
	if err != nil {
		return err
	}
	if len(notes) > 0 {
		base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
		if err != nil {
			return err
		}
		sortByDate(notes)
		for _, note := range notes {
			if !invoiceStatusAcceptsPayment(crud.Stringify(note["status"])) {
				continue
			}
			if err := s.applyCreditNoteToOpenInvoices(ctx, tenantID, companyID, "customer_id", customerID, invoicekind.TypeSales, note, base); err != nil {
				return err
			}
		}
	}
	receipts, err := s.financeRepo.UnappliedReceiptIDs(ctx, tenantID, companyID, customerID)
	if err != nil {
		return err
	}
	for _, id := range receipts {
		if _, _, err := s.AllocatePaymentToOpenInvoices(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// applySupplierCredits settles a supplier's open bills with the credit the
// company already has with them, as applyCustomerCredits does for a customer:
// issued supplier credit notes first (the bill a note credits first), then
// payments with an unapplied part (an overpayment, a payment on account),
// oldest first. Without it a bill issued after an overpayment stays unpaid
// next to the credit that covers it. It runs in the caller's transaction.
func (s *DefaultService) applySupplierCredits(ctx context.Context, tenantID, companyID, supplierID string) error {
	if strings.TrimSpace(supplierID) == "" {
		return nil
	}
	// The supplier first, as AllocatePaymentToOpenInvoices locks it.
	if _, _, err := s.Repo().ListForUpdate(ctx, "vendor", map[string]any{
		"id": supplierID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0); err != nil {
		return err
	}
	notes, err := s.listOpenInvoicesForUpdate(ctx, tenantID, companyID, "supplier_id", supplierID, invoicekind.TypePurchaseCreditNote)
	if err != nil {
		return err
	}
	if len(notes) > 0 {
		base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
		if err != nil {
			return err
		}
		sortByDate(notes)
		for _, note := range notes {
			if !invoiceStatusAcceptsPayment(crud.Stringify(note["status"])) {
				continue
			}
			if err := s.applyCreditNoteToOpenInvoices(ctx, tenantID, companyID, "supplier_id", supplierID, invoicekind.TypePurchase, note, base); err != nil {
				return err
			}
		}
	}
	payments, err := s.financeRepo.UnappliedDisbursementIDs(ctx, tenantID, companyID, supplierID)
	if err != nil {
		return err
	}
	for _, id := range payments {
		if _, _, err := s.AllocatePaymentToOpenInvoices(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// applyCreditNoteToOpenInvoices applies what is left of a locked credit note
// to the party's open invoices (a customer's sales invoices, a supplier's
// bills) in its currency: the invoice it credits first, then the others as the
// company's finance.payment_allocation rule says, oldest due first without one.
func (s *DefaultService) applyCreditNoteToOpenInvoices(ctx context.Context, tenantID, companyID, partyField, partyID, invoiceType string, note map[string]any, base string) error {
	left, err := invoiceSettlementAmount(note, "balance_due")
	if err != nil || left <= 0 {
		return err
	}
	noteID := crud.Stringify(note["id"])
	if partyField == "customer_id" && partyID != "" {
		reserved, _, err := s.reservedCreditAmount(ctx, tenantID, companyID, partyID, types.AllocationCreditNote, noteID)
		if err != nil {
			return err
		}
		if reserved > 0 {
			left = roundAlloc(math.Max(0, left-reserved), note)
		}
		if left <= 0 {
			return nil
		}
	}
	rows, err := s.listOpenInvoicesForUpdate(ctx, tenantID, companyID, partyField, partyID, invoiceType)
	if err != nil {
		return err
	}
	customerID, supplierID := partyID, ""
	if partyField == "supplier_id" {
		customerID, supplierID = "", partyID
	}
	currency := documentCurrency(note, base)
	open := make([]map[string]any, 0, len(rows))
	for _, inv := range rows {
		if invoiceStatusAcceptsPayment(crud.Stringify(inv["status"])) && documentCurrency(inv, base) == currency {
			open = append(open, inv)
		}
	}
	sortByDue(open)
	on := notBeforeInvoice(time.Now(), note)
	apply := func(inv map[string]any, plan allocationPlan) error {
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return err
		}
		take := roundAlloc(math.Min(left, due), inv)
		if take <= 0 || plan.skips(due, left) {
			return nil
		}
		a, err := s.allocate(ctx, tenantID, companyID, inv, types.AllocationCreditNote, noteID, take, notBeforeInvoice(on, inv), "")
		if err != nil {
			return err
		}
		if err := s.postAllocationFX(ctx, tenantID, companyID, a, inv, note, customerID, supplierID); err != nil {
			return err
		}
		left = roundAlloc(left-a.Amount, note)
		return nil
	}
	if i := creditedInvoice(open, note); i >= 0 {
		if err := apply(open[i], defaultAllocationPlan); err != nil {
			return err
		}
		open = slices.Delete(open, i, i+1)
	}
	if left <= 0 {
		return nil
	}
	partyType := "customer"
	if supplierID != "" {
		partyType = "vendor"
	}
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	plan := creditAllocationPlan(ctx, allocationSource{kind: allocSourceCreditNote, partyType: partyType, amount: left, currency: currency}, open)
	sortOpenItems(open, plan.strategy)
	for _, inv := range open {
		if left <= 0 {
			break
		}
		if err := apply(inv, plan); err != nil {
			return err
		}
	}
	return s.storeCreditNoteDecisions(ctx, note, decisions)
}

// creditedInvoice is the index in open of the invoice a credit note credits
// (credited_invoice_id, else the invoice number in its reference), -1 when it
// is not among them.
func creditedInvoice(open []map[string]any, note map[string]any) int {
	creditedID := strings.TrimSpace(crud.Stringify(note["credited_invoice_id"]))
	ref := strings.TrimSpace(crud.Stringify(note["reference"]))
	if creditedID == "" && ref == "" {
		return -1
	}
	return slices.IndexFunc(open, func(inv map[string]any) bool {
		if creditedID != "" {
			return strings.TrimSpace(crud.Stringify(inv["id"])) == creditedID
		}
		return strings.EqualFold(strings.TrimSpace(crud.Stringify(inv["invoice_number"])), ref)
	})
}

// storeCreditNoteDecisions keeps on the credit note the rule that decided which
// invoices it went to. A note with credit left is applied again whenever the
// party's credits are, and is written only when that changes something.
func (s *DefaultService) storeCreditNoteDecisions(ctx context.Context, note map[string]any, decisions *logicinvoke.Decisions) error {
	raw, ok := logicinvoke.PayloadWithDecisions(note["raw_payload"], decisions.List())
	if !ok || slices.Equal(logicinvoke.DecisionsFromPayload(raw), logicinvoke.DecisionsFromPayload(note["raw_payload"])) {
		return nil
	}
	_, err := s.invoices.Repo().Update(ctx, "Invoice", crud.Stringify(note["id"]), map[string]any{"raw_payload": raw})
	return err
}

// sortByDate orders documents by their date (invoice date, else creation),
// then id.
func sortByDate(rows []map[string]any) {
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0 && documentDateKey(rows[j]) < documentDateKey(rows[j-1]); j-- {
			rows[j], rows[j-1] = rows[j-1], rows[j]
		}
	}
}

func documentDateKey(row map[string]any) string {
	t := parseJournalDate(row["invoice_date"])
	if t.IsZero() {
		t = parseJournalDate(row["created_at"])
	}
	return t.UTC().Format(time.RFC3339) + crud.Stringify(row["id"])
}
