package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubExpensePolicyRunner struct{ out map[string]any }

func (s *stubExpensePolicyRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != financeExpensePolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 2}}, nil
}
func (*stubExpensePolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubExpensePolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateExpensePolicy(t *testing.T) {
	exec := &stubExpensePolicyRunner{out: map[string]any{"allowed": false, "reason": "missing_receipt"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluateExpensePolicy(context.Background(), map[string]any{"currency": "USD"}, 500, "travel", "employee"); err == nil || !strings.Contains(err.Error(), "missing receipt") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "auto_approve": true, "requires_receipt": false}
	res, err := evaluateExpensePolicy(context.Background(), map[string]any{"receipt_url": "https://r"}, 25, "meals", "employee")
	if err != nil || !res.usedLogic || !res.autoApprove {
		t.Fatalf("got res=%+v err=%v", res, err)
	}
}
