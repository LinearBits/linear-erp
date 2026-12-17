package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubRmaPolicyRunner struct {
	out    map[string]any
	inputs []map[string]any
}

func (s *stubRmaPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != rmaEligibilityPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubRmaPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubRmaPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateRmaEligibility(t *testing.T) {
	exec := &stubRmaPolicyRunner{out: map[string]any{"allowed": false, "reason": "outside_return_window"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	if _, err := evaluateRmaEligibility(context.Background(), map[string]any{"days_since_purchase": 120.0}, 1); err == nil || !strings.Contains(err.Error(), "outside return window") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "restocking_fee_pct": 10.0, "auto_approve": true, "resolution": "refund"}
	res, err := evaluateRmaEligibility(context.Background(), map[string]any{"days_since_purchase": 10.0}, 2)
	if err != nil || !res.usedLogic || res.restockingFeePct != 10 || !res.autoApprove || res.resolution != "refund" {
		t.Fatalf("got res=%+v err=%v", res, err)
	}

	// End-to-end SubmitRmaRequest: counts all RMA items, sets approved_at on auto-approve, and records restocking/resolution in raw_payload.
	exec.inputs = nil
	deps, repo := depstest.Stored(t, "RmaRequest", map[string]any{"id": "rma-1", "reason": "Defective", "status": "draft", "days_since_purchase": 10.0})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{"id": "i1", "rma_request_id": "rma-1", "product_id": "p1", "quantity": 1})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{"id": "i2", "rma_request_id": "rma-1", "product_id": "p2", "quantity": 1})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), "submitRmaRequest", json.RawMessage(`{"id":"rma-1"}`))
	if err != nil {
		t.Fatalf("submitRmaRequest: %v", err)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["item_count"] != 2.0 {
		t.Fatalf("expected item_count=2.0, got inputs=%+v", exec.inputs)
	}
	stored := out.(map[string]any)
	if stored["status"] != "approved" || stored["approved_at"] == nil || stored["approved_by_id"] != "policy:"+rmaEligibilityPolicyLogicKey {
		t.Fatalf("expected auto-approved RMA with approved_at, got %#v", stored)
	}
	raw, _ := stored["raw_payload"].(map[string]any)
	pol, _ := raw["eligibility_policy"].(map[string]any)
	if pol["restocking_fee_pct"] != 10.0 || pol["resolution"] != "refund" {
		t.Fatalf("expected eligibility_policy recorded in raw_payload, got %#v", stored["raw_payload"])
	}
}
