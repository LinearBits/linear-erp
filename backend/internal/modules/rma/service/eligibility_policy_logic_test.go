package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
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

func TestSubmitRmaRequestDerivesPolicyInputsFromItems(t *testing.T) {
	exec := &stubRmaPolicyRunner{
		out: map[string]any{
			"allowed":            true,
			"restocking_fee_pct": 10.0,
			"auto_approve":       false,
			"resolution":         "refund",
			"reason":             "opened_restocking",
		},
	}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	deps, repo := depstest.Stored(t,
		"RmaRequest", map[string]any{
			"id":          "rma-opened",
			"reason":      "Wrong size ordered",
			"status":      "draft",
			"raw_payload": map[string]any{"purchase_date": now.Add(-12 * 24 * time.Hour).Format(time.RFC3339)},
		},
	)
	deps.Clock = pluginkit.FixedClock{Fixed: now}
	repo.Seed(rmatypes.EntityRmaItem,
		map[string]any{"id": "ri-1", "rma_request_id": "rma-opened", "product_id": "p1", "quantity": 1, "unit_price": 25.0, "condition": "new"},
		map[string]any{"id": "ri-2", "rma_request_id": "rma-opened", "product_id": "p2", "quantity": 2, "unit_price": 30.0, "line_total": 60.0, "condition": "opened"},
	)

	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), "submitRmaRequest", json.RawMessage(`{"id":"rma-opened"}`))
	if err != nil {
		t.Fatalf("submitRmaRequest: %v", err)
	}
	if len(exec.inputs) != 1 {
		t.Fatalf("expected 1 policy execution, got %d", len(exec.inputs))
	}
	gotIn := exec.inputs[0]
	if gotIn["item_condition"] != "opened" {
		t.Fatalf("expected item_condition=opened from items, got %v", gotIn["item_condition"])
	}
	if gotIn["total_amount"] != 85.0 {
		t.Fatalf("expected total_amount=85.0 summed from items, got %v", gotIn["total_amount"])
	}
	if gotIn["days_since_purchase"] != 12.0 {
		t.Fatalf("expected days_since_purchase=12.0 from clock+purchase_date, got %v", gotIn["days_since_purchase"])
	}
	if gotIn["reason_code"] != "" {
		t.Fatalf("expected empty reason_code for non-defective reason, got %v", gotIn["reason_code"])
	}
	stored := out.(map[string]any)
	raw, _ := stored["raw_payload"].(map[string]any)
	pol, _ := raw["eligibility_policy"].(map[string]any)
	if pol["reason"] != "opened_restocking" || pol["restocking_fee_pct"] != 10.0 {
		t.Fatalf("expected eligibility_policy with reason recorded, got %#v", pol)
	}

	// Defective item condition and reason derive reason_code="defective" when omitted.
	exec.inputs = nil
	repo.Seed("RmaRequest", map[string]any{
		"id":     "rma-defective",
		"reason": "Hardware arrived defective",
		"status": "draft",
	})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{
		"id": "ri-3", "rma_request_id": "rma-defective", "product_id": "p3", "quantity": 1, "unit_price": 50.0, "condition": "defective",
	})
	if _, err := reg.Dispatch(context.Background(), "submitRmaRequest", json.RawMessage(`{"id":"rma-defective"}`)); err != nil {
		t.Fatalf("submitRmaRequest defective: %v", err)
	}
	if exec.inputs[0]["reason_code"] != "defective" {
		t.Fatalf("expected reason_code=defective, got %v", exec.inputs[0]["reason_code"])
	}
}
