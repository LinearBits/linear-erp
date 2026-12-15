package pos

import (
	"encoding/json"
	"testing"
)

func TestPOSFunctions_GetProductVariantsFromRegistry(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload, _ := json.Marshal(map[string]any{"product_id": "p1"})
	out, err := reg.Dispatch(ctx, "getProductVariants", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestPOSFunctions_GetPosUsersFromRegistry(t *testing.T) {
	reg, ctx := newPOSRegistry()
	out, err := reg.Dispatch(ctx, "getPosUsers", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestPOSFunctions_EvaluateOverringPolicyFromRegistry(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload, _ := json.Marshal(map[string]any{
		"amount": 100.0, "cashier_role": "cashier", "operation": "remove_line",
	})
	out, err := reg.Dispatch(ctx, "evaluateOverringPolicy", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestPOSFunctions_EvaluateDiscountApprovalFromRegistry(t *testing.T) {
	reg, ctx := newPOSRegistry()
	payload, _ := json.Marshal(map[string]any{
		"discount_pct": 15.0, "role": "cashier", "sale_total": 200.0,
	})
	out, err := reg.Dispatch(ctx, "evaluateDiscountApproval", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}
