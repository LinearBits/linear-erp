package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// setGenericPaymentDirection derives a generic payment's direction from its
// type: a receipt comes in, a disbursement goes out.
func setGenericPaymentDirection(data map[string]any) error {
	direction, ok := genericPaymentTypes[conv.AsString(data["payment_type"])]
	if !ok {
		return apperr.Validation("a payment's type is receipt or disbursement")
	}
	data["direction"] = direction
	return nil
}

func checkGenericPayment(row map[string]any) error {
	if _, ok := genericPaymentTypes[conv.AsString(row["payment_type"])]; !ok {
		return apperr.Validation("a payment's type is receipt or disbursement; sale, refund, void and gift-card payments are recorded by their modules")
	}
	referenceType := strings.ToLower(strings.TrimSpace(conv.AsString(row["reference_type"])))
	if moduleReferenceTypes[referenceType] {
		return apperr.Validation("sale, return and gift-card payments are recorded by their modules")
	}
	if referenceType == "invoice" && strings.TrimSpace(conv.AsString(row["reference_id"])) == "" {
		return apperr.Validation("invoice payments require reference_id")
	}
	return nil
}

// requirePaymentParty refuses a receipt with no customer or a disbursement
// with no supplier when it is not on an invoice: it posts to receivables or
// payables, which must belong to someone. A payment on an invoice takes the
// invoice's party.
func requirePaymentParty(row map[string]any) error {
	if lowerStatus(row["reference_type"]) == "invoice" {
		return nil
	}
	switch lowerStatus(row["payment_type"]) {
	case "receipt":
		if strings.TrimSpace(conv.AsString(row["customer_id"])) == "" {
			return apperr.Validation("choose the customer who paid").WithDetails(map[string]any{"field": "customer_id", "reason": "required"})
		}
	case "disbursement":
		if strings.TrimSpace(conv.AsString(row["supplier_id"])) == "" {
			return apperr.Validation("choose the supplier you paid").WithDetails(map[string]any{"field": "supplier_id", "reason": "required"})
		}
	}
	return nil
}

// requireWholeMinorUnits refuses a money field that is not a whole number of
// minor units of a currency with the given decimals: the ledger holds whole
// minor units only.
func requireWholeMinorUnits(data map[string]any, decimals int, fields ...string) error {
	for _, f := range fields {
		v, present := data[f]
		if !present || v == nil {
			continue
		}
		amount, err := decimal.NewFromString(strings.TrimSpace(fmt.Sprint(v)))
		if err != nil {
			return apperr.Validation(fmt.Sprintf("%s must be a valid amount", f))
		}
		invalidMinor := fmt.Sprintf("%s must be a whole number of the currency's minor units (%d decimals)", f, decimals)
		if _, ok := ledgerMinor(amount.InexactFloat64(), decimals); !ok {
			return apperr.Validation(invalidMinor)
		}
		minor := amount.Shift(int32(decimals))
		if !minor.Equal(minor.Truncate(0)) {
			return apperr.Validation(invalidMinor)
		}
	}
	return nil
}

// paymentDecimals are the decimals of a payment's currency, the company base
// currency when the payment names none.
func (s *DefaultService) paymentDecimals(ctx context.Context, data map[string]any) (int, error) {
	if cur := strings.TrimSpace(crud.Stringify(data["currency"])); cur != "" {
		return money.Decimals(cur), nil
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(data["tenant_id"]), crud.Stringify(data["company_id"]))
	if err != nil {
		return 0, err
	}
	return s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
}

// paymentBeforeCreate admits only finance's own payments (see above).
func (s *DefaultService) paymentBeforeCreate(ctx context.Context, data map[string]any) error {
	if err := checkGenericPayment(data); err != nil {
		return err
	}
	if err := requirePaymentParty(data); err != nil {
		return err
	}
	if err := s.stampPaymentIdentity(ctx, data); err != nil {
		return err
	}
	decimals, err := s.paymentDecimals(ctx, data)
	if err != nil {
		return err
	}
	if err := requireWholeMinorUnits(data, decimals, "amount"); err != nil {
		return err
	}
	if err := s.normalizePaymentAccount(ctx, data); err != nil {
		return err
	}
	if conv.AsString(data["direction"]) == paymentflow.Out && strings.TrimSpace(crud.Stringify(data["withholding_certificate_number"])) != "" {
		return apperr.Validation(withholdingNumberedMessage)
	}
	if err := s.stampPaymentWithholding(ctx, data, decimals); err != nil {
		return err
	}
	if err := s.holdSupplierPaymentForApproval(ctx, data); err != nil {
		return err
	}
	if strings.TrimSpace(crud.Stringify(data["payment_number"])) == "" {
		resolved, err := tenant.ResolveScope(ctx, crud.Stringify(data["tenant_id"]), crud.Stringify(data["company_id"]))
		if err != nil {
			return err
		}
		number, err := allocatePaymentNumber(ctx, s.deps.DB, resolved.TenantID, resolved.CompanyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
		if err != nil {
			return fmt.Errorf("payment number: %w", err)
		}
		data["payment_number"] = number
	}
	return nil
}

// allocatePaymentNumber takes the next number of the company's payment series
// (a variable so unit tests without a database can number payments).
var allocatePaymentNumber = docnumber.NextFormatted

// stampPaymentIdentity takes the party and currency from the referenced invoice before validating its amount.
func (s *DefaultService) stampPaymentIdentity(ctx context.Context, data map[string]any) error {
	if lowerStatus(data["reference_type"]) != "invoice" {
		return s.stampPaymentPartyName(ctx, data)
	}
	id := strings.TrimSpace(crud.Stringify(data["reference_id"]))
	if id == "" {
		return nil
	}
	invoice, err := s.Repo().Get(ctx, "Invoice", id)
	if apperr.IsNotFound(err) {
		// The invoice application reports a missing or foreign invoice.
		return nil
	}
	if err != nil {
		return fmt.Errorf("load payment invoice: %w", err)
	}
	if invoice == nil {
		return nil
	}
	stampPaymentFromInvoice(data, invoice, tenant.FromContext(ctx).CompanyID)
	return nil
}

// stampPaymentPartyName names the customer or vendor of a payment recorded
// without an invoice, so the payments list shows who paid.
func (s *DefaultService) stampPaymentPartyName(ctx context.Context, data map[string]any) error {
	for _, p := range []struct{ idField, nameField, entity, entityName string }{
		{"customer_id", "customer_name", "Customer", "full_name"},
		{"supplier_id", "supplier_name", "Vendor", "name"},
	} {
		id := strings.TrimSpace(crud.Stringify(data[p.idField]))
		if id == "" || strings.TrimSpace(crud.Stringify(data[p.nameField])) != "" {
			continue
		}
		party, err := s.Repo().Get(ctx, p.entity, id)
		if err != nil && !apperr.IsNotFound(err) {
			return fmt.Errorf("load payment %s: %w", strings.ToLower(p.entity), err)
		}
		if party == nil {
			continue
		}
		if name := strings.TrimSpace(crud.Stringify(party[p.entityName])); name != "" {
			data[p.nameField] = name
		}
	}
	return nil
}

// stampPaymentFromInvoice copies the invoice's number, currency and party onto a payment
// that names none. A payment sent for another company's invoice is left alone:
// the payment's company (else the caller's active company) must be the
// invoice's.
func stampPaymentFromInvoice(data, invoice map[string]any, scopeCompanyID string) {
	company := strings.TrimSpace(crud.Stringify(data["company_id"]))
	if company == "" {
		company = strings.TrimSpace(scopeCompanyID)
	}
	if company != "" && crud.Stringify(invoice["company_id"]) != company {
		return
	}
	fill := func(dst, src string) {
		if strings.TrimSpace(crud.Stringify(data[dst])) == "" {
			if v := strings.TrimSpace(crud.Stringify(invoice[src])); v != "" {
				data[dst] = v
			}
		}
	}
	fill("reference_number", "invoice_number")
	fill("currency", "currency")
	if lowerStatus(data["payment_type"]) == "disbursement" {
		fill("supplier_id", "supplier_id")
		fill("supplier_name", "supplier_name")
		return
	}
	fill("customer_id", "customer_id")
	fill("customer_name", "customer_name")
}

// paymentLabels are what anybody may write on a payment that a sale, a deposit
// or a refund recorded: nothing in the books depends on them.
var paymentLabels = []string{"attachment_url", "tags", customfields.Column}

// paymentBeforeUpdate refuses generic changes to module-owned payments, but for
// their labels, and keeps a journaled payment consistent with its journal: its
// status can only leave "completed" through voidPaymentAccounting, which
// reverses the journal and the invoice application.
func (s *DefaultService) paymentBeforeUpdate(ctx context.Context, id string, merged map[string]any) error {
	decimals, err := s.paymentDecimals(ctx, merged)
	if err != nil {
		return err
	}
	if err := requireWholeMinorUnits(merged, decimals, "amount"); err != nil {
		return err
	}
	resolved, err := tenant.ResolveScope(ctx, crud.Stringify(merged["tenant_id"]), crud.Stringify(merged["company_id"]))
	if err != nil {
		return err
	}
	old, err := s.lockPaymentRow(ctx, resolved.TenantID, resolved.CompanyID, id)
	if err != nil {
		return err
	}
	if old == nil {
		return apperr.NotFound("Payment", id)
	}
	if checkGenericPayment(old) != nil && !rowChanged(old, merged, paymentLabels...) {
		return nil
	}
	oldStatus := lowerStatus(old["status"])
	if isRefundPaymentType(crud.Stringify(old["payment_type"])) {
		return s.checkPendingRefundUpdate(ctx, id, old, merged)
	}
	if checkGenericPayment(old) != nil {
		return apperr.Conflict("sale, refund, void and gift-card payments are changed only by their modules")
	}
	if err := checkGenericPayment(merged); err != nil {
		return err
	}
	for _, field := range []string{"payment_type", "reference_type", "customer_id", "supplier_id"} {
		if crud.Stringify(old[field]) == crud.Stringify(merged[field]) {
			continue
		}
		if err := requirePaymentParty(merged); err != nil {
			return err
		}
	}
	if crud.Stringify(old["payment_account_id"]) != crud.Stringify(merged["payment_account_id"]) {
		if err := s.normalizePaymentAccount(ctx, merged); err != nil {
			return err
		}
	}
	if oldStatus == "voided" && lowerStatus(merged["status"]) != "voided" {
		return apperr.Conflict("a voided payment cannot be reopened")
	}
	reworkWithholding(old, merged)
	if paymentWithholdingChanged(old, merged) || conv.ToFloat64(old["amount"]) != conv.ToFloat64(merged["amount"]) {
		if err := s.stampPaymentWithholding(ctx, merged, decimals); err != nil {
			return err
		}
	}
	if conv.AsString(old["direction"]) == paymentflow.Out &&
		crud.Stringify(old["withholding_certificate_number"]) != crud.Stringify(merged["withholding_certificate_number"]) {
		return apperr.Conflict(withholdingNumberedMessage)
	}
	if err := s.refuseCompletingPendingPayment(ctx, id, old, merged); err != nil {
		return err
	}
	if oldStatus != "completed" {
		if err := s.holdSupplierPaymentForApproval(ctx, merged); err != nil {
			return err
		}
	}
	newStatus := lowerStatus(merged["status"])
	if newStatus == oldStatus && !paymentPostingFieldsChanged(old, merged) {
		return nil
	}
	posted, err := s.paymentIsPosted(ctx, old, id)
	if err != nil {
		return err
	}
	if posted {
		return apperr.Conflict("a posted payment's accounting fields change only through voidPaymentAccounting")
	}
	return nil
}

func paymentPostingFieldsChanged(old, merged map[string]any) bool {
	for _, field := range []string{
		"tenant_id", "company_id", "payment_type", "payment_number", "reference_type", "reference_id",
		"reference_number", "customer_id", "supplier_id", "payment_method", "bank_account", "payment_account_id",
		"direction", "currency",
	} {
		if crud.Stringify(old[field]) != crud.Stringify(merged[field]) {
			return true
		}
	}
	if conv.ToFloat64(old["amount"]) != conv.ToFloat64(merged["amount"]) || paymentWithholdingChanged(old, merged) ||
		conv.ToFloat64(old["exchange_rate"]) != conv.ToFloat64(merged["exchange_rate"]) ||
		conv.ToBool(old["voided"]) != conv.ToBool(merged["voided"]) ||
		crud.Stringify(old["voided_by_id"]) != crud.Stringify(merged["voided_by_id"]) ||
		crud.Stringify(old["void_reason"]) != crud.Stringify(merged["void_reason"]) {
		return true
	}
	oldPaidAt, newPaidAt := parseJournalDate(old["paid_at"]), parseJournalDate(merged["paid_at"])
	oldVoidedAt, newVoidedAt := parseJournalDate(old["voided_at"]), parseJournalDate(merged["voided_at"])
	return !oldPaidAt.Equal(newPaidAt) ||
		dateValueProvided(old["paid_at"]) != dateValueProvided(merged["paid_at"]) ||
		!oldVoidedAt.Equal(newVoidedAt) ||
		dateValueProvided(old["voided_at"]) != dateValueProvided(merged["voided_at"])
}

// journalCompletedPayment posts a payment in its save transaction when it is
// saved completed (created completed, or moved to completed), applying it to
// its invoice: a completed payment always has its journal, and a posting the
// ledger refuses (overpayment, closed period, currency mismatch) refuses the
// save. Idempotent per payment. A module-owned payment was posted by the module
// that recorded it.
func (s *DefaultService) journalCompletedPayment(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	row, err := s.Repo().Get(ctx, "Payment", id)
	if err != nil {
		return fmt.Errorf("reload payment: %w", err)
	}
	if row == nil || checkGenericPayment(row) != nil ||
		!paymentStatusPostable(crud.Stringify(row["status"])) || conv.ToBool(row["voided"]) || row["voided_at"] != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil
	}
	_, err = s.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{
		PaymentID: id,
		TenantID:  crud.Stringify(row["tenant_id"]),
		CompanyID: crud.Stringify(row["company_id"]),
	})
	return err
}

func (s *DefaultService) paymentBeforeDelete(ctx context.Context, id string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	old, err := s.lockPaymentRow(ctx, resolved.TenantID, resolved.CompanyID, id)
	if err != nil {
		return err
	}
	if old == nil {
		return apperr.NotFound("Payment", id)
	}
	isUnpostedRefund := isRefundPaymentType(crud.Stringify(old["payment_type"])) &&
		lowerStatus(old["status"]) != "completed"
	if checkGenericPayment(old) != nil && !isUnpostedRefund {
		return apperr.Conflict("sale, refund, void and gift-card payments are changed only by their modules")
	}
	posted, err := s.paymentIsPosted(ctx, old, id)
	if err != nil {
		return err
	}
	if posted {
		return apperr.Conflict("a posted payment cannot be deleted; void it instead")
	}
	if isUnpostedRefund {
		allocs, err := s.financeRepo.CreditRefundAllocationsOf(ctx, resolved.TenantID, resolved.CompanyID, id)
		if err != nil {
			return fmt.Errorf("refund allocations lookup: %w", err)
		}
		if len(allocs) > 0 {
			return apperr.Conflict("a posted payment cannot be deleted; void it instead")
		}
	}
	// A payment waiting for its approval chain takes its request with it.
	return route.CancelPendingApprovalWorkflow(ctx, s.Repo(), paymentApprovalRecord(old["payment_type"]), id)
}

// checkPendingRefundUpdate allows cancelling (or annotating) a pending credit
// refund that waits for approval, while refusing any edit to its posting
// fields or direct completion outside its approval chain.
func (s *DefaultService) checkPendingRefundUpdate(ctx context.Context, id string, old, merged map[string]any) error {
	oldStatus := lowerStatus(old["status"])
	if oldStatus == "voided" && lowerStatus(merged["status"]) != "voided" {
		return apperr.Conflict("a voided payment cannot be reopened")
	}
	if oldStatus != "pending" {
		return apperr.Conflict("sale, refund, void and gift-card payments are changed only by their modules")
	}
	oldRefundData := decodeRefundRawPayload(old["raw_payload"])
	newRefundData := decodeRefundRawPayload(merged["raw_payload"])
	if paymentPostingFieldsChanged(old, merged) || !reflect.DeepEqual(oldRefundData, newRefundData) {
		pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), paymentApprovalRecord(old["payment_type"]), id)
		if err != nil {
			return err
		}
		if pending != nil {
			return apperr.Conflict("This payment is waiting for approval and cannot be changed. Cancel it and record a new one.")
		}
		return apperr.Conflict("sale, refund, void and gift-card payments are changed only by their modules")
	}
	if err := s.refuseCompletingPendingPayment(ctx, id, old, merged); err != nil {
		return err
	}
	switch lowerStatus(merged["status"]) {
	case "cancelled", "failed":
		if isCardRefund(old) {
			return s.cancelCardRefund(ctx, old)
		}
		return nil
	case "pending":
		return nil
	default:
		return apperr.Conflict("sale, refund, void and gift-card payments are changed only by their modules")
	}
}

func (s *DefaultService) paymentIsPosted(ctx context.Context, row map[string]any, id string) (bool, error) {
	j, err := s.postedPaymentJournal(ctx, crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"]), id)
	if err != nil {
		return false, err
	}
	return j != nil, nil
}
