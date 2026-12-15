package pos

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestPOSFunctions_EvaluatePosReturnPolicy(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := ctxWithPOSLogic(t, map[string]any{"allowed": true, "restocking_fee_pct": 10})
	payload, _ := json.Marshal(map[string]any{
		"sale_age_days": 5, "reason": "defective", "item_count": 1, "return_value": 50,
	})
	out, err := reg.Dispatch(ctx, "evaluatePosReturnPolicy", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["allowed"] != false || m["used_logic"] != false || m["rejection_reason"] == "" {
		t.Fatalf("out=%v", m)
	}
}

func TestPOSFunctions_EvaluatePosCheckoutValidate(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	payload, _ := json.Marshal(map[string]any{
		"item_count": 2, "cart_total": 100, "payment_method": "cash", "amount_received": 100,
	})
	out, err := reg.Dispatch(ctx, "evaluatePosCheckoutValidate", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestPOSFunctions_EvaluateOverringPolicy(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	payload, _ := json.Marshal(map[string]any{"amount": 500, "cashier_role": "cashier", "operation": "void"})
	out, err := reg.Dispatch(ctx, "evaluateOverringPolicy", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}
