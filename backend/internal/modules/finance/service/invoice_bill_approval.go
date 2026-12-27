package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Supplier bill approval: issuing a draft supplier bill that an active
// supplier_bill approval chain covers (its amount range holds the bill's
// total in the company's base currency) routes it to the chain instead. The
// bill stays a draft, unnumbered and unposted, while it waits in the
// Approvals inbox; what issuing would fix (its lines, supplier, dates and
// exchange rate) cannot change meanwhile. The chain's last decision issues it
// (approved: numbered, journaled to accounts payable, bill.approved
// published) or leaves it a draft (rejected). A bill no chain covers is issued
// at once, so the chain's lower bound is the company's bill approval
// threshold. One dated in a closed fiscal period is refused when it is
// issued, chain or not.

const billWaitsForChainMessage = "This bill is waiting for approval. Its approvers decide it in the Approvals inbox."

// billApprovedKey marks the issue an approved chain request makes, which must
// not be routed again.
type billApprovedKey struct{}

func (s *DefaultService) registerBillApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordSupplierBill, s.applyBillChainOutcome)
}

func isSupplierBill(doc map[string]any) bool {
	return invoicekind.Classify(conv.AsString(doc["invoice_type"])) == invoicekind.Purchase
}

// guardPendingBill refuses to change a draft supplier bill that waits for its
// approval chain, except to cancel it, which closes the request. stored is the
// bill as saved, merged the bill as the save would leave it. The request is
// locked, so a decision cannot land between the check and the write.
// touchesFixed reports a change to what issuing fixes (lines, supplier, dates,
// rate).
func (s *DefaultService) guardPendingBill(ctx context.Context, id string, stored, merged map[string]any, touchesFixed bool) error {
	if !isSupplierBill(stored) || invoiceStatusOf(stored) != "draft" || ctx.Value(billApprovedKey{}) == true {
		return nil
	}
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordSupplierBill, id)
	if err != nil || pending == nil {
		return err
	}
	switch status := invoiceStatusOf(merged); {
	case status == "cancelled" || status == "voided":
		return route.CancelPendingApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordSupplierBill, id)
	case status != "draft" || touchesFixed:
		return apperr.Conflict(billWaitsForChainMessage)
	}
	return nil
}

// routeBillApproval routes a priced supplier bill being issued through the
// approval chain covering its total in the company's base currency, if one
// does. A bill issued with others as the supplier's one invoice
// (approvalchain.Batch) is matched on their combined total, so each of them
// waits for its own request. It reports whether the bill was routed: it then
// stays a draft.
func (s *DefaultService) routeBillApproval(ctx context.Context, id string, bill map[string]any) (bool, error) {
	if !isSupplierBill(bill) || ctx.Value(billApprovedKey{}) == true {
		return false, nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(bill["tenant_id"]), conv.AsString(bill["company_id"]))
	if err != nil {
		return false, err
	}
	reference := strings.TrimSpace(conv.AsString(bill["supplier_name"]))
	if ref := strings.TrimSpace(conv.AsString(bill["supplier_invoice_ref"])); ref != "" {
		reference = strings.TrimSpace(reference + " " + ref)
	}
	if reference == "" {
		reference = "Supplier bill"
	}
	batch, position, batched := approvalchain.BatchOf(ctx, approvalchain.RecordSupplierBill, id)
	if batched {
		reference = fmt.Sprintf("%s (bill %d of %d)", reference, position, len(batch.RecordIDs))
	}
	chain, amount, err := approvalchain.MatchAmount(approvalchain.ForRecord(ctx, id), s.Repo(), approvalchain.RecordSupplierBill, func() (float64, error) {
		if batched {
			return batch.Amount, nil
		}
		return s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID, conv.AsString(bill["currency"]),
			conv.ToFloat64(bill["total"]), conv.ToFloat64(bill["exchange_rate"]), "The bill")
	})
	if err != nil || chain == nil {
		return false, err
	}
	// The day its journal would be dated: the invoice date, else the day it
	// is issued.
	day := localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID))
	if issued := parseJournalDate(bill["invoice_date"]); !issued.IsZero() {
		day = s.accountingDay(ctx, resolved.CompanyID, issued, true)
	}
	if err := s.refuseHoldInClosedPeriod(ctx, resolved.TenantID, resolved.CompanyID, day); err != nil {
		return false, err
	}
	requesters := []string{tenant.FromContext(ctx).UserID, crud.Stringify(bill["created_by_id"])}
	request, err := approvalchain.Open(ctx, s.Repo(), *chain, approvalchain.RecordSupplierBill, id, reference,
		amount, requesters, time.Now())
	return request != nil, err
}

// applyBillChainOutcome issues (approved) the supplier bill whose chain
// request just closed, in the transaction that records the decision; a
// rejected bill stays a draft its owner can correct and issue again.
func (s *DefaultService) applyBillChainOutcome(ctx context.Context, billID, decision, _ string) error {
	switch decision {
	case approvalchain.StatusApproved:
	case approvalchain.StatusRejected:
		return nil
	default:
		return apperr.Validation("unknown approval decision " + decision)
	}
	bill, err := s.Repo().Get(ctx, "Invoice", billID)
	if err != nil {
		return err
	}
	if bill == nil {
		return apperr.NotFound("Invoice", billID)
	}
	if st := invoiceStatusOf(bill); st != "draft" {
		return apperr.Conflict("the bill is " + st + ", not waiting for approval")
	}
	if _, err := s.invoices.Update(crud.WithModuleWrite(context.WithValue(ctx, billApprovedKey{}, true)), billID, map[string]any{"status": "sent"}); err != nil {
		return err
	}
	issued, err := s.Repo().Get(ctx, "Invoice", billID)
	if err != nil {
		return err
	}
	if issued == nil {
		issued = bill
	}
	return s.publishInvoiceEvent(ctx, events.BillApproved, issued)
}

// invoiceIssuedEvent is what an invoice's first journal publishes: a supplier
// bill is issued, a customer credit note is issued; any other invoice is
// created.
func invoiceIssuedEvent(kind invoicekind.Kind) events.Type {
	switch kind {
	case invoicekind.Purchase:
		return events.BillIssued
	case invoicekind.SalesCredit:
		return events.CreditNoteIssued
	}
	return events.InvoiceCreated
}

// invoiceEventFields are the invoice fields its events carry.
var invoiceEventFields = []string{
	"id", "invoice_number", "invoice_type", "status", "customer_id", "customer_name", "supplier_id", "supplier_name",
	"supplier_invoice_ref", "total", "tax", "amount_paid", "balance_due", "currency", "invoice_date", "due_at",
	"goods_receipt_id", "sales_order_id", "sale_id", "credited_invoice_id",
}

// publishInvoiceEvent publishes an invoice event, in ctx's transaction, as an
// Invoice record event carrying the invoice's own fields.
func (s *DefaultService) publishInvoiceEvent(ctx context.Context, eventType events.Type, row map[string]any) error {
	payload := make(map[string]any, len(invoiceEventFields))
	for _, f := range invoiceEventFields {
		if v, ok := row[f]; ok {
			payload[f] = v
		}
	}
	return s.invoices.PublishEventTx(ctx, eventType, crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]),
		crud.Stringify(row["id"]), payload)
}

// publishInvoicePaid publishes invoice.paid, or bill.paid for a supplier
// bill, when a payment allocation has just marked an invoice or bill paid.
func (s *DefaultService) publishInvoicePaid(ctx context.Context, id string) error {
	row, err := s.Repo().Get(ctx, "Invoice", id)
	// A credit note settled in full is used up, not paid.
	if err != nil || row == nil || invoicekind.Classify(conv.AsString(row["invoice_type"])).IsCredit() {
		return err
	}
	eventType := events.InvoicePaid
	if isSupplierBill(row) {
		eventType = events.BillPaid
	}
	return s.publishInvoiceEvent(ctx, eventType, row)
}
