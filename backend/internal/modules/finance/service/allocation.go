package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The receivables and payables subledger. Its open items are issued invoices
// and bills, credit notes, and payments not yet applied; an allocation settles
// part of an invoice or bill with a payment, a credit note or a return. An
// invoice's amount_paid and balance_due change only here, and a party's balance
// (customers.account_balance, vendors.current_balance) is recomputed from its
// open items whenever they change.

// allocDecimals is the document currency's ISO 4217 minor units. Blank
// currency keeps MaxDecimals so a sum already in ledger precision is not
// rounded down before the caller knows the currency.
func allocDecimals(row map[string]any) int {
	if row == nil {
		return money.MaxDecimals
	}
	if c := strings.TrimSpace(crud.Stringify(row["currency"])); c != "" {
		return money.Decimals(c)
	}
	return money.MaxDecimals
}

func roundAlloc(v float64, row map[string]any) float64 {
	return money.Round(v, allocDecimals(row))
}

func invoiceSettlementAmount(row map[string]any, field string) (float64, error) {
	if row[field] == nil {
		if field == "amount_paid" {
			return 0, nil
		}
		return 0, apperr.Conflict("invoice has no stored " + field)
	}
	amount, valid := conv.AsFloat64(row[field])
	if !valid || amount < 0 {
		return 0, apperr.Conflict("invoice has an invalid stored " + field)
	}
	return amount, nil
}

func unappliedPaymentAmount(payment map[string]any, applied float64) (float64, error) {
	amount, valid := conv.AsFloat64(payment["amount"])
	if !valid || amount <= 0 {
		return 0, apperr.Conflict("payment has an invalid stored amount")
	}
	if applied < 0 || math.IsNaN(applied) || math.IsInf(applied, 0) {
		return 0, apperr.Conflict("payment has invalid stored allocations")
	}
	remaining := roundAlloc(amount-applied, payment)
	if remaining < 0 {
		return 0, apperr.Conflict("payment allocations exceed its stored amount")
	}
	return remaining, nil
}

func exceedsAlloc(amount, cap float64, row map[string]any) bool {
	d := allocDecimals(row)
	return money.ToMinor(amount, d) > money.ToMinor(cap, d)
}

func validateAllocationAmount(amount float64) error {
	if amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return apperr.Validation("amount must be a non-negative finite number; use zero to apply the available amount")
	}
	return nil
}

func validateAllocationPrecision(amount float64, decimals int) error {
	if !validate.NumericFitsScale(amount, 15, decimals) {
		return apperr.Validation("amount must fit the document currency's minor units and supported range")
	}
	return nil
}

// lockInvoiceRow locks an invoice for the rest of the transaction; nil when it
// does not exist in the company.
func (s *DefaultService) lockInvoiceRow(ctx context.Context, tenantID, companyID, id string) (map[string]any, error) {
	rows, _, err := s.invoices.Repo().ListForUpdate(ctx, "Invoice", map[string]any{
		"id": id, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock invoice: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// Only allocations can mark their invoice update as a settlement write.
type invoiceSettlementKey struct{}

// setInvoiceSettlement writes what is paid and due on an issued document and
// the status that follows.
func (s *DefaultService) setInvoiceSettlement(ctx context.Context, inv map[string]any, paid, due float64, paidOn time.Time) error {
	paid, due = roundAlloc(math.Max(paid, 0), inv), roundAlloc(math.Max(due, 0), inv)
	patch := map[string]any{"amount_paid": paid, "balance_due": due, "updated_at": time.Now()}
	switch {
	case due <= 0:
		patch["status"], patch["payment_status"] = "paid", "paid"
		if !paidOn.IsZero() {
			patch["paid_at"] = paidOn
		}
	case paid > 0:
		patch["status"], patch["payment_status"] = "partially_paid", "partially_paid"
		patch["paid_at"] = nil
	default:
		patch["status"], patch["payment_status"] = "sent", "unpaid"
		patch["paid_at"] = nil
	}
	wasPaid := lowerStatus(inv["status"]) == "paid"
	write := crud.WithModuleWrite(context.WithValue(ctx, invoiceSettlementKey{}, true))
	if isAfterProvider(ctx) {
		write = crud.WithOwnRecordEvent(write)
	}
	if _, err := s.invoices.Update(write, crud.Stringify(inv["id"]), patch); err != nil {
		return fmt.Errorf("update invoice settlement: %w", err)
	}
	if isAfterProvider(ctx) {
		if err := s.announce(ctx, "Invoice", crud.Stringify(inv["id"]), "", inv, nil); err != nil {
			return err
		}
	}
	inv["amount_paid"], inv["balance_due"] = paid, due
	if patch["status"] == "paid" && !wasPaid {
		return s.publishInvoicePaid(ctx, crud.Stringify(inv["id"]))
	}
	return nil
}

// allocate settles amount of a locked, open invoice or bill with a source on
// a date. A credit note source is settled by the same amount. A source may
// settle the same invoice again later: each application is its own
// allocation. key ("" for none) is the idempotency key of the request that
// asked for it (see replayedAllocation).
func (s *DefaultService) allocate(
	ctx context.Context,
	tenantID, companyID string,
	inv map[string]any,
	sourceType, sourceID string,
	amount float64,
	on time.Time,
	key string,
) (*types.InvoiceAllocation, error) {
	if err := validateAllocationPrecision(amount, allocDecimals(inv)); err != nil {
		return nil, err
	}
	amount = roundAlloc(amount, inv)
	if amount <= 0 {
		return nil, apperr.Validation("the amount to apply must be positive")
	}
	if kind := invoicekind.Classify(crud.Stringify(inv["invoice_type"])); kind.IsCredit() {
		return nil, apperr.Validation("a credit note is applied to an invoice, not settled")
	}
	if st := crud.Stringify(inv["status"]); !invoiceStatusAcceptsPayment(st) {
		return nil, apperr.Validation(fmt.Sprintf("invoice status %q does not accept payments", st))
	}
	dueAmount, err := invoiceSettlementAmount(inv, "balance_due")
	if err != nil {
		return nil, err
	}
	paid, err := invoiceSettlementAmount(inv, "amount_paid")
	if err != nil {
		return nil, err
	}
	due := roundAlloc(dueAmount, inv)
	if exceedsAlloc(amount, due, inv) {
		return nil, apperr.Validation(fmt.Sprintf("the amount %.*f exceeds the invoice balance due %.*f", allocDecimals(inv), amount, allocDecimals(inv), due))
	}
	if sourceType == types.AllocationPayment {
		payment, err := s.lockPaymentRow(ctx, tenantID, companyID, sourceID)
		if err != nil {
			return nil, err
		}
		if payment != nil && containsString(types.ReceivablePaymentTypes, crud.Stringify(payment["payment_type"])) {
			if payCustomer := crud.Stringify(payment["customer_id"]); payCustomer != "" {
				reserved, _, err := s.reservedCreditAmount(ctx, tenantID, companyID, payCustomer, types.AllocationPayment, sourceID)
				if err != nil {
					return nil, err
				}
				if reserved > 0 {
					base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
					if err != nil {
						return nil, err
					}
					open, err := s.paymentCreditOpen(ctx, tenantID, companyID, payment, base)
					if err != nil {
						return nil, err
					}
					avail := roundAlloc(math.Max(0, open-reserved), payment)
					needed := amount
					if documentCurrency(payment, base) == base && documentCurrency(inv, base) != base {
						rate := conv.ToFloat64(inv["exchange_rate"])
						if rate <= 0 {
							return nil, apperr.Validation(fmt.Sprintf("invoice %s is in %s and has no exchange rate", crud.Stringify(inv["invoice_number"]), documentCurrency(inv, base)))
						}
						needed = money.Round(amount*rate, money.Decimals(base))
					}
					if exceedsAlloc(needed, avail, payment) {
						return nil, apperr.Validation(fmt.Sprintf("the amount %.*f exceeds the payment's unapplied %.*f", allocDecimals(payment), needed, allocDecimals(payment), avail))
					}
				}
			}
		}
	}
	// The company's calendar day, as the settling journal is dated: the UTC
	// day of an instant puts the allocation a day off the ledger near midnight.
	a := &types.InvoiceAllocation{
		TenantID: tenantID, CompanyID: companyID,
		InvoiceID: crud.Stringify(inv["id"]), SourceType: sourceType, SourceID: sourceID,
		Amount: amount, AllocatedOn: s.accountingDay(ctx, companyID, on, true), CreatedBy: tenant.FromContext(ctx).UserID,
		IdempotencyKey: allocationKey(sourceType, sourceID, key),
	}
	if err := s.financeRepo.CreateInvoiceAllocation(ctx, a); err != nil {
		return nil, fmt.Errorf("record allocation: %w", err)
	}
	if err := s.setInvoiceSettlement(ctx, inv, paid+amount, due-amount, on); err != nil {
		return nil, err
	}
	if sourceType == types.AllocationCreditNote {
		note, err := s.lockInvoiceRow(ctx, tenantID, companyID, sourceID)
		if err != nil {
			return nil, err
		}
		if note == nil {
			return nil, apperr.NotFound("Invoice", sourceID)
		}
		openAmount, err := invoiceSettlementAmount(note, "balance_due")
		if err != nil {
			return nil, err
		}
		notePaid, err := invoiceSettlementAmount(note, "amount_paid")
		if err != nil {
			return nil, err
		}
		open := roundAlloc(openAmount, note)
		if noteCustomer := crud.Stringify(note["customer_id"]); noteCustomer != "" {
			if reserved, _, err := s.reservedCreditAmount(ctx, tenantID, companyID, noteCustomer, types.AllocationCreditNote, sourceID); err != nil {
				return nil, err
			} else if reserved > 0 {
				open = roundAlloc(math.Max(0, open-reserved), note)
			}
		}
		if exceedsAlloc(amount, open, note) {
			return nil, apperr.Validation(fmt.Sprintf("the amount %.*f exceeds the credit note's unapplied %.*f", allocDecimals(note), amount, allocDecimals(note), open))
		}
		if err := s.setInvoiceSettlement(ctx, note, notePaid+amount, roundAlloc(openAmount-amount, note), on); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// voidAllocations voids a source's allocations and gives each amount back to
// its invoice (and to the credit note it came from).
func (s *DefaultService) voidAllocations(ctx context.Context, tenantID, companyID, sourceType, sourceID string) error {
	voided, err := s.financeRepo.VoidInvoiceAllocations(ctx, tenantID, companyID, sourceType, sourceID)
	if err != nil {
		return fmt.Errorf("void allocations: %w", err)
	}
	var total float64
	for _, a := range voided {
		if err := s.giveBackAllocation(ctx, tenantID, companyID, a); err != nil {
			return err
		}
		total += a.Amount
	}
	if sourceType == types.AllocationCreditNote && total > 0 {
		note, err := s.lockInvoiceRow(ctx, tenantID, companyID, sourceID)
		if err != nil {
			return err
		}
		if note == nil {
			return apperr.NotFound("Invoice", sourceID)
		}
		paid, err := invoiceSettlementAmount(note, "amount_paid")
		if err != nil {
			return err
		}
		due, err := invoiceSettlementAmount(note, "balance_due")
		if err != nil {
			return err
		}
		return s.setInvoiceSettlement(ctx, note, paid-total, due+total, time.Time{})
	}
	return nil
}

// giveBackAllocation makes the amount of a voided allocation owed on its
// invoice again and takes its exchange difference out of the ledger.
func (s *DefaultService) giveBackAllocation(ctx context.Context, tenantID, companyID string, a types.InvoiceAllocation) error {
	inv, err := s.lockInvoiceRow(ctx, tenantID, companyID, a.InvoiceID)
	if err != nil {
		return err
	}
	if inv != nil {
		paid, err := invoiceSettlementAmount(inv, "amount_paid")
		if err != nil {
			return err
		}
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return err
		}
		if err := s.setInvoiceSettlement(ctx, inv, paid-a.Amount, due+a.Amount, time.Time{}); err != nil {
			return err
		}
	}
	return s.reverseAllocationFX(ctx, tenantID, companyID, a.ID)
}

// allocatedFrom is the live amount a source has applied.
func (s *DefaultService) allocatedFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) (float64, error) {
	allocs, err := s.financeRepo.InvoiceAllocationsFrom(ctx, tenantID, companyID, sourceType, sourceID)
	if err != nil {
		return 0, err
	}
	return allocatedTotal(allocs), nil
}

func allocatedTotal(allocs []types.InvoiceAllocation) float64 {
	var total float64
	for _, a := range allocs {
		total += a.Amount
	}
	return money.Round(total, money.MaxDecimals)
}

// refreshPartyBalances recomputes the customer's receivable and the supplier's
// payable from the subledger. With enforceCreditLimit a receivable above the
// customer's credit limit is refused. The customer row is locked first, so
// concurrent sales on account see each other's invoices.
func (s *DefaultService) refreshPartyBalances(ctx context.Context, tenantID, companyID, customerID, supplierID string, enforceCreditLimit bool) error {
	if customerID = strings.TrimSpace(customerID); customerID != "" {
		if _, err := s.refreshCustomerBalance(ctx, tenantID, companyID, customerID, enforceCreditLimit); err != nil {
			return err
		}
	}
	if supplierID = strings.TrimSpace(supplierID); supplierID != "" {
		if err := s.refreshSupplierBalance(ctx, tenantID, companyID, supplierID); err != nil {
			return err
		}
	}
	return nil
}

// allocationKey is the stored idempotency key of an allocation: the request's
// key within its source ("" when the request carries none).
func allocationKey(sourceType, sourceID, key string) string {
	if key = strings.TrimSpace(key); key == "" {
		return ""
	}
	return sourceType + ":" + sourceID + ":" + key
}

// replayedAllocation is the live allocation an earlier request with the same
// idempotency key made from this source (allocs, read under the source's row
// lock): the retry gets it back and applies nothing. A request without a key
// always applies; what it may apply is bounded by what the source and the
// invoice still have open.
func replayedAllocation(allocs []types.InvoiceAllocation, inv map[string]any, sourceType, sourceID, key string, requested float64, day string) (*types.AllocationResponse, error) {
	if err := validateAllocationPrecision(requested, allocDecimals(inv)); err != nil {
		return nil, err
	}
	stored := allocationKey(sourceType, sourceID, key)
	if stored == "" {
		return nil, nil
	}
	day = strings.TrimSpace(day)
	for i := range allocs {
		existing := &allocs[i]
		if existing.IdempotencyKey != stored {
			continue
		}
		if existing.InvoiceID != crud.Stringify(inv["id"]) ||
			(requested != 0 && roundAlloc(existing.Amount, inv) != roundAlloc(requested, inv)) ||
			(day != "" && existing.AllocatedOn.UTC().Format(time.DateOnly) != day) {
			return nil, apperr.Conflict("idempotency_key already belongs to a different application")
		}
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return nil, err
		}
		return &types.AllocationResponse{
			Success: true, AllocationID: existing.ID, InvoiceID: existing.InvoiceID,
			Amount: existing.Amount, InvoiceBalanceDue: due,
		}, nil
	}
	return nil, nil
}

// invalidatePartyCache clears the CRUD cache of a customer or vendor written
// here directly.
func (s *DefaultService) invalidatePartyCache(ctx context.Context, entity, tenantID, companyID, id string) {
	if s.cache == nil || !s.cache.Available() || id == "" {
		return
	}
	s.cache.InvalidateFenced(ctx, fmt.Sprintf("crud:%s:%s:%s:%s", entity, tenantID, companyID, id), time.Hour)
	s.cache.InvalidateFenced(ctx, fmt.Sprintf("crud:%s:%s:%s", entity, tenantID, id), time.Hour)
	s.cache.InvalidateFenced(ctx, fmt.Sprintf("crud:%s:%s", entity, id), time.Hour)
	s.cache.InvalidateEntityList(ctx, tenantID, companyID, entity)
}
