package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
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
	got := evaluateCreditNotePolicy(context.Background(), 500, 200, "return")
	if !got.usedLogic || got.allowed || !got.requiresApproval || got.autoApprove || got.reason != "past_credit_window" {
		t.Fatalf("unexpected credit note result: %+v", got)
	}
}
