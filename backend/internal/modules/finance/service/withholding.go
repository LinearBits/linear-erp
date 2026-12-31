package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Tax deducted at source. A payment's amount is what it settles, so
// everything that applies, approves or refunds payments reads it as before;
// the part deducted as tax never moves as cash. The company owes what it held
// back from a supplier to the tax authority (withholding_tax_payable, declared
// and paid on a withholding return), and gets what a customer held back
// credited by it (withholding_tax_receivable).

const (
	withholdingTypeEntity = "WithholdingType"
	// withholdingPayableAccount holds what the company deducted from suppliers
	// until a withholding return declares it.
	withholdingPayableAccount = "withholding_tax_payable"

	withholdingNumberedMessage = "The certificate number of a supplier payment is given when the payment is posted."
)

// withholdingSides says which types a payment may use.
var withholdingSides = map[string]string{
	"disbursement": types.WithholdingSupplier,
	"receipt":      types.WithholdingCustomer,
}

// stampPaymentWithholding checks the tax a payment says was deducted and
// writes its rate and base. A payment that names a type but no amount gets the
// amount worked out.
func (s *DefaultService) stampPaymentWithholding(ctx context.Context, doc map[string]any, decimals int) error {
	typeID := strings.TrimSpace(crud.Stringify(doc["withholding_type_id"]))
	withheld, sent := conv.AsFloat64(doc["withholding_amount"])
	if typeID == "" {
		if withheld != 0 {
			return apperr.Validation("Choose the withholding type of the tax deducted.").WithDetails(map[string]any{"field": "withholding_type_id"})
		}
		return clearWithholding(doc)
	}
	if sent && withheld == 0 {
		return clearWithholding(doc)
	}
	side, ok := withholdingSides[lowerStatus(doc["payment_type"])]
	if !ok {
		return apperr.Validation("Tax is deducted on a customer receipt or a supplier payment only.")
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(doc["tenant_id"]), crud.Stringify(doc["company_id"]))
	if err != nil {
		return err
	}
	kind, err := s.withholdingType(ctx, resolved, typeID, side)
	if err != nil {
		return err
	}
	if kind == nil {
		return apperr.Validation("Choose an active withholding type for this kind of payment.").WithDetails(map[string]any{"field": "withholding_type_id"})
	}
	amount := conv.ToFloat64(doc["amount"])
	base, hasBase := conv.AsFloat64(doc["withholding_base"])
	var invoice map[string]any
	if kind.MinimumAmount > 0 || !sent || !hasBase {
		invoice, err = s.withholdingInvoice(ctx, resolved, doc["reference_type"], crud.Stringify(doc["reference_id"]))
		if err != nil {
			return err
		}
	}
	if kind.MinimumAmount > 0 {
		currency, whole, rate := crud.Stringify(doc["currency"]), amount, conv.ToFloat64(doc["exchange_rate"])
		if invoice != nil {
			currency, rate = crud.Stringify(invoice["currency"]), conv.ToFloat64(invoice["exchange_rate"])
			whole = conv.ToFloat64(invoice["total"]) - conv.ToFloat64(invoice["tax"])
		}
		inBase, err := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID, currency, whole, rate, "The payment")
		if err != nil {
			return err
		}
		if inBase < kind.MinimumAmount {
			return apperr.Validation("The payment is below the minimum amount for this withholding type.").WithDetails(map[string]any{"field": "withholding_amount"})
		}
	}
	if !sent || !hasBase {
		quotedBase, quoted := withholdingOn(*kind, invoice, amount, decimals)
		if !hasBase {
			base = quotedBase
		}
		if !sent {
			withheld = quoted
		}
	}
	doc["withholding_base"], doc["withholding_amount"] = base, withheld
	if err := requireWholeMinorUnits(doc, decimals, "withholding_base", "withholding_amount"); err != nil {
		return err
	}
	switch {
	case withheld <= 0:
		return apperr.Validation("The tax deducted must be more than zero.").WithDetails(map[string]any{"field": "withholding_amount"})
	case withheld >= amount:
		return apperr.Validation("The tax deducted must be less than the payment.").WithDetails(map[string]any{"field": "withholding_amount"})
	case base > amount || base < withheld:
		return apperr.Validation("The amount before tax must be at least the tax deducted and at most the payment.").WithDetails(map[string]any{"field": "withholding_base"})
	}
	doc["withholding_rate"] = kind.Rate
	switch raw := doc["withholding_certificate_date"].(type) {
	case nil, time.Time, *time.Time:
	default:
		if day := strings.TrimSpace(crud.Stringify(raw)); day != "" {
			if _, err := time.Parse(time.DateOnly, day); err != nil {
				return apperr.Validation("withholding_certificate_date must be a YYYY-MM-DD date")
			}
		}
	}
	return nil
}

func clearWithholding(doc map[string]any) error {
	for _, field := range []string{"withholding_type_id", "withholding_rate", "withholding_base", "withholding_certificate_number", "withholding_certificate_date"} {
		if _, ok := doc[field]; ok {
			doc[field] = nil
		}
	}
	if _, ok := doc["withholding_amount"]; ok {
		doc["withholding_amount"] = 0
	}
	return nil
}

func paymentWithholdingChanged(old, merged map[string]any) bool {
	return crud.Stringify(old["withholding_type_id"]) != crud.Stringify(merged["withholding_type_id"]) ||
		conv.ToFloat64(old["withholding_amount"]) != conv.ToFloat64(merged["withholding_amount"]) ||
		conv.ToFloat64(old["withholding_base"]) != conv.ToFloat64(merged["withholding_base"])
}

// nameWithholdingFields adds the fields the tax is worked out into to a patch
// that changes the payment it is worked out from: an update writes only the
// fields its patch names. The rate is always the type's, never the caller's.
func (s *DefaultService) nameWithholdingFields(ctx context.Context, id string, patch map[string]any) error {
	if !slices.ContainsFunc([]string{"amount", "withholding_type_id", "withholding_rate", "withholding_base", "withholding_amount"}, func(field string) bool {
		_, named := patch[field]
		return named
	}) {
		return nil
	}
	old, err := hookRow(s.Repo().Get(ctx, "Payment", id))
	if err != nil || old == nil {
		return err
	}
	patch["withholding_rate"] = old["withholding_rate"]
	for _, field := range []string{"withholding_base", "withholding_amount"} {
		if _, named := patch[field]; !named {
			patch[field] = old[field]
		}
	}
	return nil
}

// reworkWithholding drops the tax of a payment whose amount or withholding type
// changed while the tax itself did not, so that it is worked out again.
func reworkWithholding(old, merged map[string]any) {
	sameTax := conv.ToFloat64(old["withholding_amount"]) == conv.ToFloat64(merged["withholding_amount"]) &&
		conv.ToFloat64(old["withholding_base"]) == conv.ToFloat64(merged["withholding_base"])
	changed := conv.ToFloat64(old["amount"]) != conv.ToFloat64(merged["amount"]) ||
		crud.Stringify(old["withholding_type_id"]) != crud.Stringify(merged["withholding_type_id"])
	if sameTax && changed && crud.Stringify(merged["withholding_type_id"]) != "" {
		merged["withholding_base"], merged["withholding_amount"] = nil, nil
	}
}

// withholdingOn is the amount before tax a payment covers and the tax to
// deduct from it. Tax is deducted from the document's price without its VAT,
// in the share the payment settles; worked out cumulatively, so instalments
// add up to the tax of the whole. What no document explains is taken whole.
func withholdingOn(kind types.WithholdingType, invoice map[string]any, amount float64, decimals int) (base, tax float64) {
	base = amount
	taxOf := func(net float64) float64 { return money.Round(net*kind.Rate/100, decimals) }
	total := conv.ToFloat64(invoice["total"])
	if total <= 0 {
		return money.Round(base, decimals), taxOf(base)
	}
	paid := conv.ToFloat64(invoice["amount_paid"])
	share := (total - conv.ToFloat64(invoice["tax"])) / total
	netOf := func(settled float64) float64 {
		return money.Round(min(settled, total)*share+max(settled-total, 0), decimals)
	}
	before, after := netOf(paid), netOf(paid+amount)
	return money.Round(after-before, decimals), money.Round(taxOf(after)-taxOf(before), decimals)
}

// withholdingInvoice is the bill or invoice a payment is for, nil when it is
// on account or the document is not one of the company's.
func (s *DefaultService) withholdingInvoice(ctx context.Context, resolved tenant.ResolvedScope, referenceType any, id string) (map[string]any, error) {
	if lowerStatus(referenceType) != "invoice" || strings.TrimSpace(id) == "" {
		return nil, nil
	}
	invoice, err := hookRow(s.Repo().Get(ctx, "Invoice", strings.TrimSpace(id)))
	if err != nil {
		return nil, fmt.Errorf("load the document paid: %w", err)
	}
	if invoice == nil || !rowInScope(invoice, resolved.TenantID, resolved.CompanyID) {
		return nil, nil
	}
	return invoice, nil
}

// withholdingType is an active type of a side, nil when id is not one.
func (s *DefaultService) withholdingType(ctx context.Context, resolved tenant.ResolvedScope, id, side string) (*types.WithholdingType, error) {
	row, err := hookRow(s.Repo().Get(ctx, withholdingTypeEntity, id))
	if err != nil {
		return nil, fmt.Errorf("load withholding type: %w", err)
	}
	if row == nil || !rowInScope(row, resolved.TenantID, resolved.CompanyID) || row["deleted_at"] != nil ||
		!conv.ToBool(row["is_active"]) || crud.Stringify(row["applies_to"]) != side {
		return nil, nil
	}
	kind := withholdingTypeOf(row)
	return &kind, nil
}

func withholdingTypeOf(row map[string]any) types.WithholdingType {
	return types.WithholdingType{
		ID: crud.Stringify(row["id"]), Code: crud.Stringify(row["code"]), Name: crud.Stringify(row["name"]),
		Rate: conv.ToFloat64(row["rate"]), MinimumAmount: conv.ToFloat64(row["minimum_amount"]),
	}
}

// GetPaymentWithholding suggests the tax to deduct from a payment being
// recorded: with the type asked for, else the one of its supplier or customer.
func (s *DefaultService) GetPaymentWithholding(ctx context.Context, req types.PaymentWithholdingRequest) (*types.PaymentWithholding, error) {
	side, ok := withholdingSides[strings.TrimSpace(req.PaymentType)]
	if !ok {
		return nil, apperr.Validation("payment_type must be disbursement or receipt")
	}
	if err := validateAllocationAmount(req.Amount); err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	out := &types.PaymentWithholding{Types: []types.WithholdingType{}, NetAmount: req.Amount}
	rows, _, err := s.Repo().List(ctx, withholdingTypeEntity, map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID,
		"applies_to": side, "is_active": true, "deleted_at": nil, "__skip_total": true,
	}, 200, 0)
	if err != nil {
		return nil, fmt.Errorf("list withholding types: %w", err)
	}
	if len(rows) == 0 {
		return out, nil
	}
	for _, row := range rows {
		out.Types = append(out.Types, withholdingTypeOf(row))
	}
	slices.SortFunc(out.Types, func(a, b types.WithholdingType) int { return cmp.Compare(a.Code, b.Code) })
	invoice, err := s.withholdingInvoice(ctx, resolved, "invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	typeID := ""
	if req.WithholdingTypeID != nil {
		typeID = strings.TrimSpace(*req.WithholdingTypeID)
	} else if typeID, err = s.partyWithholdingType(ctx, resolved, side, req, invoice); err != nil {
		return nil, err
	}
	var kind *types.WithholdingType
	for i := range out.Types {
		if out.Types[i].ID == typeID {
			kind = &out.Types[i]
		}
	}
	if kind == nil || req.Amount == 0 {
		return out, nil
	}
	out.WithholdingTypeID = kind.ID
	currency, whole, rate := req.Currency, req.Amount, 0.0
	if invoice != nil {
		currency, rate = crud.Stringify(invoice["currency"]), conv.ToFloat64(invoice["exchange_rate"])
		whole = conv.ToFloat64(invoice["total"]) - conv.ToFloat64(invoice["tax"])
	}
	if kind.MinimumAmount > 0 {
		inBase, err := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID, currency, whole, rate, "The payment")
		if err != nil {
			return nil, err
		}
		if inBase < kind.MinimumAmount {
			out.WithholdingTypeID, out.BelowMinimum = "", true
			return out, nil
		}
	}
	decimals, err := s.paymentDecimals(ctx, map[string]any{"currency": currency})
	if err != nil {
		return nil, err
	}
	out.WithholdingBase, out.WithholdingAmount = withholdingOn(*kind, invoice, req.Amount, decimals)
	out.NetAmount = money.Round(req.Amount-out.WithholdingAmount, decimals)
	return out, nil
}

// partyWithholdingType is the type set on the supplier or customer of a payment.
func (s *DefaultService) partyWithholdingType(ctx context.Context, resolved tenant.ResolvedScope, side string, req types.PaymentWithholdingRequest, invoice map[string]any) (string, error) {
	entity, field, id := "Vendor", "supplier_id", req.SupplierID
	if side == types.WithholdingCustomer {
		entity, field, id = "Customer", "customer_id", req.CustomerID
	}
	if invoice != nil {
		id = crud.Stringify(invoice[field])
	}
	if id = strings.TrimSpace(id); id == "" {
		return "", nil
	}
	party, err := hookRow(s.Repo().Get(ctx, entity, id))
	if err != nil {
		return "", fmt.Errorf("load the payment's %s: %w", strings.ToLower(entity), err)
	}
	if party == nil || !rowInScope(party, resolved.TenantID, resolved.CompanyID) {
		return "", nil
	}
	return crud.Stringify(party["withholding_type_id"]), nil
}

// withholdingEntry is the ledger line of the tax a payment deducted, in base
// currency.
func (s *DefaultService) withholdingEntry(ctx context.Context, tenantID, companyID string, payment *types.Payment, isDisbursement bool, amount float64) (types.TransactionLedger, error) {
	symbol, notes := "withholding_tax_receivable", "Tax the customer deducted from payment "+payment.PaymentNumber
	if isDisbursement {
		symbol, notes = withholdingPayableAccount, "Tax deducted from payment "+payment.PaymentNumber
	}
	account, err := s.postingAccount(ctx, tenantID, companyID, symbol)
	if err != nil {
		return types.TransactionLedger{}, err
	}
	entry := types.TransactionLedger{AccountID: account, AccountType: symbol, Status: "posted", Notes: notes, Debit: amount}
	if isDisbursement {
		entry.Debit, entry.Credit = 0, amount
	}
	return entry, nil
}

// numberWithholdingCertificate gives a supplier payment the number of the
// certificate its supplier gets. It is taken when the payment posts, so one
// that is never posted leaves no gap.
func (s *DefaultService) numberWithholdingCertificate(ctx context.Context, tenantID, companyID string, payment *types.Payment, isDisbursement bool, on time.Time) error {
	if !isDisbursement {
		return nil
	}
	number, err := allocatePaymentNumber(ctx, s.deps.DB, tenantID, companyID, docnumber.WithholdingCertificateSeries, docnumber.WithholdingCertificatePrefix)
	if err != nil {
		return fmt.Errorf("withholding certificate number: %w", err)
	}
	patch := map[string]any{
		"withholding_certificate_number": number,
		"withholding_certificate_date":   s.accountingDay(ctx, companyID, on, true).Format(time.DateOnly),
	}
	if _, err := s.payments.Repo().Update(ctx, "Payment", payment.ID, patch); err != nil {
		return fmt.Errorf("record withholding certificate: %w", err)
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Payment", payment.ID, nil, patch); err != nil {
		return fmt.Errorf("announce withholding certificate: %w", err)
	}
	return nil
}
