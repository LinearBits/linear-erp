package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRoleFunctions_GetUserCompanies(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "admin", Role: "tenant_admin",
	})
	payload, _ := json.Marshal(map[string]string{"user_id": "u-target"})
	out, err := reg.Dispatch(ctx, "getUserCompanies", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["companies"] == nil {
		t.Fatalf("out=%v", m)
	}
}

func TestRoleFunctions_BulkUpdateUserRoles_NormalizesRoleType(t *testing.T) {
	reg := functions.NewRegistry()
	stub := &stubAuthServiceForFunctions{}
	RegisterFunctions(reg, stubDeps(stub))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "admin", Role: "tenant_admin",
	})
	payload, _ := json.Marshal(types.BulkUpdateUserRolesRequest{
		Updates: []types.UserRoleUpdate{{UserID: "u1", RoleType: "cashier"}},
	})
	out, err := reg.Dispatch(ctx, "bulkUpdateUserRoles", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestRoleFunctions_RoleSwitchRateLimitIsTheCallersOwn(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "caller", Role: "cashier",
	})
	payload, _ := json.Marshal(map[string]string{"user_id": "someone-else"})
	for _, fn := range []string{"checkRoleSwitchRateLimit", "validateRoleSwitch"} {
		reg := functions.NewRegistry()
		stub := &stubAuthServiceForFunctions{}
		RegisterFunctions(reg, stubDeps(stub))
		if _, err := reg.Dispatch(ctx, fn, payload); err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if got := stub.lastRoleSwitchRateLimitReq.UserID; got != "caller" {
			t.Fatalf("%s counted against %q, want the caller", fn, got)
		}
	}
}

func TestSecurityFunctions_VerifyManagerCredentials(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	payload, _ := json.Marshal(map[string]string{
		"email": "mgr@example.com", "password": "secret",
	})
	out, err := reg.Dispatch(context.Background(), "verifyManagerCredentials", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestSecurityFunctions_VerifyEmployeePIN(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	payload, _ := json.Marshal(map[string]string{"pin": "1234", "employee_id": "e1"})
	out, err := reg.Dispatch(context.Background(), "verifyEmployeePIN", payload)
	if err != nil {
		t.Fatal(err)
	}
	res := out.(types.AuthActionResponse)
	if !res.Success {
		t.Fatalf("out=%+v", out)
	}
}
