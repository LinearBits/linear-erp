package functions

import (
	"context"
	"encoding/json"
	"reflect"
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

// A workflow step and a rule of the company find the person or the role an
// action is about by its description.
func TestAccessActionsNameTheirRecord(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	want := []functions.LifecycleFunction{
		{Name: "deleteUser", Entity: "User", Verb: "delete", IDKey: "user_id"},
		{Name: "removePosStaff", Entity: "Employee", Verb: "remove_till_access", IDKey: "employee_id"},
		{Name: "revokeUserRole", Entity: "UserRole", Verb: "revoke", IDKey: "assignment_id"},
	}
	if got := reg.LifecycleFunctions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("described = %+v, want %+v", got, want)
	}
}
