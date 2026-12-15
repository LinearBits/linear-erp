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
}

func (s *stubFinanceDomainLogicExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if s.key != "" && key != s.key {
		return &runner.Result{}, nil
	}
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
			key: financePaymentTermsLogicKey,
			result: &runner.Result{
				Output: map[string]any{"due_days": days, "payment_terms_label": "Net"},
				Trace:  map[string]any{"source": "platform"},
			},
		})
		terms, ok := PaymentTermsFromLogic(ctx, "c1", 250)
		runner.Register(nil)
		if !ok || terms != want {
			t.Fatalf("due_days %v: terms=%q ok=%v, want %q", days, terms, ok, want)
		}
	}
}

// A rule that cannot answer (not published, failed, no period) gives nothing:
// the caller applies the settings precedence.
func TestPaymentTermsFromLogic_NoAnswerWithoutAPeriod(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	for name, result := range map[string]*runner.Result{
		"no period": {Output: map[string]any{"payment_terms_label": "Net 15"}},
		"failed":    {Error: "boom"},
	} {
		runner.Register(&stubFinanceDomainLogicExecutor{key: financePaymentTermsLogicKey, result: result})
		terms, ok := PaymentTermsFromLogic(ctx, "c1", 250)
		runner.Register(nil)
		if ok || terms != "" {
			t.Fatalf("%s: terms=%q ok=%v, want no answer", name, terms, ok)
		}
	}
	if _, ok := PaymentTermsFromLogic(ctx, "c1", 250); ok {
		t.Fatal("without an engine the rule must not answer")
	}
}
