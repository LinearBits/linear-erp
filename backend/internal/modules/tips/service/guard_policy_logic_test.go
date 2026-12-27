package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubTipGuardRunner struct {
	out map[string]any
	// source is who wrote the rule: the company unless a test says otherwise.
	source string
	asked  []map[string]any
}

func (s *stubTipGuardRunner) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	s.asked = append(s.asked, input)
	source := s.source
	if source == "" {
		source = "company"
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": source}}, nil
}
func (*stubTipGuardRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubTipGuardRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateTipGuardPolicy(t *testing.T) {
	runner.Register(&stubTipGuardRunner{out: map[string]any{
		"allowed":           false,
		"requires_approval": true,
		"max_tip_pct":       100.0,
		"reason":            "tip_exceeds_order_total",
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := EvaluateTipGuardPolicy(context.Background(), "checkout", 150, 100, 0)
	if !got.usedLogic || got.allowed || !got.requiresApproval || got.reason != "tip_exceeds_order_total" {
		t.Fatalf("unexpected tip guard result: %+v", got)
	}
}
