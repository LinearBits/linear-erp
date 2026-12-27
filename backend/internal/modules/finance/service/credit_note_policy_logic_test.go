package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type stubCreditNoteRunner struct{ out map[string]any }

func (s *stubCreditNoteRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubCreditNoteRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubCreditNoteRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateCreditNotePolicy(t *testing.T) {
	runner.Register(&stubCreditNoteRunner{out: map[string]any{
		"allowed":           false,
		"requires_approval": true,
		"auto_approve":      false,
		"reason":            "past_credit_window",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := evaluateCreditNotePolicy(context.Background(), creditNoteQuestion{partyType: "customer", amount: 500, namesInvoice: true, daysOld: 200, reason: "return"})
	if !got.usedLogic || got.allowed || !got.requiresApproval || got.autoApprove || got.reason != "past_credit_window" {
		t.Fatalf("unexpected credit note result: %+v", got)
	}
}

// refusedByRule reports whether err is a refusal that says words and leads to
// the company's own rule under key.
func refusedByRule(err error, key, words string) bool {
	var refusal *apperr.AppError
	if !apperr.IsBadRequest(err) || !errors.As(err, &refusal) || !strings.Contains(err.Error(), words) {
		return false
	}
	details, _ := refusal.Details.(map[string]any)
	return details["rule"] == key
}

// A finance.credit_note_policy rule of the company's own is asked about every
// customer's credit note. It can refuse one, leave it to a supervisor, or let
// anybody issue one that Settings hold too late.
func TestCreditNoteFollowsTheCompanysRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)}
	repo := svc.Repo()
	svc.financeRepo = &stubFinanceRepo{entityRepo: repo}
	if _, err := repo.Create(ctx, "Invoice", map[string]any{"id": "inv-old", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-08-01"}); err != nil {
		t.Fatal(err)
	}
	clerk, supervisor := invoiceStaff(ctx, "accountant"), invoiceStaff(ctx, "supervisor")
	const key = financeCreditNotePolicyLogicKey
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		key: func(in map[string]any) map[string]any {
			switch in["reason"] {
			case "goodwill":
				return map[string]any{"allowed": false, "requires_approval": true, "auto_approve": true, "reason": "no_goodwill_credits."}
			case "large":
				return map[string]any{"allowed": true, "requires_approval": true, "auto_approve": true, "reason": "Over 100 needs a second look"}
			case "plain":
				return map[string]any{"allowed": true, "requires_approval": true}
			case "damaged":
				return map[string]any{"allowed": true, "requires_approval": false, "auto_approve": true}
			}
			return map[string]any{"allowed": true, "requires_approval": false, "auto_approve": false}
		},
	})
	note := func(reason, invoice string) map[string]any {
		return map[string]any{"credited_invoice_id": invoice, "invoice_type": "credit_note", "total": 5.0, "notes": reason}
	}
	check := func(ctx context.Context, doc map[string]any, issuing bool) error {
		return svc.checkCreditNote(ctx, "company-1", doc, invoicekind.SalesCredit, issuing)
	}

	// Without a window in Settings, and for a note that names no invoice.
	for _, tc := range []struct {
		reason  string
		who     context.Context
		issuing bool
		refusal string
	}{
		{"Goodwill", supervisor, true, "credit note is not allowed under company credit-note policy (no goodwill credits)"},
		{"Goodwill", clerk, false, "credit note is not allowed under company credit-note policy (no goodwill credits)"},
		{"Large", clerk, true, "This credit note needs a supervisor: Over 100 needs a second look. Ask a supervisor to issue it, or save it as a draft for one to issue"},
		{"Large", ctx, true, "This credit note needs a supervisor"},
		{"Large", clerk, false, ""},
		{"Large", supervisor, true, ""},
		{"Plain", clerk, true, "This credit note needs a supervisor: your credit note rule wants it approved. Ask"},
		{"Damaged", clerk, true, ""},
		{"Other", clerk, true, ""},
	} {
		for _, invoice := range []string{"inv-old", ""} {
			err := check(tc.who, note(tc.reason, invoice), tc.issuing)
			if ok := err == nil; tc.refusal == "" && !ok || tc.refusal != "" && !refusedByRule(err, key, tc.refusal) {
				t.Errorf("%s, issuing %v, invoice %q: err = %v, want %q", tc.reason, tc.issuing, invoice, err, tc.refusal)
			}
		}
	}
	want := map[string]any{
		"party_type": "customer", "credit_amount": 5.0, "currency": "USD", "base_amount": 5.0, "names_invoice": true,
		"days_since_invoice": 70.0, "requester_role": "supervisor", "reason": "goodwill",
	}
	if in := rules.asked[key][0]; !reflect.DeepEqual(in, want) {
		t.Errorf("asked with %+v, want %+v", in, want)
	}
	if in := rules.asked[key][1]; in["names_invoice"] != false || in["days_since_invoice"] != 0.0 {
		t.Errorf("a note without an invoice: %+v", in)
	}

	// The window in Settings holds only for what the rule leaves to it.
	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"id": "w", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "credit_note_window_days", "setting_value": `30`}); err != nil {
		t.Fatal(err)
	}
	if err := check(clerk, note("Damaged", "inv-old"), true); err != nil {
		t.Errorf("approved by the rule, past the window: %v", err)
	}
	if err := check(supervisor, note("Large", "inv-old"), true); err != nil {
		t.Errorf("approved by a supervisor, past the window: %v", err)
	}
	if err := check(supervisor, note("Other", "inv-old"), true); err == nil || !strings.Contains(err.Error(), "within 30 days") {
		t.Errorf("left to Settings, past the window: %v", err)
	}
	asked := len(rules.asked[key])
	if err := check(clerk, note("Other", ""), true); err != nil || len(rules.asked[key]) != asked+1 {
		t.Errorf("asked %d times about one note: %v", len(rules.asked[key])-asked, err)
	}
}

// A foreign credit note's amount in the company's currency goes along, unless
// nobody knows its exchange rate yet.
func TestCreditNoteRuleIsToldTheAmountInTheCompanysCurrency(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	svc.financeRepo = &stubFinanceRepo{entityRepo: svc.Repo()}
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		financeCreditNotePolicyLogicKey: func(map[string]any) map[string]any { return map[string]any{"allowed": true} },
	})
	note := map[string]any{"invoice_type": "credit_note", "total": 5.0, "currency": "eur"}
	check := func() map[string]any {
		t.Helper()
		if err := svc.checkCreditNote(ctx, "company-1", note, invoicekind.SalesCredit, false); err != nil {
			t.Fatal(err)
		}
		asked := rules.asked[financeCreditNotePolicyLogicKey]
		return asked[len(asked)-1]
	}
	if in := check(); in["base_amount"] != nil || in["credit_amount"] != 5.0 || in["currency"] != "EUR" {
		t.Errorf("without a rate: %+v", in)
	}
	note["exchange_rate"] = 1.2
	if in := check(); in["base_amount"] != 6.0 || in["credit_amount"] != 5.0 {
		t.Errorf("with a rate: %+v", in)
	}
}

// A supplier's credit note is put to a rule that names suppliers, once it is
// issued.
func TestSupplierCreditNoteAsksARuleThatNamesSuppliers(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	clerk := invoiceStaff(ctx, "accountant")
	answer := map[string]func(map[string]any) map[string]any{
		financeCreditNotePolicyLogicKey: func(in map[string]any) map[string]any {
			return map[string]any{"allowed": in["party_type"] != "vendor", "requires_approval": false, "reason": "suppliers send money"}
		},
	}
	note := map[string]any{"invoice_type": "purchase_credit_note", "total": 5.0}
	check := func(issuing bool) error {
		return svc.checkCreditNote(clerk, "company-1", note, invoicekind.PurchaseCredit, issuing)
	}
	rules := useCompanyRules(t, answer, "customer")
	if err := check(true); err != nil || len(rules.asked[financeCreditNotePolicyLogicKey]) != 0 {
		t.Errorf("a rule written about customers: %v", err)
	}
	useCompanyRules(t, answer, "customer", "vendor")
	if err := check(false); err != nil {
		t.Errorf("a draft: %v", err)
	}
	if err := check(true); !refusedByRule(err, financeCreditNotePolicyLogicKey, "suppliers send money") {
		t.Errorf("issued: %v", err)
	}
}

// Without a rule of the company's own nothing changes: a note keeps to the
// window in Settings, and only one that names an invoice.
func TestCreditNoteWithoutARuleOfTheCompanys(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)}
	platform := &stubCreditNoteRunner{out: map[string]any{"allowed": true, "requires_approval": true, "auto_approve": false, "reason": "high_value_credit_note"}}
	runner.Register(platform)
	t.Cleanup(func() { runner.Register(nil) })
	if _, err := svc.Repo().Create(ctx, "Invoice", map[string]any{"id": "inv-old", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-08-01"}); err != nil {
		t.Fatal(err)
	}
	note := map[string]any{"credited_invoice_id": "inv-old", "total": 5000.0}
	clerk := invoiceStaff(ctx, "accountant")
	if err := svc.checkCreditNote(clerk, "company-1", note, invoicekind.SalesCredit, true); err != nil {
		t.Errorf("no window: %v", err)
	}
	if _, err := svc.Repo().Create(ctx, "SystemSetting", map[string]any{"id": "w", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "credit_note_window_days", "setting_value": `30`}); err != nil {
		t.Fatal(err)
	}
	if err := svc.checkCreditNote(invoiceStaff(ctx, "supervisor"), "company-1", note, invoicekind.SalesCredit, true); err == nil || !strings.Contains(err.Error(), "within 30 days") {
		t.Errorf("past the window: %v", err)
	}
	platform.out = map[string]any{"allowed": false, "reason": "past_credit_window"}
	if err := svc.checkCreditNote(clerk, "company-1", note, invoicekind.SalesCredit, true); err == nil ||
		!strings.Contains(err.Error(), "credit note is not allowed under company credit-note policy (past credit window)") {
		t.Errorf("the platform's example: %v", err)
	}
}

// A credit note that needs a supervisor is saved as a draft by the others, for
// one to issue, and names the rule.
func TestCreditNoteDraftIsIssuedByASupervisor(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		financeCreditNotePolicyLogicKey: func(map[string]any) map[string]any {
			return map[string]any{"allowed": true, "requires_approval": true, "reason": "checked by a second person"}
		},
	})
	if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{"id": "customer-1", "tenant_id": "tenant-1", "company_id": "company-1"}); err != nil {
		t.Fatal(err)
	}
	clerk, supervisor := invoiceStaff(ctx, "accountant"), invoiceStaff(ctx, "supervisor")
	note := func(status string) map[string]any {
		return map[string]any{"invoice_type": "credit_note", "status": status, "customer_id": "customer-1",
			"items": []map[string]any{{"description": "Correction", "quantity": 1.0, "unit_price": 5.0}}}
	}
	if _, err := svc.Invoices().Create(clerk, note("sent")); !refusedByRule(err, financeCreditNotePolicyLogicKey, "needs a supervisor: checked by a second person") {
		t.Fatalf("issued by an accountant: %v", err)
	}
	draft, err := svc.Invoices().Create(clerk, note("draft"))
	if err != nil {
		t.Fatal(err)
	}
	id := draft["id"].(string)
	if _, err := svc.Repo().Update(ctx, "Invoice", id, map[string]any{"invoice_number": "CN-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Invoices().Update(clerk, id, map[string]any{"status": "sent"}); !refusedByRule(err, financeCreditNotePolicyLogicKey, "needs a supervisor") {
		t.Errorf("the draft issued by an accountant: %v", err)
	}
	if err := svc.invoiceNormalizeUpdate(supervisor, id, map[string]any{"status": "sent"}); err != nil {
		t.Fatal(err)
	}
	kept := logicinvoke.DecisionsFromPayload(draft["raw_payload"])
	if len(kept) != 1 || kept[0].Key != financeCreditNotePolicyLogicKey {
		t.Errorf("the credit note does not name the rule: %+v", kept)
	}
}
