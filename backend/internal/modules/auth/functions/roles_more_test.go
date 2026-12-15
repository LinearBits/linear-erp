package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestSetupFunctions_AssignTenantAdmin_ByEmail(t *testing.T) {
	stub := &stubAuthServiceForFunctions{
		users: []types.UserRecord{{ID: "target-u", Email: "admin@example.com"}},
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(stub))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]string{"userEmail": "admin@example.com", "tenantId": "t1"})
	out, err := reg.Dispatch(ctx, "assignTenantAdmin", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestRoleFunctions_AssignUserRole(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDeps(&stubAuthServiceForFunctions{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "admin", Role: "tenant_admin",
	})
	payload, _ := json.Marshal(map[string]string{
		"user_id": "u-target", "role_type": "cashier", "tenant_id": "t1", "company_id": "c1",
	})
	out, err := reg.Dispatch(ctx, "assignUserRole", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}
