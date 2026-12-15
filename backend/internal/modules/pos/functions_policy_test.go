package pos

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service/postest"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// stubPOSLogicRunner answers every logic key with result.
type stubPOSLogicRunner struct {
	result *runner.Result
}

func (s stubPOSLogicRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return s.result, nil
}
func (stubPOSLogicRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (stubPOSLogicRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

// posFunctionRegistry registers the POS functions over an empty entity mock.
func posFunctionRegistry(t *testing.T) *functions.Registry {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	deps := posTestDeps(crud.NewCRUDPort(repo))
	svc := service.NewService(deps, postest.NewRepository(repo))
	reg := functions.NewRegistry()
	service.RegisterFunctions(reg, svc, deps)
	return reg
}

// ctxWithPOSLogic installs a logic runner answering every key with output and
// returns a cashier context.
func ctxWithPOSLogic(t *testing.T, output map[string]any) context.Context {
	t.Helper()
	runner.Register(stubPOSLogicRunner{result: &runner.Result{Output: output}})
	t.Cleanup(func() { runner.Register(nil) })
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
}

func TestPOSFunctions_EvaluatePosSessionOpenPolicy(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := ctxWithPOSLogic(t, map[string]any{"allowed": false, "require_manager": true, "rejection_reason": "blocked"})
	payload, _ := json.Marshal(map[string]any{"register_id": "reg-1", "opening_float": 1000})
	out, err := reg.Dispatch(ctx, "evaluatePosSessionOpenPolicy", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["allowed"] != false || m["used_logic"] != true {
		t.Fatalf("out=%v", m)
	}
}

func TestPOSFunctions_EvaluatePosSessionClosePolicy(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := ctxWithPOSLogic(t, map[string]any{"variance_action": "block", "require_recount": true})
	payload, _ := json.Marshal(map[string]any{"session_id": "s1", "counted_cash": 900, "expected_cash": 1000})
	out, err := reg.Dispatch(ctx, "evaluatePosSessionClosePolicy", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["variance_action"] != "block" {
		t.Fatalf("out=%v", m)
	}
}

func TestPOSFunctions_EvaluateDiscountApproval(t *testing.T) {
	reg := posFunctionRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	payload, _ := json.Marshal(map[string]any{"discount_pct": 15, "role": "cashier", "sale_total": 200})
	out, err := reg.Dispatch(ctx, "evaluateDiscountApproval", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected map response")
	}
}
