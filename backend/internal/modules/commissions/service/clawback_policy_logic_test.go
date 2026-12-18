package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubClawbackRunner struct{ out map[string]any }

func (s *stubClawbackRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubClawbackRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubClawbackRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateCommissionClawbackPolicy(t *testing.T) {
	runner.Register(&stubClawbackRunner{out: map[string]any{
		"clawback_allowed": true,
		"clawback_pct":     50.0,
		"reason":           "partial_paid_clawback",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := evaluateCommissionClawbackPolicy(context.Background(), 45, true, "change_of_mind", 200)
	if !got.usedLogic || !got.allowed || got.pct != 50 || got.reason != "partial_paid_clawback" {
		t.Fatalf("unexpected clawback result: %+v", got)
	}
}
