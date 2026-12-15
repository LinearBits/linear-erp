package rbac

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUpdateCustomRolePermissions_Success(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1",
		"name": "Custom", "base_role_type": "manager", "is_system_role": false, "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})
	out, err := svc.UpdateCustomRolePermissions(ctx, authtypes.UpdateCustomRolePermissionsRequest{
		RoleID: "r1",
		Permissions: []authtypes.CustomRolePermissionEntry{
			{Resource: "sale", Action: "view", Granted: true},
			{Resource: "sale", Action: "edit", Granted: false},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RoleID != "r1" || len(out.Permissions) != 2 {
		t.Fatalf("out=%+v", out)
	}
}

func TestUpdateCustomRolePermissions_RejectsOtherCompany(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r-other", "tenant_id": "t1", "company_id": "c2",
		"name": "Other Company", "base_role_type": "manager", "is_system_role": false, "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "company_admin",
	})

	_, err := svc.UpdateCustomRolePermissions(ctx, authtypes.UpdateCustomRolePermissionsRequest{
		RoleID: "r-other",
		Permissions: []authtypes.CustomRolePermissionEntry{
			{Resource: "sale", Action: "view", Granted: true},
		},
	})
	if err == nil {
		t.Fatal("expected other-company custom role update to be rejected")
	}
}

func TestUpdateCustomRolePermissions_RejectsEqualPrivilegeRole(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r-peer", "tenant_id": "t1", "company_id": "c1",
		"name": "Peer Admin", "base_role_type": "company_admin", "is_system_role": false, "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "company_admin",
	})

	_, err := svc.UpdateCustomRolePermissions(ctx, authtypes.UpdateCustomRolePermissionsRequest{
		RoleID: "r-peer",
		Permissions: []authtypes.CustomRolePermissionEntry{
			{Resource: "sale", Action: "view", Granted: true},
		},
	})
	if err == nil {
		t.Fatal("expected equal-privilege custom role update to be rejected")
	}
}

func TestCreateCustomRole_RejectsPermissionCallerDoesNotHold(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "manager",
	})

	_, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{
		Name: "Escalated Role", BaseRoleType: "manager",
		Permissions: []authtypes.CustomRolePermissionEntry{
			{Resource: "systemsetting", Action: "configure", Granted: true},
		},
	})
	if err == nil {
		t.Fatal("expected delegated privilege escalation to be rejected")
	}
	roles, _, listErr := repo.List(ctx, "Role", nil, 10, 0)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(roles) != 0 {
		t.Fatalf("rejected request created %d roles", len(roles))
	}
}

func TestDeleteCustomRole_Success(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r-del", "tenant_id": "t1", "company_id": "c1",
		"name": "To Delete", "base_role_type": "manager", "is_system_role": false, "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})
	usedTransaction := false
	originalTxMgr := svc.txMgr
	svc.txMgr = funcTxManager{withTx: func(ctx context.Context, fn db.TxFunc) error {
		usedTransaction = true
		return originalTxMgr.WithTx(ctx, fn)
	}}
	if err := svc.DeleteCustomRole(ctx, "r-del"); err != nil {
		t.Fatal(err)
	}
	if !usedTransaction {
		t.Fatal("custom role delete must be transactional")
	}
}

func TestDeleteCustomRole_RejectsSystemAndOtherCompanyRoles(t *testing.T) {
	for _, tc := range []struct {
		name string
		role map[string]any
	}{
		{
			name: "global system role",
			role: map[string]any{"id": "r-protected", "name": "System", "is_system_role": true},
		},
		{
			name: "other company role",
			role: map[string]any{
				"id": "r-protected", "tenant_id": "t1", "company_id": "c2",
				"name": "Other Company", "is_system_role": false,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo := rbacSvcWithRepo(t)
			repo.Seed("Role", tc.role)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
			})
			if err := svc.DeleteCustomRole(ctx, "r-protected"); err == nil {
				t.Fatal("expected protected role delete to be rejected")
			}
			if _, err := repo.Get(ctx, "Role", "r-protected"); err != nil {
				t.Fatal("rejected delete removed the role")
			}
		})
	}
}

func TestGetCustomRolePermissions(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1",
		"name": "Custom", "base_role_type": "manager", "is_system_role": false, "is_active": true,
	})
	repo.Seed("RolePermission", map[string]any{
		"id": "p1", "role_id": "r1", "tenant_id": "t1",
		"resource": "sale", "action": "view", "granted": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "tenant_admin",
	})
	perms, err := svc.GetCustomRolePermissions(ctx, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if len(perms.Permissions) != 1 {
		t.Fatalf("perms=%d", len(perms.Permissions))
	}
}

func TestGetCustomRolePermissions_RejectsOtherCompany(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("Role", map[string]any{
		"id": "r-other", "tenant_id": "t1", "company_id": "c2",
		"name": "Other Company", "base_role_type": "manager", "is_system_role": false,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "tenant_admin",
	})
	if _, err := svc.GetCustomRolePermissions(ctx, "r-other"); err == nil {
		t.Fatal("expected other-company custom role read to be rejected")
	}
}

func customRoleSvcOnRepositoryRules(t *testing.T) (*Service, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	svc := NewService(Deps{
		CRUD:  repositoryRoleRows{CRUDPort: crud.NewCRUDPort(repo)},
		Users: &fakeUserRepo{findByID: activeUsersIn("t1")},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	repo.Seed("Role", map[string]any{
		"id": "r-del", "tenant_id": "t1", "company_id": "c1",
		"name": "To Delete", "base_role_type": "cashier", "is_system_role": false, "is_active": true,
	})
	repo.Seed("RolePermission", map[string]any{
		"id": "p1", "role_id": "r-del", "tenant_id": "t1", "resource": "sale", "action": "void", "granted": true,
	})
	return svc, repo
}

func TestDeleteCustomRole_ArchivesTheRoleAndRemovesItsGrants(t *testing.T) {
	svc, repo := customRoleSvcOnRepositoryRules(t)
	repo.Seed("UserRole", map[string]any{
		"id": "former-holder", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
		"role_type": "cashier", "role_id": "r-del", "status": "revoked", "is_active": false,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})
	if err := svc.DeleteCustomRole(ctx, "r-del"); err != nil {
		t.Fatal(err)
	}
	role, err := repo.Get(ctx, "Role", "r-del")
	if err != nil || role["archived"] != true {
		t.Fatalf("role=%#v err=%v, want it archived", role, err)
	}
	grants, _, err := repo.List(ctx, "RolePermission", map[string]any{"role_id": "r-del"}, 10, 0)
	if err != nil || len(grants) != 0 {
		t.Fatalf("grants=%#v err=%v, want none", grants, err)
	}
	if _, err := svc.GetCustomRolePermissions(ctx, "r-del"); err == nil {
		t.Fatal("deleted role is still readable")
	}
	if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "u2", RoleType: "cashier", RoleID: "r-del", TenantID: "t1", CompanyID: "c1",
	}); err == nil {
		t.Fatal("deleted role is still assignable")
	}
}

func TestDeleteCustomRole_RefusesARoleStillAssigned(t *testing.T) {
	svc, repo := customRoleSvcOnRepositoryRules(t)
	repo.Seed("UserRole", map[string]any{
		"id": "holder", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
		"role_type": "cashier", "role_id": "r-del", "status": "active", "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})
	if err := svc.DeleteCustomRole(ctx, "r-del"); err == nil {
		t.Fatal("expected a role that is still assigned to be kept")
	}
	role, _ := repo.Get(ctx, "Role", "r-del")
	grants, _, _ := repo.List(ctx, "RolePermission", map[string]any{"role_id": "r-del"}, 10, 0)
	if role["archived"] == true || len(grants) != 1 {
		t.Fatalf("refused delete changed the role: role=%#v grants=%#v", role, grants)
	}
}
