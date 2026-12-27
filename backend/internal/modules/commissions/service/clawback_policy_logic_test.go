package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// stubClawbackRunner answers every rule with out, as the company's own unless
// source says otherwise, and keeps what it was asked.
type stubClawbackRunner struct {
	out    map[string]any
	source string
	asked  []map[string]any
}

func (s *stubClawbackRunner) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	s.asked = append(s.asked, input)
	source := s.source
	if source == "" {
		source = "company"
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": source, "revision": 3}}, nil
}
func (*stubClawbackRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubClawbackRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func answerClawbacks(t *testing.T, allowed bool, pct float64, reason string) *stubClawbackRunner {
	t.Helper()
	stub := &stubClawbackRunner{out: map[string]any{"clawback_allowed": allowed, "clawback_pct": pct, "reason": reason}}
	runner.Register(stub)
	t.Cleanup(func() { runner.Register(nil) })
	return stub
}

func TestEvaluateCommissionClawbackPolicy(t *testing.T) {
	stub := answerClawbacks(t, true, 50, "partial_paid_clawback")
	got := evaluateCommissionClawbackPolicy(context.Background(), clawbackCase{
		cause: clawbackCauseReturn, reason: "Changed mind", days: 45, paid: true, amount: 20, value: 400,
	})
	if !got.usedLogic || !got.allowed || got.pct != 50 || got.reason != "partial_paid_clawback" {
		t.Fatalf("unexpected clawback result: %+v", got)
	}
	want := map[string]any{
		"cause": "return", "return_reason": "change_of_mind", "days_since_sale": 45.0,
		"already_paid": true, "return_amount": 20.0, "returned_value": 400.0,
	}
	for field, value := range want {
		if stub.asked[0][field] != value {
			t.Errorf("%s = %v, want %v", field, stub.asked[0][field], value)
		}
	}
}

func runnerOff(t *testing.T) {
	t.Helper()
	runner.Register(nil)
}
