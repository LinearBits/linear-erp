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

// A workspace administrator can make a second one, but cannot use that to
// replace a higher workspace-wide grant (an owner's), and a company admin
// cannot make one at all.
func TestAssignTenantAdmin_WorkspaceAdminAddsAnother(t *testing.T) {
	ctx := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: testBootstrapTenantID, UserID: "admin", Role: role})
	}
	svc := bootstrapSvcWithRoles(t, nil)
	if res, err := svc.AssignTenantAdmin(ctx("tenant_admin"), "u1"); err != nil || !res.Success {
		t.Fatalf("tenant admin adding a second one: res=%+v err=%v", res, err)
	}
	if _, err := svc.AssignTenantAdmin(ctx("company_admin"), "u1"); err == nil {
		t.Fatal("a company admin made a tenant admin")
	}
	owner := bootstrapSvcWithRoles(t, []map[string]any{{
		"id": "r-owner", "auth_user_id": "u1", "tenant_id": testBootstrapTenantID, "company_id": "",
		"role_type": "owner", "is_active": true, "status": "active",
	}})
	if _, err := owner.AssignTenantAdmin(ctx("tenant_admin"), "u1"); err == nil {
		t.Fatal("a tenant admin replaced the owner's grant")
	}
}
