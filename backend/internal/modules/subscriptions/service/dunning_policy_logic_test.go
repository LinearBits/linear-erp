package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubDunningRunner struct {
	out    map[string]any
	source string
}

func (s *stubDunningRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != subscriptionsDunningPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": s.source, "revision": 1}}, nil
}
func (*stubDunningRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubDunningRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateSubscriptionDunningPolicy(t *testing.T) {
	exec := &stubDunningRunner{out: map[string]any{"action": "cancel", "grace_days": 0.0}, source: "company"}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	got := evaluateSubscriptionDunningPolicy(context.Background(), 3, 35, 0, 99, "monthly")
	if !got.usedLogic || got.action != "cancel" || !got.hasGrace || got.graceDays != 0 || got.resumeWhenPaid {
		t.Fatalf("unexpected dunning result: %+v", got)
	}
	exec.out["resume_when_paid"] = true
	if got := evaluateSubscriptionDunningPolicy(context.Background(), 3, 35, 0, 99, "monthly"); !got.resumeWhenPaid {
		t.Fatalf("the rule starts it again once paid, and the result is %+v", got)
	}
	// The platform's table is an example: nobody is cancelled by it.
	exec.source = "platform"
	if got := evaluateSubscriptionDunningPolicy(context.Background(), 3, 35, 0, 99, "monthly"); got.usedLogic {
		t.Fatalf("the platform's example decided: %+v", got)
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

// A rule of the company's own says how long the subscription stays active; the
// company's setting counts only where it names no days for a retry.
func TestDunningGraceEnds(t *testing.T) {
	due := day("2026-12-01")
	for name, tc := range map[string]struct {
		answer  dunningPolicyResult
		want    string
		limited bool
	}{
		"days named":                  {dunningPolicyResult{usedLogic: true, action: dunningGrace, graceDays: 10, hasGrace: true}, "2026-12-11", true},
		"days named for a suspend":    {dunningPolicyResult{usedLogic: true, action: dunningSuspend, graceDays: 3, hasGrace: true}, "2026-12-04", true},
		"a grace without days":        {dunningPolicyResult{usedLogic: true, action: dunningGrace}, "", false},
		"a suspend without days":      {dunningPolicyResult{usedLogic: true, action: dunningSuspend}, "2026-12-01", true},
		"a cancel without days":       {dunningPolicyResult{usedLogic: true, action: dunningCancel}, "2026-12-01", true},
		"a retry without days":        {dunningPolicyResult{usedLogic: true, action: dunningRetry}, "2026-12-09", true},
		"a rule that answers nothing": {dunningPolicyResult{}, "2026-12-09", true},
	} {
		got, limited := tc.answer.graceEnds(due, 7)
		if limited != tc.limited || (limited && got.Format("2006-01-02") != tc.want) {
			t.Errorf("%s: the grace ends %s (%v), want %s (%v)", name, got.Format("2006-01-02"), limited, tc.want, tc.limited)
		}
	}
}
