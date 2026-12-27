package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	financedomain "github.com/LinearBits/linear-erp/internal/modules/finance/domain"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// applySalesInvoiceTerms runs on every new sales invoice and credit note,
// whoever creates it (the form, an order, an import, a workflow), once the
// invoice is priced:
//   - an invoice that names no terms and no due date gets its customer's own
//     terms; a customer without any gets what the finance.payment_terms rule
//     answers for the invoice, else the one precedence order of Settings >
//     Sales & CRM: the company default, else Net 30
//     (salessettings.ResolvePaymentTerms);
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
	own := ownRule(ctx, financedomain.PaymentTermsLogicKey)
	if own && terms != "" {
		open, err := s.orderLeftTermsOpen(ctx, resolved.CompanyID, data, terms)
		if err != nil {
			return err
		}
		if open {
			terms = ""
		}
	}
	if salessettings.IsPaymentTerms(terms) || paymentTermsDaysRe.MatchString(terms) {
		_, err := paymentTermDays(terms)
		return err
	}
	// A copy of an invoice brings the label the company's rule gave the first
	// one. The rule answers for the copy as well.
	if terms != "" && !(own && ruleSays(ctx, financedomain.PaymentTermsLogicKey, terms)) {
		return apperr.Validation("payment_terms must be immediate or a Net period such as net_30")
	}
	if dateValueProvided(data["due_at"]) {
		return nil
	}
	customerID := conv.AsString(data["customer_id"])
	terms, tier, err := customerTerms(ctx, s.Repo(), customerID)
	if err != nil {
		return err
	}
	var days *int
	if terms == "" {
		q := financedomain.TermsQuestion{
			CustomerID: customerID, CustomerTier: tier, Currency: conv.AsString(data["currency"]), Total: conv.ToFloat64(data["total"]),
		}
		if own && strings.TrimSpace(q.Currency) == "" {
			if q.Currency, err = s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID); err != nil {
				return err
			}
		}
		converted, convErr := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID,
			q.Currency, q.Total, conv.ToFloat64(data["exchange_rate"]), "invoice")
		if convErr == nil {
			q.Total = converted
		}
		// Without an exchange rate the total is a number in another currency,
		// which would pick the wrong row of the company's rule. Issuing the
		// invoice needs the rate, and the rule is asked again then.
		if convErr == nil || !own {
			if ruled, ok := financedomain.PaymentTermsFromLogic(ctx, q); ok {
				terms, days = ruled.Terms, &ruled.Days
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
	if own {
		noteWorkedOutTerms(data, terms, days)
	}
	return nil
}

// orderLeftTermsOpen reports whether terms are only what Settings gave the
// invoice of a sales order that names none: nobody chose them.
func (s *DefaultService) orderLeftTermsOpen(ctx context.Context, companyID string, data map[string]any, terms string) (bool, error) {
	orderID := strings.TrimSpace(conv.AsString(data["sales_order_id"]))
	if orderID == "" {
		return false, nil
	}
	order, err := s.Repo().Get(ctx, "SalesOrder", orderID)
	if err != nil || order == nil || strings.TrimSpace(conv.AsString(order["payment_terms"])) != "" {
		if apperr.IsNotFound(err) {
			err = nil
		}
		return false, err
	}
	given, err := salessettings.ResolvePaymentTerms(ctx, s.Repo(), companyID, conv.AsString(data["customer_id"]))
	return err == nil && given == terms, err
}

// customerTerms is the terms the customer agreed to, "" when none, and their
// loyalty tier.
func customerTerms(ctx context.Context, repo plugincaps.CRUDPort, customerID string) (terms, tier string, err error) {
	if customerID = strings.TrimSpace(customerID); customerID == "" {
		return "", "", nil
	}
	customer, err := repo.Get(ctx, "Customer", customerID)
	if err != nil && !apperr.IsNotFound(err) {
		return "", "", err
	}
	return strings.TrimSpace(conv.AsString(customer["payment_terms"])), conv.AsString(customer["loyalty_tier"]), nil
}

// workedOutTermsField is where an invoice's raw_payload keeps the terms nobody
// chose, in a company with a finance.payment_terms rule of its own: what they
// were, to tell them from terms a person sets later, and the days the rule
// gave, which its label need not spell out.
const workedOutTermsField = "payment_terms_rule"

func noteWorkedOutTerms(doc map[string]any, terms string, days *int) {
	note := map[string]any{"terms": terms}
	if days != nil {
		note["due_days"] = *days
	}
	payload := maps.Clone(invoicePayload(doc))
	if payload == nil {
		payload = map[string]any{}
	}
	payload[workedOutTermsField] = note
	doc["raw_payload"] = payload
}

// workedOutTerms reads back what noteWorkedOutTerms kept.
func workedOutTerms(doc map[string]any) map[string]any {
	note, _ := conv.JSONObject(invoicePayload(doc)[workedOutTermsField])
	return note
}

// reviseInvoiceTerms works out a draft's terms anew when nobody chose them and
// the company has a rule of its own for them: its lines, customer or currency
// may have changed since the rule answered.
func (s *DefaultService) reviseInvoiceTerms(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	terms := strings.TrimSpace(conv.AsString(doc["payment_terms"]))
	if kind != invoicekind.Sales || dateValueProvided(doc["due_at"]) ||
		(terms != "" && terms != conv.AsString(workedOutTerms(doc)["terms"])) ||
		!ownRule(ctx, financedomain.PaymentTermsLogicKey) {
		return nil
	}
	doc["payment_terms"] = nil
	return s.applySalesInvoiceTerms(ctx, doc, kind)
}

// invoiceTermDays is how many days after its date an invoice falls due.
func invoiceTermDays(doc map[string]any) (int, error) {
	terms := strings.TrimSpace(conv.AsString(doc["payment_terms"]))
	if note := workedOutTerms(doc); note["due_days"] != nil && terms == conv.AsString(note["terms"]) {
		return conv.ToInt(note["due_days"]), nil
	}
	return paymentTermDays(terms)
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
//
// A sales.credit_check rule of the company's own decides instead of the limit
// itself, whether or not the setting is on. A customer without a limit is not
// put to it, as on a sales order: to a rule that compares with the credit left,
// no limit reads as no credit.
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
	if err != nil {
		return err
	}
	own := ownRule(ctx, salesCreditCheckLogicKey)
	if !own && !settings.CreditCheckInvoices {
		return nil
	}
	if own {
		// The balance refresh does not repeat a rule's decision, so the customer
		// is locked for it and two invoices issued at once are judged in turn.
		// The number comes first: every invoice locks its series before its
		// customer.
		if err := s.numberInvoice(ctx, doc, kind); err != nil {
			return err
		}
		if err := s.lockInvoiceCustomer(ctx, doc); err != nil {
			return err
		}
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
	within := owed+total <= limit
	approved, ruled, why := within || !settings.CreditCheckInvoices, false, ""
	if own {
		if answer, reason, ok := askCreditRule(ctx, customer, total, limit, owed); ok {
			approved, ruled, why = answer, true, reason
		}
	}
	if approved {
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
	switch {
	case ruled && within && why != "":
		reason = why
	case ruled && within:
		reason = "your credit rule does not approve it for " + name
	case why != "":
		reason += ": " + why
	}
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
// approvers), and except where a rule of the company's own decides: it was
// asked under that lock and may allow more than the limit. The refresh used to
// refuse every over-limit invoice, which undid both the setting and the
// supervisor's issue.
func (s *DefaultService) invoiceCreditLimitEnforced(ctx context.Context, row map[string]any) bool {
	if !invoiceEnforcesCreditLimit(row) || s.billsCustomerSubscription(ctx, row) || ownRule(ctx, salesCreditCheckLogicKey) {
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
