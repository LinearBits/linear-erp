package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// A credit balance is what a party has on account in its favour: issued
// credit notes not yet used, and the unapplied part of its payments (a
// customer's receipts and settlements, the company's payments to a
// supplier). A refund pays it back and consumes those credits.

// refundSide is one side of the subledger as a refund sees it.
type refundSide struct {
	side        string // types.SideReceivable or types.SidePayable
	partyEntity string // the locked party: Customer or vendor
	partyField  string // the party's column on documents
	creditType  string // the party's credit notes
	paymentType string // the refund payment's type
	direction   string // the refund's money flow
	control     string // the control account symbol relieved
	noun        string // "customer" or "supplier", for messages
	// approvalRecord is the approval chain record type that holds a refund
	// its amount falls under: customer_refund, or supplier_payment (a
	// supplier's refund is approved by the chain its payments go through).
	approvalRecord string
}

var (
	customerRefundSide = refundSide{
		side: types.SideReceivable, partyEntity: "Customer", partyField: "customer_id",
		creditType: invoicekind.TypeCreditNote, paymentType: types.PaymentTypeCustomerRefund,
		direction: paymentflow.Out, control: "accounts_receivable", noun: "customer",
		approvalRecord: approvalchain.RecordCustomerRefund,
	}
	supplierRefundSide = refundSide{
		side: types.SidePayable, partyEntity: "vendor", partyField: "supplier_id",
		creditType: invoicekind.TypePurchaseCreditNote, paymentType: types.PaymentTypeSupplierRefund,
		direction: paymentflow.In, control: "accounts_payable", noun: "supplier",
		approvalRecord: approvalchain.RecordSupplierPayment,
	}
)

// accountKind says which cash or bank account the refund's money moves
// through, for the message refusing any other account.
func (rs refundSide) accountKind() string {
	if rs.side == types.SidePayable {
		return "a supplier's refund is paid into a cash or bank account"
	}
	return "a refund is paid from a cash or bank account"
}

// partyName is the locked party's name: a customer's full name, a supplier's
// name.
func (rs refundSide) partyName(party map[string]any) string {
	if rs.side == types.SidePayable {
		return strings.TrimSpace(crud.Stringify(party["name"]))
	}
	return strings.TrimSpace(crud.Stringify(party["full_name"]))
}

// refundMethod is how a refund's money moved: in cash through a cash account,
// by bank transfer otherwise. The standard charts file the company's bank
// account under the cash subtype too, so an account the posting profile uses
// as a bank is one whatever its subtype.
func (s *DefaultService) refundMethod(ctx context.Context, tenantID, companyID string, account map[string]any) (string, error) {
	if strings.ToLower(strings.TrimSpace(crud.Stringify(account["account_subtype"]))) != "cash" {
		return "bank_transfer", nil
	}
	profile, err := s.financeRepo.PostingAccounts(ctx, tenantID, companyID)
	if err != nil {
		return "", fmt.Errorf("posting accounts: %w", err)
	}
	if id := crud.Stringify(account["id"]); id != "" && (profile["bank"] == id || profile["cash_payroll"] == id) {
		return "bank_transfer", nil
	}
	return "cash", nil
}

// refundSideOfPayment is the side a refund payment is on, by its type.
func refundSideOfPayment(paymentType any) (refundSide, bool) {
	switch lowerStatus(paymentType) {
	case types.PaymentTypeCustomerRefund:
		return customerRefundSide, true
	case types.PaymentTypeSupplierRefund:
		return supplierRefundSide, true
	}
	return refundSide{}, false
}

// paymentApprovalRecord is the approval record type a payment of paymentType
// waits on: a customer refund's own chain, or the supplier_payment chain that
// holds disbursements and supplier refunds.
func paymentApprovalRecord(paymentType any) string {
	if rs, ok := refundSideOfPayment(paymentType); ok {
		return rs.approvalRecord
	}
	if lowerStatus(paymentType) == types.PaymentTypeDepositRefund {
		return approvalchain.RecordCustomerRefund
	}
	return approvalchain.RecordSupplierPayment
}

func refundSideOf(side string) (refundSide, error) {
	switch strings.ToLower(strings.TrimSpace(side)) {
	case types.SideReceivable, "customer":
		return customerRefundSide, nil
	case types.SidePayable, "supplier":
		return supplierRefundSide, nil
	}
	return refundSide{}, apperr.Validation(`side must be "receivable" (a customer's credit) or "payable" (a supplier's)`)
}

// isRefundPaymentType reports a refund of a credit balance or of a deposit.
func isRefundPaymentType(paymentType string) bool {
	switch lowerStatus(paymentType) {
	case types.PaymentTypeCustomerRefund, types.PaymentTypeSupplierRefund, types.PaymentTypeDepositRefund:
		return true
	}
	return false
}

// refundSource is one open credit of a party: what is left of it (open) and
// what it already applied or refunded (used), in its currency, and the rate
// it was booked at.
type refundSource struct {
	kind     string // types.AllocationCreditNote or types.AllocationPayment
	id       string
	number   string
	currency string
	date     time.Time
	rate     float64
	open     float64
	limit    float64 // optional cap from a prior reservation without shrinking real open balance
	used     float64
	row      map[string]any // the credit note or payment (locked when listed with lock)
}

// refundSources lists a party's open credits oldest first. With lock the
// credit notes and payments are locked for the caller's transaction (the
// party must already be locked).
func (s *DefaultService) refundSources(ctx context.Context, tenantID, companyID string, rs refundSide, partyID, base string, lock bool) ([]refundSource, error) {
	notes, err := s.openCreditNotes(ctx, tenantID, companyID, rs, partyID, lock)
	if err != nil {
		return nil, err
	}
	var out []refundSource
	location := sync.OnceValue(func() *time.Location { return s.companyLocation(ctx, companyID) })
	for _, note := range notes {
		if !invoiceStatusAcceptsPayment(crud.Stringify(note["status"])) {
			continue
		}
		open, err := invoiceSettlementAmount(note, "balance_due")
		if err != nil {
			return nil, err
		}
		used, err := invoiceSettlementAmount(note, "amount_paid")
		if err != nil {
			return nil, err
		}
		if open = roundAlloc(open, note); open <= 0 {
			continue
		}
		rate, err := documentRate(note, base)
		if err != nil {
			return nil, err
		}
		date := creditDay(note["invoice_date"], note["created_at"], location)
		out = append(out, refundSource{
			kind: types.AllocationCreditNote, id: crud.Stringify(note["id"]), number: crud.Stringify(note["invoice_number"]),
			currency: documentCurrency(note, base), date: date, rate: rate, open: open, used: used, row: note,
		})
	}
	ids, err := s.financeRepo.RefundablePaymentIDs(ctx, tenantID, companyID, rs.side, partyID)
	if err != nil {
		return nil, err
	}
	var preview *refundPaymentPreview
	if reader, ok := s.financeRepo.(paymentCreditReader); ok && !lock && len(ids) > 0 {
		preview, err = s.previewPaymentCredits(ctx, reader, tenantID, companyID, ids, base)
		if err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		var payment map[string]any
		switch {
		case lock:
			payment, err = s.lockPaymentRow(ctx, tenantID, companyID, id)
		case preview != nil:
			payment = preview.payments[id]
		default:
			payment, err = s.payments.Repo().Get(ctx, "Payment", id)
		}
		if err != nil && !apperr.IsNotFound(err) {
			return nil, err
		}
		if payment == nil || !rowInScope(payment, tenantID, companyID) || crud.Stringify(payment[rs.partyField]) != partyID ||
			!paymentStatusPostable(crud.Stringify(payment["status"])) || conv.ToBool(payment["voided"]) || payment["voided_at"] != nil {
			continue
		}
		var open float64
		if preview != nil {
			open, err = preview.open(tenantID, companyID, payment, base)
		} else {
			open, err = s.paymentCreditOpen(ctx, tenantID, companyID, payment, base)
		}
		if err != nil {
			return nil, err
		}
		if open <= 0 {
			continue
		}
		rate, err := documentRate(payment, base)
		if err != nil {
			return nil, err
		}
		date := creditDay(payment["paid_at"], payment["created_at"], location)
		out = append(out, refundSource{
			kind: types.AllocationPayment, id: id, number: crud.Stringify(payment["payment_number"]),
			currency: documentCurrency(payment, base), date: date, rate: rate, open: open,
			used: roundAlloc(conv.ToFloat64(payment["amount"])-open, payment), row: payment,
		})
	}
	if rs.side == types.SideReceivable {
		reserved, err := s.reservedCardCredits(ctx, tenantID, companyID, partyID, "")
		if err != nil {
			return nil, err
		}
		if len(reserved) > 0 {
			filtered := out[:0]
			for _, src := range out {
				if hold := reserved[creditKey{kind: src.kind, id: src.id}].total; hold > 0 {
					src.open = roundAlloc(src.open-hold, src.row)
					if src.open <= 0 {
						continue
					}
				}
				filtered = append(filtered, src)
			}
			out = filtered
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].date.Equal(out[j].date) {
			return out[i].date.Before(out[j].date)
		}
		return out[i].id < out[j].id
	})
	return out, nil
}

// creditDay is the day a credit dates from: its document date (a day picked
// is that day; a moment is its day in the company's timezone), else the day
// it was created.
func creditDay(date, created any, location func() *time.Location) time.Time {
	t := parseJournalDate(date)
	if t.IsZero() {
		t = parseJournalDate(created)
	}
	if t.IsZero() {
		return t
	}
	return accountingDayAt(t, true, location)
}

// openCreditNotes are the party's issued credit notes with something left
// to use, locked when lock is set.
func (s *DefaultService) openCreditNotes(ctx context.Context, tenantID, companyID string, rs refundSide, partyID string, lock bool) ([]map[string]any, error) {
	if lock {
		return s.listOpenInvoicesForUpdate(ctx, tenantID, companyID, rs.partyField, partyID, rs.creditType)
	}
	var rows []map[string]any
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		page, _, err := s.invoices.Repo().List(ctx, "Invoice", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, rs.partyField: partyID,
			"invoice_type": rs.creditType, "balance_due": map[string]any{"$gt": 0}, "__skip_total": true,
			"status": map[string]any{"$in": payableInvoiceStatuses}, "__full_row": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list open credit notes: %w", err)
		}
		rows = append(rows, page...)
		if int32(len(page)) < pageSize {
			return rows, nil
		}
	}
}

// paymentCreditOpen is the unapplied part of a payment: its amount less what
// it settled (a base-currency payment measured in base, each allocation at
// its invoice's rate, as auto-apply measures it) and what refunds paid back.
func (s *DefaultService) paymentCreditOpen(ctx context.Context, tenantID, companyID string, payment map[string]any, base string) (float64, error) {
	id := crud.Stringify(payment["id"])
	allocs, err := s.financeRepo.InvoiceAllocationsFrom(ctx, tenantID, companyID, types.AllocationPayment, id)
	if err != nil {
		return 0, err
	}
	applied := allocatedTotal(allocs)
	if len(allocs) > 0 && documentCurrency(payment, base) == base {
		if applied, err = s.allocatedBaseForAllocations(ctx, tenantID, companyID, allocs, base); err != nil {
			return 0, err
		}
	}
	refunded, err := s.refundedFrom(ctx, tenantID, companyID, types.AllocationPayment, id)
	if err != nil {
		return 0, err
	}
	return unappliedPaymentAmount(payment, applied+refunded)
}

// refundedFrom is what live refunds paid back of a credit (a credit note or
// a payment), in its currency.
func (s *DefaultService) refundedFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) (float64, error) {
	refunds, err := s.financeRepo.CreditRefundAllocationsFrom(ctx, tenantID, companyID, sourceType, sourceID)
	if err != nil {
		return 0, fmt.Errorf("credit refunds: %w", err)
	}
	var total float64
	for _, r := range refunds {
		total += r.Amount
	}
	return money.Round(total, money.MaxDecimals), nil
}

// refusePaidBackCredit refuses to void a credit (a credit note or a payment)
// a live refund paid part of back: the money already left, so the refund is
// voided first.
func (s *DefaultService) refusePaidBackCredit(ctx context.Context, tenantID, companyID, sourceType, sourceID, noun string) error {
	refunds, err := s.financeRepo.CreditRefundAllocationsFrom(ctx, tenantID, companyID, sourceType, sourceID)
	if err != nil {
		return fmt.Errorf("credit refunds: %w", err)
	}
	if len(refunds) == 0 {
		if sourceType == types.AllocationCreditNote || sourceType == types.AllocationPayment {
			if _, heldBy, err := s.reservedCreditAmount(ctx, tenantID, companyID, "", sourceType, sourceID); err != nil {
				return err
			} else if len(heldBy) > 0 {
				return apperr.Validation(fmt.Sprintf("Part of this %s is held by card refund (%s). Cancel or finish the refund first, then void the %s.",
					noun, strings.Join(heldBy, ", "), noun))
			}
		}
		return nil
	}
	var numbers []string
	seen := map[string]bool{}
	for _, r := range refunds {
		if seen[r.RefundID] {
			continue
		}
		seen[r.RefundID] = true
		number := r.RefundID
		if row, err := s.payments.Repo().Get(ctx, "Payment", r.RefundID); err == nil && row != nil {
			if n := strings.TrimSpace(crud.Stringify(row["payment_number"])); n != "" {
				number = n
			}
		}
		numbers = append(numbers, number)
	}
	return apperr.Validation(fmt.Sprintf("Part of this %s was refunded (%s). Void the refund first, then void the %s.",
		noun, strings.Join(numbers, ", "), noun))
}

// documentRate is how many base units one unit of a document's currency was
// booked at: 1 in the base currency.
func documentRate(row map[string]any, base string) (float64, error) {
	currency := documentCurrency(row, base)
	if currency == base {
		return 1, nil
	}
	if r, ok := conv.AsFloat64(row["exchange_rate"]); ok && r > 0 {
		return r, nil
	}
	return 0, apperr.Validation(fmt.Sprintf("a %s credit has no valid exchange rate", currency))
}

// groupRefundSources sums the open credit by currency, the base currency
// first and then by code; each currency's sources stay oldest first.
func groupRefundSources(sources []refundSource, base string) []types.RefundableCurrency {
	index := map[string]int{}
	var out []types.RefundableCurrency
	for _, src := range sources {
		i, ok := index[src.currency]
		if !ok {
			i = len(out)
			index[src.currency] = i
			out = append(out, types.RefundableCurrency{Currency: src.currency, Sources: []types.RefundableSource{}})
		}
		out[i].Available = money.Round(out[i].Available+src.open, money.Decimals(src.currency))
		out[i].Sources = append(out[i].Sources, types.RefundableSource{
			Kind: src.kind, ID: src.id, Number: src.number, Date: src.date.Format(time.DateOnly), Available: src.open,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Currency == base) != (out[j].Currency == base) {
			return out[i].Currency == base
		}
		return out[i].Currency < out[j].Currency
	})
	return out
}

// restoreRefundedCredit voids what a refund consumed: each credit note gets
// its balance back, and each payment's unapplied part grows again (it is
// computed from the live consumption).
func (s *DefaultService) restoreRefundedCredit(ctx context.Context, tenantID, companyID, refundID string) error {
	allocs, err := s.financeRepo.VoidCreditRefundAllocations(ctx, tenantID, companyID, refundID)
	if err != nil {
		return fmt.Errorf("void refunded credits: %w", err)
	}
	for _, a := range allocs {
		if a.SourceType != types.AllocationCreditNote {
			continue
		}
		note, err := s.lockInvoiceRow(ctx, tenantID, companyID, a.SourceID)
		if err != nil {
			return err
		}
		if note == nil {
			continue
		}
		switch lowerStatus(note["status"]) {
		case "draft", "cancelled", "canceled", "voided", "void":
			continue
		}
		paid, err := invoiceSettlementAmount(note, "amount_paid")
		if err != nil {
			return err
		}
		due, err := invoiceSettlementAmount(note, "balance_due")
		if err != nil {
			return err
		}
		if err := s.setInvoiceSettlement(ctx, note, paid-a.Amount, due+a.Amount, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}

// consumeRefundSources takes a refund's amount out of the credits, in their
// order, and returns what each gave and the base amount the control account is
// relieved of, at the rates the credits were booked at.
func (s *DefaultService) consumeRefundSources(
	ctx context.Context, tenantID, companyID, base, refundID string, in refundInput, day time.Time, sources []refundSource, actor string,
) ([]types.RefundedCredit, float64, error) {
	var credits []types.RefundedCredit
	baseDecimals := money.Decimals(base)
	left := in.amount
	var relief float64
	for _, src := range sources {
		if left <= 0 {
			break
		}
		avail := src.open
		if src.limit > 0 && src.limit < avail {
			avail = src.limit
		}
		take := money.Round(math.Min(left, avail), money.Decimals(in.currency))
		if take <= 0 {
			continue
		}
		if err := s.financeRepo.CreateCreditRefundAllocation(ctx, &types.CreditRefundAllocation{
			TenantID: tenantID, CompanyID: companyID, RefundID: refundID, SourceType: src.kind, SourceID: src.id,
			Amount: take, AllocatedOn: day, CreatedBy: actor,
		}); err != nil {
			return nil, 0, fmt.Errorf("record refunded credit: %w", err)
		}
		if src.kind == types.AllocationCreditNote {
			if err := s.setInvoiceSettlement(ctx, src.row, src.used+take, src.open-take, day); err != nil {
				return nil, 0, err
			}
		}
		relief = money.Round(relief+cumulativeBase(src.used, take, src.rate, baseDecimals), baseDecimals)
		left = money.Round(left-take, money.Decimals(in.currency))
		credits = append(credits, types.RefundedCredit{Kind: src.kind, ID: src.id, Number: src.number, Amount: take})
	}
	return credits, relief, nil
}
