package service

import (
	"cmp"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubPOPolicyRunner struct {
	out    map[string]any
	inputs []map[string]any
	// source is the tier the rule comes from, the company's own when empty.
	source string
}

func (s *stubPOPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != purchasingPOPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": cmp.Or(s.source, "company"), "revision": 1}}, nil
}
func (*stubPOPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubPOPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func usePOPolicy(t *testing.T, out map[string]any) *stubPOPolicyRunner {
	t.Helper()
	exec := &stubPOPolicyRunner{out: out}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	return exec
}

func TestEvaluatePurchaseOrderPolicy(t *testing.T) {
	exec := usePOPolicy(t, map[string]any{"allowed": false, "reason": "over_spend_cap"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "u1", Role: "inventory_manager"})
	order := map[string]any{"supplier_id": "v-1", "currency": "EUR", "total": 90000.0}
	if res := evaluatePurchaseOrderPolicy(ctx, order, 97200, 60, 3); res.refused == nil || !strings.Contains(res.refused.Error(), "over spend cap") {
		t.Fatalf("expected refusal, got %+v", res)
	}
	if want := []map[string]any{{
		"total_amount": 97200.0, "order_total": 90000.0, "contract_shortfall": 60.0, "currency": "EUR", "line_count": 3.0, "vendor_id": "v-1", "requester_role": "inventory_manager",
	}}; !reflect.DeepEqual(exec.inputs, want) {
		t.Fatalf("asked with %+v, want %+v", exec.inputs, want)
	}

	exec.out = map[string]any{"allowed": true, "auto_approve": true, "requires_rfq": false}
	if res := evaluatePurchaseOrderPolicy(ctx, order, 100, 0, 1); res.refused != nil || !res.usedLogic || !res.own || !res.autoApprove {
		t.Fatalf("got res=%+v", res)
	}
}
