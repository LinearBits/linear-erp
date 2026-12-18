package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubTaxRateRunner struct{ out map[string]any }

func (s *stubTaxRateRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubTaxRateRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubTaxRateRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateTaxDetermineRate(t *testing.T) {
	runner.Register(&stubTaxRateRunner{out: map[string]any{
		"apply_zero_tax":    true,
		"taxable_shipping":  false,
		"rate_override_pct": 0.0,
		"reason":            "customer_tax_exempt",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := EvaluateTaxDetermineRate(context.Background(), "US", "CA", "web", "standard", true, false)
	if !got.UsedLogic || !got.ApplyZeroTax || got.TaxableShipping || got.Reason != "customer_tax_exempt" {
		t.Fatalf("unexpected policy result: %+v", got)
	}
}
