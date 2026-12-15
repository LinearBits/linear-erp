package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func authFuncRegistry(t *testing.T) (*functions.Registry, *stubAuthServiceForFunctions) {
	t.Helper()
	svc := &stubAuthServiceForFunctions{
		users: []types.UserRecord{{ID: "u1", Email: "a@b.com"}},
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(svc))
	return reg, svc
}

func TestAuthFunctions_SendPasswordResetEmailDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u2"})
	out, err := reg.Dispatch(ctx, "sendPasswordResetEmail", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestAuthFunctions_VerifyEmployeePINDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	payload, _ := json.Marshal(map[string]any{"employee_id": "e1", "pin": "1234"})
	out, err := reg.Dispatch(ctx, "verifyEmployeePIN", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestAuthFunctions_ChangeEmployeePINByUserID(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u1", "new_pin": "5678"})
	out, err := reg.Dispatch(ctx, "changeEmployeePIN", payload)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["status"] != "ok" {
		t.Fatalf("out=%v", out)
	}
}

// The till's change-PIN dialog sends the current PIN; it has to reach the
// check, for either way of naming the employee.
func TestAuthFunctions_ChangeEmployeePIN_PassesTheCurrentPIN(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})
	for _, target := range []string{"user_id", "employee_id"} {
		payload, _ := json.Marshal(map[string]any{target: "e1", "old_pin": "1234", "new_pin": "5678"})
		if _, err := reg.Dispatch(ctx, "changeEmployeePIN", payload); err != nil {
			t.Fatalf("%s with old_pin: %v", target, err)
		}
		if want := [3]string{"e1", "1234", "5678"}; svc.lastPINChange != want {
			t.Fatalf("%s: change = %v, want %v", target, svc.lastPINChange, want)
		}
	}
}

func TestAuthFunctions_ChangeEmployeePIN_MissingNewPIN(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u1"})
	_, err := reg.Dispatch(ctx, "changeEmployeePIN", payload)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

// A cashier (no employee:edit) changes their own PIN with the current one, and
// cannot set anyone else's.
func TestAuthFunctions_ChangeEmployeePIN_SelfWithoutEmployeeEdit(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "cashier-1", Role: "cashier"})
	payload, _ := json.Marshal(map[string]any{"self": true, "old_pin": "1357", "new_pin": "2468"})
	if _, err := reg.Dispatch(ctx, "changeEmployeePIN", payload); err != nil {
		t.Fatalf("self change: %v", err)
	}
	if want := [3]string{"self", "1357", "2468"}; svc.lastPINChange != want {
		t.Fatalf("change = %v, want %v", svc.lastPINChange, want)
	}
	other, _ := json.Marshal(map[string]any{"user_id": "u1", "new_pin": "2468"})
	if _, err := reg.Dispatch(ctx, "changeEmployeePIN", other); err == nil {
		t.Fatal("a cashier set another employee's PIN")
	}
}
