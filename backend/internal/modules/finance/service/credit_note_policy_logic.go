package service

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const financeCreditNotePolicyLogicKey = "finance.credit_note_policy"

type creditNotePolicyResult struct {
	allowed          bool
	requiresApproval bool
	autoApprove      bool
	reason           string
	usedLogic        bool
}

// creditNoteQuestion is a credit note as finance.credit_note_policy is told
// about it.
type creditNoteQuestion struct {
	partyType string
	amount    float64
	currency  string
	// baseAmount is the amount in the company's currency, nil while the note's
	// exchange rate is not known.
	baseAmount *float64
	// namesInvoice is false when nothing says which invoice is credited, and
	// then there is no age to go by.
	namesInvoice bool
	daysOld      int
	reason       string
}

func evaluateCreditNotePolicy(ctx context.Context, q creditNoteQuestion) creditNotePolicyResult {
	in := map[string]any{
		"party_type":         q.partyType,
		"credit_amount":      max(q.amount, 0),
		"currency":           q.currency,
		"names_invoice":      q.namesInvoice,
		"days_since_invoice": float64(max(q.daysOld, 0)),
		"requester_role":     strings.TrimSpace(tenant.FromContext(ctx).Role),
		"reason":             strings.ToLower(strings.TrimSpace(q.reason)),
	}
	if q.baseAmount != nil {
		in["base_amount"] = max(*q.baseAmount, 0)
	}
	r, ok := logicinvoke.ResolveOptional(ctx, financeCreditNotePolicyLogicKey, in)
	if !ok || r.Error != "" || !r.UsedLogic {
		return creditNotePolicyResult{allowed: true}
	}
	out := creditNotePolicyResult{allowed: true, usedLogic: true}
	if v, found := logicinvoke.BoolOutput(r.Output, "allowed"); found {
		out.allowed = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = v
	}
	if v, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = v
	}
	if rsn, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = rsn
	}
	return out
}

// checkCreditNote decides whether a credit note may be made and, once it is
// issued, whether its issuer may issue it. A finance.credit_note_policy rule of
// the company's own is asked about every customer's credit note; without one,
// the note keeps to the window of Settings > Sales & CRM.
//
// What the rule does not allow is refused to everybody. What it wants approved
// a supervisor or above issues, and what it approves by itself anybody does:
// both also for an invoice older than that window. A note it only allows keeps
// to the window.
//
// A supplier's credit note is put to the rule when it is issued, and only by a
// rule that names suppliers: the others were written about customers, and the
// supplier decides what it credits.
func (s *DefaultService) checkCreditNote(ctx context.Context, companyID string, note map[string]any, kind invoicekind.Kind, issuing bool) error {
	// What is decided is found with the invoice that is credited, or with the
	// note when it names none.
	ctx = runner.ForRecord(ctx, "Invoice", strings.TrimSpace(cmp.Or(conv.AsString(note["credited_invoice_id"]), conv.AsString(note["id"]))))
	supplier := kind == invoicekind.PurchaseCredit
	asked := kind.IsCredit() && ownRule(ctx, financeCreditNotePolicyLogicKey)
	if supplier {
		asked = asked && issuing && ruleSays(ctx, financeCreditNotePolicyLogicKey, "vendor")
	}
	now := s.deps.Now(ctx)
	if asked {
		q, err := s.creditNoteQuestion(ctx, companyID, note, supplier, now)
		if err != nil {
			return err
		}
		policy := evaluateCreditNotePolicy(ctx, q)
		reason := ruleWords(policy.reason)
		switch {
		case !policy.allowed:
			return logicinvoke.Refused(ctx, financeCreditNotePolicyLogicKey, creditNoteNotAllowed(reason))
		case policy.requiresApproval:
			if !issuing || callerIsSupervisor(ctx) {
				return nil
			}
			return logicinvoke.Refused(ctx, financeCreditNotePolicyLogicKey, apperr.Validation(
				"This credit note needs a supervisor: "+cmp.Or(reason, "your credit note rule wants it approved")+
					". Ask a supervisor to issue it, or save it as a draft for one to issue"))
		case policy.autoApprove:
			return nil
		}
	}
	if kind != invoicekind.SalesCredit {
		return nil
	}
	return s.checkCreditNoteWindow(ctx, companyID, note, now)
}

func creditNoteNotAllowed(reason string) error {
	msg := "credit note is not allowed under company credit-note policy"
	if reason != "" {
		msg += " (" + reason + ")"
	}
	return apperr.Validation(msg)
}

func (s *DefaultService) creditNoteQuestion(ctx context.Context, companyID string, note map[string]any, supplier bool, now time.Time) (creditNoteQuestion, error) {
	q := creditNoteQuestion{
		partyType: "customer", amount: conv.ToFloat64(note["total"]),
		// A credit note keeps the reason it was given for as its notes.
		reason: cmp.Or(strings.TrimSpace(conv.AsString(note["reason"])), conv.AsString(note["notes"])),
	}
	if supplier {
		q.partyType = "vendor"
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(note["tenant_id"]), companyID)
	if err != nil {
		return q, err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return q, err
	}
	q.currency = documentCurrency(note, base)
	if amount, err := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID, q.currency, q.amount,
		conv.ToFloat64(note["exchange_rate"]), "The credit note"); err == nil {
		q.baseAmount = &amount
	} else if !apperr.IsBadRequest(err) {
		return q, err
	}
	invoiceDay, today, err := s.creditedInvoiceDay(ctx, companyID, note, now)
	if err != nil || invoiceDay.IsZero() {
		return q, err
	}
	q.namesInvoice, q.daysOld = true, daysBetween(invoiceDay, today)
	return q, nil
}

// creditedInvoiceDay is the day of the invoice a credit note names, and today,
// both as the company's calendar has them. The day is zero when the note names
// no invoice, or one without a date.
func (s *DefaultService) creditedInvoiceDay(ctx context.Context, companyID string, note map[string]any, now time.Time) (invoiceDay, today time.Time, err error) {
	invoiceID := strings.TrimSpace(conv.AsString(note["credited_invoice_id"]))
	if invoiceID == "" {
		return invoiceDay, today, nil
	}
	invoice, err := s.Repo().Get(ctx, "Invoice", invoiceID)
	if err != nil || invoice == nil {
		// guardCreditedInvoice reports a missing invoice.
		if apperr.IsNotFound(err) {
			err = nil
		}
		return invoiceDay, today, err
	}
	dated := parseJournalDate(invoice["invoice_date"])
	if dated.IsZero() {
		return invoiceDay, today, nil
	}
	return s.accountingDay(ctx, companyID, dated, true), localAccountingDay(now, s.companyLocation(ctx, companyID)), nil
}

func daysBetween(from, to time.Time) int { return max(0, int(to.Sub(from).Hours()/24)) }

// checkCreditNoteWindow refuses a credit note for an invoice dated more than
// the company's credit note window ago.
func (s *DefaultService) checkCreditNoteWindow(ctx context.Context, companyID string, data map[string]any, now time.Time) error {
	if strings.TrimSpace(conv.AsString(data["credited_invoice_id"])) == "" {
		return nil
	}
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil || settings.CreditNoteWindowDays <= 0 {
		return err
	}
	invoiceDay, today, err := s.creditedInvoiceDay(ctx, companyID, data, now)
	if err != nil || invoiceDay.IsZero() {
		return err
	}
	if !ownRule(ctx, financeCreditNotePolicyLogicKey) {
		policy := evaluateCreditNotePolicy(ctx, creditNoteQuestion{
			partyType: "customer", amount: conv.ToFloat64(data["total"]), currency: conv.AsString(data["currency"]),
			namesInvoice: true, daysOld: daysBetween(invoiceDay, today), reason: conv.AsString(data["reason"]),
		})
		if policy.usedLogic && !policy.allowed {
			return creditNoteNotAllowed(strings.ReplaceAll(policy.reason, "_", " "))
		}
	}
	if invoiceDay.Before(today.AddDate(0, 0, -settings.CreditNoteWindowDays)) {
		return apperr.Validation(fmt.Sprintf(
			"this invoice is more than %d days old; the company takes credit notes within %d days of the invoice (Settings, Sales & CRM)",
			settings.CreditNoteWindowDays, settings.CreditNoteWindowDays))
	}
	return nil
}
