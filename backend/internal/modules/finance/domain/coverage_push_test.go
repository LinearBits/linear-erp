package domain

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubFinanceDomainLogicExecutor struct {
	key    string
	result *runner.Result
	input  map[string]any
}

func (s *stubFinanceDomainLogicExecutor) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if s.key != "" && key != s.key {
		return &runner.Result{}, nil
	}
	s.input = input
	if s.result != nil {
		return s.result, nil
	}
	return &runner.Result{}, nil
}

func (s *stubFinanceDomainLogicExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubFinanceDomainLogicExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

// The rule answers a Net period in days; the invoice stores it as its terms
// code and falls due by it (setInvoiceDates).
func TestPaymentTermsFromLogic_AnswersATermsCode(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	for days, want := range map[float64]string{15: "net_15", 30: "net_30", 0: "immediate"} {
		runner.Register(&stubFinanceDomainLogicExecutor{
			key: PaymentTermsLogicKey,
			result: &runner.Result{
				Output: map[string]any{"due_days": days, "payment_terms_label": "Net"},
				Trace:  map[string]any{"source": "platform"},
			},
		})
		terms, ok := PaymentTermsFromLogic(ctx, TermsQuestion{CustomerID: "c1", Total: 250})
		runner.Register(nil)
		if !ok || terms != (RuledTerms{Terms: want, Days: int(days)}) {
			t.Fatalf("due_days %v: terms=%+v ok=%v, want %q", days, terms, ok, want)
		}
	}
}

// The rule is told who buys and in which currency, and the label a rule of the
// company's own gives its period is what the invoice says.
func TestPaymentTermsFromLogic_CompanyLabel(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	for _, tc := range []struct {
		days        float64
		label, want string
	}{
		{14, "Two weeks", "Two weeks"},
		{15, " Net 15 ", "net_15"},
		{15, "", "net_15"},
		{0, "Due on receipt", "immediate"},
		{0, "Before delivery", "Before delivery"},
	} {
		exec := &stubFinanceDomainLogicExecutor{key: PaymentTermsLogicKey, result: &runner.Result{
			Output: map[string]any{"due_days": tc.days, "payment_terms_label": tc.label},
			Trace:  map[string]any{"source": "company", "revision": 2},
		}}
		runner.Register(exec)
		terms, ok := PaymentTermsFromLogic(ctx, TermsQuestion{CustomerID: "c1", CustomerTier: " Gold", Currency: "eur", Total: 250})
		runner.Register(nil)
		if !ok || terms != (RuledTerms{Terms: tc.want, Days: int(tc.days)}) {
			t.Fatalf("%v days as %q: terms=%+v ok=%v, want %q", tc.days, tc.label, terms, ok, tc.want)
		}
		if exec.input["customer_tier"] != "gold" || exec.input["currency"] != "EUR" || exec.input["invoice_total"] != 250.0 {
			t.Fatalf("asked with %+v", exec.input)
		}
	}
}

// A rule that cannot answer (not published, failed, no period) gives nothing:
// the caller applies the settings precedence.
func TestPaymentTermsFromLogic_NoAnswerWithoutAPeriod(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	for name, result := range map[string]*runner.Result{
		"no period": {Output: map[string]any{"payment_terms_label": "Net 15"}},
		"too long":  {Output: map[string]any{"due_days": 4000.0}},
		"failed":    {Error: "boom"},
	} {
		runner.Register(&stubFinanceDomainLogicExecutor{key: PaymentTermsLogicKey, result: result})
		terms, ok := PaymentTermsFromLogic(ctx, TermsQuestion{CustomerID: "c1", Total: 250})
		runner.Register(nil)
		if ok || terms != (RuledTerms{}) {
			t.Fatalf("%s: terms=%+v ok=%v, want no answer", name, terms, ok)
		}
	}
	if _, ok := PaymentTermsFromLogic(ctx, TermsQuestion{CustomerID: "c1", Total: 250}); ok {
		t.Fatal("without an engine the rule must not answer")
	}
}
