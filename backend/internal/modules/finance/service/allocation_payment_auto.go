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
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// AllocatePaymentToOpenInvoices applies a payment's unapplied part to its
// party's open invoices (a customer's for a receipt or settlement, a
// supplier's bills for a disbursement) in the payment's currency, oldest due
// first unless the company's rule names another order. It returns the
// allocations and what stays unapplied (a credit on the party's account). It
// runs in the caller's transaction.
func (s *DefaultService) AllocatePaymentToOpenInvoices(ctx context.Context, paymentID string) ([]types.InvoiceSettlement, float64, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, 0, err
	}
	payment, err := s.lockPaymentRow(ctx, resolved.TenantID, resolved.CompanyID, paymentID)
	if err != nil {
		return nil, 0, err
	}
	if payment == nil {
		return nil, 0, apperr.NotFound("Payment", paymentID)
	}
	if err := requirePostablePaymentRow(payment); err != nil {
		return nil, 0, err
	}
	paymentType := crud.Stringify(payment["payment_type"])
	partyEntity, partyField, invoiceType := "Customer", "customer_id", invoicekind.TypeSales
	switch {
	case containsString(types.ReceivablePaymentTypes, paymentType):
	case containsString(types.PayablePaymentTypes, paymentType):
		partyEntity, partyField, invoiceType = "vendor", "supplier_id", invoicekind.TypePurchase
	default:
		return nil, 0, apperr.Validation("only a customer or supplier payment is applied to invoices")
	}
	partyID := crud.Stringify(payment[partyField])
	if partyID == "" {
		return nil, 0, apperr.Validation("the payment names no customer or supplier")
	}
	// The party first: concurrent payments of one party take turns.
	partyRows, _, err := s.Repo().ListForUpdate(ctx, partyEntity, map[string]any{
		"id": partyID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, 0, fmt.Errorf("lock party: %w", err)
	}
	if len(partyRows) == 0 {
		return nil, 0, apperr.NotFound(partyEntity, partyID)
	}
	rows, err := s.listOpenInvoicesForUpdate(ctx, resolved.TenantID, resolved.CompanyID, partyField, partyID, invoiceType)
	if err != nil {
		return nil, 0, err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, 0, err
	}
	payCurrency := documentCurrency(payment, base)
	// The company's finance.payment_allocation rule decides the order and
	// whether an item may be part-paid; its decision is stored on the payment.
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	plan := paymentAllocationPlan(ctx, allocationSource{
		kind: allocSourcePayment, partyType: strings.ToLower(partyEntity), amount: conv.ToFloat64(payment["amount"]),
		currency: payCurrency, method: crud.Stringify(payment["payment_method"]),
	}, rows)
	// Applied as of the day the money came in (a receipt recorded late
	// settles from its date), never later than now.
	on := time.Now()
	if paidAt := parseJournalDate(payment["paid_at"]); !paidAt.IsZero() && paidAt.Before(on) {
		on = paidAt
	}
	if payCurrency == base {
		out, rest, err := s.allocateBaseCurrencyPayment(ctx, resolved.TenantID, resolved.CompanyID, payment, paymentID, partyField, partyID, rows, base, on, plan)
		if err != nil {
			return nil, 0, err
		}
		return out, rest, s.storePaymentDecisions(ctx, payment, decisions)
	}
	applied, err := s.allocatedFrom(ctx, resolved.TenantID, resolved.CompanyID, types.AllocationPayment, paymentID)
	if err != nil {
		return nil, 0, err
	}
	refunded, err := s.refundedFrom(ctx, resolved.TenantID, resolved.CompanyID, types.AllocationPayment, paymentID)
	if err != nil {
		return nil, 0, err
	}
	if partyField == "customer_id" && partyID != "" {
		reserved, _, err := s.reservedCreditAmount(ctx, resolved.TenantID, resolved.CompanyID, partyID, types.AllocationPayment, paymentID)
		if err != nil {
			return nil, 0, err
		}
		refunded += reserved
	}
	remaining, err := unappliedPaymentAmount(payment, applied+refunded)
	if err != nil {
		return nil, 0, err
	}
	open := make([]map[string]any, 0, len(rows))
	for _, inv := range rows {
		if !invoiceStatusAcceptsPayment(crud.Stringify(inv["status"])) || documentCurrency(inv, base) != payCurrency {
			continue
		}
		open = append(open, inv)
	}
	sortOpenItems(open, plan.strategy)
	customerID, supplierID := partyID, ""
	if partyField == "supplier_id" {
		customerID, supplierID = "", partyID
	}
	var out []types.InvoiceSettlement
	for _, inv := range open {
		if remaining <= 0 {
			break
		}
		due, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return nil, 0, err
		}
		if plan.skips(due, remaining) {
			continue
		}
		// The exchange difference posts on the allocation's day: today when the
		// books of that day are closed since.
		day := notBeforeInvoice(on, inv)
		if _, err := s.checkPostingPeriod(ctx, resolved.TenantID, resolved.CompanyID, day); apperr.IsBadRequest(err) {
			day = s.voidDay(ctx, resolved.CompanyID)
		} else if err != nil {
			return nil, 0, err
		}
		a, err := s.allocate(ctx, resolved.TenantID, resolved.CompanyID, inv, types.AllocationPayment, paymentID,
			math.Min(remaining, due), day, "")
		if err != nil {
			return nil, 0, err
		}
		if err := s.postAllocationFX(ctx, resolved.TenantID, resolved.CompanyID, a, inv, payment, customerID, supplierID); err != nil {
			return nil, 0, err
		}
		out = append(out, types.InvoiceSettlement{InvoiceID: a.InvoiceID, Amount: a.Amount,
			BalanceDue: conv.ToFloat64(inv["balance_due"]), SaleID: crud.Stringify(inv["sale_id"])})
		remaining = roundAlloc(remaining-a.Amount, payment)
	}
	return out, remaining, s.storePaymentDecisions(ctx, payment, decisions)
}

// allocateBaseCurrencyPayment applies a payment booked in the company base
// currency onto every open invoice of the party, including invoices in
// another currency. The cash is in base; each invoice is reduced by the
// document amount that the base cash covers at that invoice's own rate.
// Realized exchange difference is posted only when the invoice is also in
// base (there is then nothing to post). A foreign invoice was already booked
// at its rate, and this settlement credits receivables for that base amount.
func (s *DefaultService) allocateBaseCurrencyPayment(
	ctx context.Context,
	tenantID, companyID string,
	payment map[string]any,
	paymentID, partyField, partyID string,
	rows []map[string]any,
	base string,
	on time.Time,
	plan allocationPlan,
) ([]types.InvoiceSettlement, float64, error) {
	d := money.Decimals(base)
	allocated, err := s.allocatedBase(ctx, tenantID, companyID, paymentID, base)
	if err != nil {
		return nil, 0, err
	}
	// What a refund paid back of the payment is in its (base) currency.
	refunded, err := s.refundedFrom(ctx, tenantID, companyID, types.AllocationPayment, paymentID)
	if err != nil {
		return nil, 0, err
	}
	if partyField == "customer_id" && partyID != "" {
		reserved, _, err := s.reservedCreditAmount(ctx, tenantID, companyID, partyID, types.AllocationPayment, paymentID)
		if err != nil {
			return nil, 0, err
		}
		refunded += reserved
	}
	remainingBase, err := unappliedPaymentAmount(payment, allocated+refunded)
	if err != nil {
		return nil, 0, err
	}
	remainingBase = money.Round(remainingBase, d)
	open := make([]map[string]any, 0, len(rows))
	for _, inv := range rows {
		if invoiceStatusAcceptsPayment(crud.Stringify(inv["status"])) {
			open = append(open, inv)
		}
	}
	sortOpenItems(open, plan.strategy)
	customerID, supplierID := partyID, ""
	if partyField == "supplier_id" {
		customerID, supplierID = "", partyID
	}
	var out []types.InvoiceSettlement
	for _, inv := range open {
		if remainingBase <= 0 {
			break
		}
		invCurrency := documentCurrency(inv, base)
		rate := 1.0
		if invCurrency != base {
			rate = conv.ToFloat64(inv["exchange_rate"])
			if rate <= 0 {
				return nil, 0, apperr.Validation(fmt.Sprintf("invoice %s is in %s and has no exchange rate, so a %s settlement cannot close it", crud.Stringify(inv["invoice_number"]), invCurrency, base))
			}
		}
		balanceDue, err := invoiceSettlementAmount(inv, "balance_due")
		if err != nil {
			return nil, 0, err
		}
		openBase := money.Round(balanceDue*rate, d)
		if openBase <= 0 || plan.skips(openBase, remainingBase) {
			continue
		}
		takeBase := math.Min(remainingBase, openBase)
		takeBaseUnits := money.ToMinor(takeBase, d)
		docDecimals := money.Decimals(invCurrency)
		// Cash for the whole base value settles the whole balance. Converting
		// the base value back at a rate below one can fall a unit short.
		docUnits := money.ToMinor(balanceDue, docDecimals)
		if takeBaseUnits < money.ToMinor(openBase, d) {
			docUnits = min(money.ToMinor(takeBase/rate, docDecimals), docUnits)
		}
		// A rounded-up document unit may cost more base currency than is left.
		for docUnits > 0 && money.ToMinor(money.FromMinor(docUnits, docDecimals)*rate, d) > takeBaseUnits {
			docUnits--
		}
		if docUnits == 0 {
			continue
		}
		takeDoc := money.FromMinor(docUnits, docDecimals)
		a, err := s.allocate(ctx, tenantID, companyID, inv, types.AllocationPayment, paymentID, takeDoc, notBeforeInvoice(on, inv), "")
		if err != nil {
			return nil, 0, err
		}
		if invCurrency == documentCurrency(payment, base) {
			if err := s.postAllocationFX(ctx, tenantID, companyID, a, inv, payment, customerID, supplierID); err != nil {
				return nil, 0, err
			}
		}
		out = append(out, types.InvoiceSettlement{InvoiceID: a.InvoiceID, Amount: a.Amount,
			BalanceDue: conv.ToFloat64(inv["balance_due"]), SaleID: crud.Stringify(inv["sale_id"])})
		remainingBase = money.Round(remainingBase-money.Round(takeDoc*rate, d), d)
		if remainingBase < 0 {
			remainingBase = 0
		}
	}
	return out, remainingBase, nil
}

// notBeforeInvoice is the day an allocation of a payment received on `on`
// takes effect: an invoice issued after the money came in is settled from
// its own date.
func notBeforeInvoice(on time.Time, inv map[string]any) time.Time {
	issued := parseJournalDate(inv["invoice_date"])
	if issued.IsZero() {
		issued = parseJournalDate(inv["created_at"])
	}
	if issued.After(on) {
		return issued
	}
	return on
}

// allocatedBase is the base-currency value of the live allocations of a
// payment: each allocation's document amount at that invoice's exchange rate.
func (s *DefaultService) allocatedBase(ctx context.Context, tenantID, companyID, paymentID, base string) (float64, error) {
	allocs, err := s.financeRepo.InvoiceAllocationsFrom(ctx, tenantID, companyID, types.AllocationPayment, paymentID)
	if err != nil {
		return 0, err
	}
	return s.allocatedBaseForAllocations(ctx, tenantID, companyID, allocs, base)
}

func (s *DefaultService) allocatedBaseForAllocations(ctx context.Context, tenantID, companyID string, allocs []types.InvoiceAllocation, base string) (float64, error) {
	refs := make([]plugincaps.EntityRef, len(allocs))
	for i, a := range allocs {
		refs[i] = plugincaps.EntityRef{Entity: "Invoice", ID: a.InvoiceID}
	}
	invoices, err := plugincaps.GetEach(ctx, s.Repo(), refs)
	if err != nil {
		return 0, fmt.Errorf("load allocated invoices: %w", err)
	}
	return allocatedBaseFromInvoices(tenantID, companyID, allocs, base, func(id string) map[string]any {
		return invoices[plugincaps.EntityRef{Entity: "Invoice", ID: id}]
	})
}

func allocatedBaseFromInvoices(tenantID, companyID string, allocs []types.InvoiceAllocation, base string, invoice func(string) map[string]any) (float64, error) {
	d := money.Decimals(base)
	var total float64
	for _, a := range allocs {
		inv := invoice(a.InvoiceID)
		if inv == nil || crud.Stringify(inv["tenant_id"]) != tenantID || crud.Stringify(inv["company_id"]) != companyID {
			return 0, apperr.NotFound("Invoice", a.InvoiceID)
		}
		rate := 1.0
		if documentCurrency(inv, base) != base {
			rate = conv.ToFloat64(inv["exchange_rate"])
			if rate <= 0 {
				return 0, apperr.Validation(fmt.Sprintf("invoice %s is in %s and has no exchange rate", crud.Stringify(inv["invoice_number"]), documentCurrency(inv, base)))
			}
		}
		total += money.Round(a.Amount*rate, d)
	}
	return money.Round(total, d), nil
}

// ApplyPaymentToOpenInvoices applies a posted payment to its party's open
// invoices or bills, oldest due first (see AllocatePaymentToOpenInvoices).
func (s *DefaultService) ApplyPaymentToOpenInvoices(ctx context.Context, req types.ApplyPaymentToOpenInvoicesRequest) (*types.ApplyPaymentToOpenInvoicesResponse, error) {
	if strings.TrimSpace(req.PaymentID) == "" {
		return nil, apperr.Validation("payment_id is required")
	}
	out := &types.ApplyPaymentToOpenInvoicesResponse{Allocations: []types.InvoiceSettlement{}}
	err := s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		allocs, unapplied, err := s.AllocatePaymentToOpenInvoices(txCtx, req.PaymentID)
		if err != nil {
			return err
		}
		if allocs != nil {
			out.Allocations = allocs
		}
		out.Unapplied = unapplied
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
