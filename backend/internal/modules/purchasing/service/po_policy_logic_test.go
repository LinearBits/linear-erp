package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubPOPolicyRunner struct{ out map[string]any }

func (s *stubPOPolicyRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != purchasingPOPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubPOPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubPOPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluatePurchaseOrderPolicy(t *testing.T) {
	exec := &stubPOPolicyRunner{out: map[string]any{"allowed": false, "reason": "over_spend_cap"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluatePurchaseOrderPolicy(context.Background(), map[string]any{"total_amount": 90000.0}, 3); err == nil || !strings.Contains(err.Error(), "over spend cap") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "auto_approve": true, "requires_rfq": false}
	res, err := evaluatePurchaseOrderPolicy(context.Background(), map[string]any{"total_amount": 100.0}, 1)
	if err != nil || !res.usedLogic || !res.autoApprove {
		t.Fatalf("got res=%+v err=%v", res, err)
	}
}
