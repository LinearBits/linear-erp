package rbac

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestAssignUserRole_HierarchyViolation(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u2", Role: "cashier",
	})
	_, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "u1", RoleType: "manager", TenantID: "t1", CompanyID: "c1",
	})
	if err == nil {
		t.Fatal("expected hierarchy violation")
	}
}

func TestAssignTenantAdmin_HierarchyViolation(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "u2", Role: "cashier",
	})
	_, err := svc.AssignTenantAdmin(ctx, "u1")
	if err == nil {
		t.Fatal("expected hierarchy violation")
	}
}
