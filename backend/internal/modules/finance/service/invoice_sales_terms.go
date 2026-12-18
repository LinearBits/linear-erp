package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	financedomain "github.com/LinearBits/linear-erp/internal/modules/finance/domain"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// applySalesInvoiceTerms runs on every new sales invoice and credit note,
// whoever creates it (the form, an order, an import, a workflow), once the
// invoice is priced:
//   - an invoice that names no terms and no due date gets its customer's own
//     terms; a customer without any gets what the company's
//     finance.payment_terms rule answers for the invoice total, else the one
//     precedence order of Settings > Sales & CRM: the company default, else
//     Net 30 (salessettings.ResolvePaymentTerms). The rule's decision is
//     stored on the invoice (raw_payload.logic_applied);
//   - terms it does name must be ones an invoice can fall due by;
//   - a credit note may only credit an invoice within the company's credit
//     note window (0 days: no limit).
func (s *DefaultService) applySalesInvoiceTerms(ctx context.Context, data map[string]any, kind invoicekind.Kind) error {
	if kind != invoicekind.Sales && kind != invoicekind.SalesCredit {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	if kind == invoicekind.SalesCredit {
		return s.checkCreditNoteWindow(ctx, resolved.CompanyID, data, s.deps.Now(ctx))
	}
	terms := strings.TrimSpace(conv.AsString(data["payment_terms"]))
	if terms != "" {
		if !salessettings.IsPaymentTerms(terms) && !paymentTermsDaysRe.MatchString(terms) {
			return apperr.Validation("payment_terms must be immediate or a Net period such as net_30")
		}
		_, err := paymentTermDays(terms)
		return err
	}
	if dateValueProvided(data["due_at"]) {
		return nil
	}
	customerID := conv.AsString(data["customer_id"])
	terms, err = customerPaymentTerms(ctx, s.Repo(), customerID)
	if err != nil {
		return err
	}
	if terms == "" {
		termsAmount := conv.ToFloat64(data["total"])
		if converted, convErr := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID,
			conv.AsString(data["currency"]), termsAmount, conv.ToFloat64(data["exchange_rate"]), "invoice"); convErr == nil {
			termsAmount = converted
		}
		ctx, decisions := logicinvoke.WithDecisions(ctx)
		if ruled, ok := financedomain.PaymentTermsFromLogic(ctx, customerID, termsAmount); ok {
			terms = ruled
			if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
				data["raw_payload"] = raw
			}
		}
	}
	if terms == "" {
		terms, err = salessettings.ResolvePaymentTerms(ctx, s.Repo(), resolved.CompanyID, customerID)
		if err != nil {
			return err
		}
	}
	data["payment_terms"] = terms
	return nil
}

// customerPaymentTerms is the terms the customer agreed to, "" when none.
func customerPaymentTerms(ctx context.Context, repo plugincaps.CRUDPort, customerID string) (string, error) {
	if customerID = strings.TrimSpace(customerID); customerID == "" {
		return "", nil
	}
	customer, err := repo.Get(ctx, "Customer", customerID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	return strings.TrimSpace(conv.AsString(customer["payment_terms"])), nil
}

// checkCreditNoteWindow refuses a credit note for an invoice dated more than
// the company's credit note window ago.
func (s *DefaultService) checkCreditNoteWindow(ctx context.Context, companyID string, data map[string]any, now time.Time) error {
	invoiceID := strings.TrimSpace(conv.AsString(data["credited_invoice_id"]))
	if invoiceID == "" {
		return nil
	}
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil || settings.CreditNoteWindowDays <= 0 {
		return err
	}
	invoice, err := s.Repo().Get(ctx, "Invoice", invoiceID)
	if err != nil || invoice == nil {
		// guardCreditedInvoice reports a missing invoice.
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	dated := parseJournalDate(invoice["invoice_date"])
	if dated.IsZero() {
		return nil
	}
	today := localAccountingDay(now, s.companyLocation(ctx, companyID))
	invoiceDay := s.accountingDay(ctx, companyID, dated, true)
	daysOld := int(today.Sub(invoiceDay).Hours() / 24)
	if daysOld < 0 {
		daysOld = 0
	}
	if policy := evaluateCreditNotePolicy(ctx, conv.ToFloat64(data["total"]), daysOld, conv.AsString(data["reason"])); policy.usedLogic && !policy.allowed {
		msg := "credit note is not allowed under company credit-note policy"
		if policy.reason != "" {
			msg += " (" + strings.ReplaceAll(policy.reason, "_", " ") + ")"
		}
		return apperr.Validation(msg)
	}
	if invoiceDay.Before(today.AddDate(0, 0, -settings.CreditNoteWindowDays)) {
		return apperr.Validation(fmt.Sprintf(
			"this invoice is more than %d days old; the company takes credit notes within %d days of the invoice (Settings, Sales & CRM)",
			settings.CreditNoteWindowDays, settings.CreditNoteWindowDays))
	}
	return nil
}

// refuseBlockedInvoiceCustomer refuses issuing a sales invoice to a customer
// who is blocked or archived. A POS sale's invoice was checked at the till (an
// offline sale rung up before the block still lands).
func (s *DefaultService) refuseBlockedInvoiceCustomer(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if kind != invoicekind.Sales || invoiceIsPOSSale(doc) {
		return nil
	}
	customerID := strings.TrimSpace(conv.AsString(doc["customer_id"]))
	if customerID == "" {
		return nil
	}
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil || customer == nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	if customer["archived"] == true || strings.EqualFold(strings.TrimSpace(conv.AsString(customer["status"])), "blocked") {
		return apperr.Validation("this customer is blocked or archived, so they cannot be invoiced; change their status first")
	}
	return nil
}

// supervisorLevel is the role rank (rolelevel) from which a user approves a
// sale past a customer's credit limit ("supervisors approve").
const supervisorLevel = 4

// checkSalesInvoiceCredit runs when a sales invoice is issued and the company
// checks credit on invoices (Settings > Sales & CRM). An invoice raised from a
// sales order was checked when the order was confirmed. One that takes a
// customer with a credit limit past it is refused when the company refuses
// such orders; when it sends them for approval, a supervisor or above may
// issue it (they are the approvers) and anyone else is refused. A
// subscription's renewal is not checked (billsCustomerSubscription).
func (s *DefaultService) checkSalesInvoiceCredit(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if kind != invoicekind.Sales || strings.TrimSpace(conv.AsString(doc["sales_order_id"])) != "" ||
		s.billsCustomerSubscription(ctx, doc) {
		return nil
	}
	customerID := strings.TrimSpace(conv.AsString(doc["customer_id"]))
	if customerID == "" {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	settings, err := salessettings.Load(ctx, s.Repo(), resolved.CompanyID)
	if err != nil || !settings.CreditCheckInvoices {
		return err
	}
	customer, err := s.Repo().Get(ctx, "Customer", customerID)
	if err != nil || customer == nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	limit := conv.ToFloat64(customer["credit_limit"])
	if limit <= 0 {
		return nil
	}
	owed := conv.ToFloat64(customer["account_balance"])
	postingAt, explicit := invoicePostingDate(doc, s.deps.Now(ctx))
	day := s.accountingDay(ctx, resolved.CompanyID, postingAt, explicit)
	fx, err := s.documentFXFor(ctx, resolved.TenantID, resolved.CompanyID, conv.AsString(doc["currency"]), day, "The invoice")
	if err != nil {
		return err
	}
	total := fx.toBase(conv.ToFloat64(doc["total"]))
	if owed+total <= limit {
		return nil
	}
	name := strings.TrimSpace(conv.AsString(customer["full_name"]))
	if name == "" {
		name = "the customer"
	}
	// The limit and what they owe are in the company currency (KWD has 3 decimals).
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	reason := fmt.Sprintf("this invoice takes %s past their credit limit of %.*f (they owe %.*f)", name, decimals, limit, decimals, owed)
	if settings.CreditLimitAction == salessettings.CreditActionApproval && callerIsSupervisor(ctx) {
		return nil
	}
	if settings.CreditLimitAction == salessettings.CreditActionBlock {
		return apperr.Validation("This invoice cannot be issued: " + reason)
	}
	return apperr.Validation("This invoice needs a supervisor: " + reason + ". Save it as a draft for a supervisor to issue, or raise a sales order")
}

// callerIsSupervisor: the caller's role ranks supervisor or above.
func callerIsSupervisor(ctx context.Context) bool {
	return rolelevel.AssignmentLevel(tenant.PolicyRole(tenant.EffectiveRole(ctx, ""))) <= supervisorLevel
}

// invoiceCreditLimitEnforced reports whether the balance refresh of a saved
// invoice refuses a receivable past the customer's credit limit. It is the
// company's invoice credit policy (checkSalesInvoiceCredit) applied under the
// customer's row lock, so two invoices issued at once cannot both slip under
// the limit: enforced when the company checks credit on invoices, except for
// a supervisor where over-limit sales go to approval (they are the
// approvers). The refresh used to refuse every over-limit invoice, which
// undid both the setting and the supervisor's issue.
func (s *DefaultService) invoiceCreditLimitEnforced(ctx context.Context, row map[string]any) bool {
	if !invoiceEnforcesCreditLimit(row) || s.billsCustomerSubscription(ctx, row) {
		return false
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(row["company_id"]))
	if err != nil {
		// Unknown policy: keep the limit.
		return true
	}
	if !settings.CreditCheckInvoices {
		return false
	}
	return !(settings.CreditLimitAction == salessettings.CreditActionApproval && callerIsSupervisor(ctx))
}
