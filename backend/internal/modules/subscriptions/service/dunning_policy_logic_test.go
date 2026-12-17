package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubDunningRunner struct{ out map[string]any }

func (s *stubDunningRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != subscriptionsDunningPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubDunningRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubDunningRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateSubscriptionDunningPolicy(t *testing.T) {
	exec := &stubDunningRunner{out: map[string]any{"action": "cancel", "grace_days": 0.0}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	got := evaluateSubscriptionDunningPolicy(context.Background(), 3, 35, 99, "monthly")
	if !got.usedLogic || got.action != "cancel" || !got.hasGrace || got.graceDays != 0 {
		t.Fatalf("unexpected dunning result: %+v", got)
	}

	// Within configured grace_days, suspend/cancel must keep plan in past_due rather than pausing early.
	inGrace := renewalPlan{Status: subscriptionStatusOver}
	applyDunningPolicyToPlan(&inGrace, dunningPolicyResult{usedLogic: true, action: "suspend", graceDays: 7, hasGrace: true}, 3)
	if inGrace.Status != subscriptionStatusOver {
		t.Fatalf("expected plan to stay %q within grace window, got %q", subscriptionStatusOver, inGrace.Status)
	}

	// Once overdue days reach grace_days, suspend transitions to paused.
	pastGrace := renewalPlan{Status: subscriptionStatusOver}
	applyDunningPolicyToPlan(&pastGrace, dunningPolicyResult{usedLogic: true, action: "suspend", graceDays: 7, hasGrace: true}, 7)
	if pastGrace.Status != "paused" {
		t.Fatalf("expected plan to pause once grace window elapsed, got %q", pastGrace.Status)
	}
}
