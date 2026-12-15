package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FindActiveUserRole: the base stub holds no role.
func (s *stubAuthServiceForFunctions) FindActiveUserRole(context.Context, string, string, string, string) (map[string]any, error) {
	return nil, nil
}

// heldRolesRBAC is the stub RBAC with the roles each user holds.
type heldRolesRBAC struct {
	*stubAuthServiceForFunctions
	held map[string]string
}

func (r heldRolesRBAC) FindActiveUserRole(_ context.Context, userID, _, _, roleType string) (map[string]any, error) {
	if r.held[userID] == roleType {
		return map[string]any{"role_type": roleType}, nil
	}
	return nil, nil
}

// validateRoleSwitch answers for the caller's own assignments: a role they do
// not hold is not allowed, whatever user_id the payload names.
func TestValidateRoleSwitch_OnlyARoleTheCallerHolds(t *testing.T) {
	stub := &stubAuthServiceForFunctions{}
	deps := stubDeps(stub)
	deps.RBAC = heldRolesRBAC{stub, map[string]string{"caller": "cashier", "boss": "manager"}}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "cashier"})

	check := func(toRole string) map[string]any {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"user_id": "boss", "to_role": toRole})
		out, err := reg.Dispatch(ctx, "validateRoleSwitch", payload)
		if err != nil {
			t.Fatalf("validateRoleSwitch(%s): %v", toRole, err)
		}
		return out.(map[string]any)
	}
	if got := check("manager"); got["allowed"] != false || got["reason"] != "role_not_assigned" {
		t.Fatalf("switch to a role the caller does not hold: %v", got)
	}
	if got := check("cashier"); got["allowed"] != true {
		t.Fatalf("switch to a held role: %v", got)
	}
	if got := check(""); got["allowed"] != false {
		t.Fatalf("switch with no target role: %v", got)
	}
}
