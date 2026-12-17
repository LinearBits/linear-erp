package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubAdjPolicyRunner struct {
	out    map[string]any
	fn     func(map[string]any) map[string]any
	inputs []map[string]any
}

func (s *stubAdjPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != inventoryAdjustmentPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	out := s.out
	if s.fn != nil {
		out = s.fn(input)
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubAdjPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubAdjPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateStockAdjustmentPolicy(t *testing.T) {
	exec := &stubAdjPolicyRunner{out: map[string]any{"allowed": false, "reason": "write_off_blocked"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluateStockAdjustmentPolicy(context.Background(), 50, 1000, "write_off", "clerk", 10); err == nil || !strings.Contains(err.Error(), "write off blocked") {
		t.Fatalf("expected refusal error, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "requires_approval": true, "max_qty": 5.0}
	ctx, decisions := logicinvoke.WithDecisions(context.Background())
	out, err := evaluateStockAdjustmentPolicy(ctx, 12, 240, "shrinkage", "clerk", 10)
	if err != nil {
		t.Fatal(err)
	}
	if !out.usedLogic || !out.requiresApproval || out.maxQty != 5 {
		t.Fatalf("unexpected outcome: %+v", out)
	}
	if list := decisions.List(); len(list) != 1 || list[0].Outcome != "manager_required" {
		t.Fatalf("unexpected recorded decisions: %+v", list)
	}
}

func TestAdjustStock_UsesProductCostForPolicyValueAtCost(t *testing.T) {
	exec := &stubAdjPolicyRunner{fn: func(in map[string]any) map[string]any {
		val, _ := in["value_at_cost"].(float64)
		return map[string]any{
			"allowed":           true,
			"requires_approval": val >= 10,
			"max_qty":           50.0,
		}
	}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 50}})
	out, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID:             "adj-cost-1",
		ProductID:      "p1",
		WarehouseID:    "w1",
		AdjustmentType: "write_off",
		Quantity:       4, // 4 * 2.5 = 10.0 value_at_cost
		Reason:         "damaged",
	})
	if err != nil {
		t.Fatalf("AdjustStock: %v", err)
	}
	if out.Status != stockAdjustmentPendingApproval {
		t.Fatalf("status = %v, want %v (value_at_cost=10 should require approval)", out.Status, stockAdjustmentPendingApproval)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["value_at_cost"] != 10.0 {
		t.Fatalf("policy inputs = %+v, want value_at_cost=10.0", exec.inputs)
	}
	row, err := repo.Get(adjustmentCtx("u1"), "StockAdjustment", "adj-cost-1")
	if err != nil {
		t.Fatal(err)
	}
	if dec := logicinvoke.DecisionsFromPayload(row["raw_payload"]); len(dec) != 1 || dec[0].Key != inventoryAdjustmentPolicyLogicKey {
		t.Fatalf("raw_payload decisions = %+v", dec)
	}
}

func TestStockCount_EnforcesAdjustmentPolicy(t *testing.T) {
	exec := &stubAdjPolicyRunner{out: map[string]any{"allowed": false, "reason": "variance_blocked"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 50}})
	ctx := adjustmentCtx("u1")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := map[string]any{
		"id": "sc-policy-1", "tenant_id": "t1", "company_id": "c1",
		"warehouse_id": "w1", "count_number": "SC-1", "status": "completed",
	}
	repo.Seed("StockCount", sc)
	repo.Seed("StockCountItem", map[string]any{
		"id": "sci-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-policy-1",
		"product_id": "p1", "expected_quantity": 50.0, "counted_quantity": 40.0, "variance": -10.0,
	})

	if err := svc.submitStockCount(ctx, resolved, sc); err == nil || !strings.Contains(err.Error(), "variance blocked") {
		t.Fatalf("expected policy refusal on submitStockCount, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "max_qty": 5.0}
	exec.inputs = nil
	if err := svc.submitStockCount(ctx, resolved, sc); err != nil {
		t.Fatalf("submitStockCount: %v", err)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["quantity_delta"] != 10.0 || exec.inputs[0]["value_at_cost"] != 25.0 || exec.inputs[0]["reason"] != "stock_count" {
		t.Fatalf("count policy inputs = %+v, want qty=10 value=25 reason=stock_count", exec.inputs)
	}
	scRow, err := repo.Get(ctx, "StockCount", "sc-policy-1")
	if err != nil {
		t.Fatal(err)
	}
	if dec := logicinvoke.DecisionsFromPayload(scRow["raw_payload"]); len(dec) != 1 || dec[0].Key != inventoryAdjustmentPolicyLogicKey {
		t.Fatalf("StockCount raw_payload decisions = %+v", dec)
	}

	// Direct ApproveStockCount must enforce policy max_qty=5 (even though role limit is 50).
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"}); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("ApproveStockCount with max_qty=5: err = %v, want forbidden", err)
	}

	// Direct ApproveStockCount by a bounded role must also enforce policy requires_approval.
	exec.out = map[string]any{"allowed": true, "requires_approval": true, "max_qty": 50.0}
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"}); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("ApproveStockCount with bounded requires_approval: err = %v, want forbidden", err)
	}

	exec.out = map[string]any{"allowed": true, "max_qty": 20.0}
	approved, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"})
	if err != nil {
		t.Fatalf("ApproveStockCount with max_qty=20: %v", err)
	}
	if approved.Status != "approved" {
		t.Fatalf("status = %v, want approved", approved.Status)
	}
}
