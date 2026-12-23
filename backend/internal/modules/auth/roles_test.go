package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_ValidatePermission(t *testing.T) {
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository()), userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})

	// Admin should have all permissions
	res, err := svc.RBAC.ValidatePermission(ctx, types.ValidatePermissionRequest{
		Role:     "admin",
		Resource: "products",
		Action:   "view",
	})
	if err != nil {
		t.Fatalf("ValidatePermission: %v", err)
	}
	if !res.Data["is_allowed"].(bool) {
		t.Error("expected admin to have products.view")
	}

	// Cashier should not have delete permission
	res, err = svc.RBAC.ValidatePermission(ctx, types.ValidatePermissionRequest{
		Role:     "cashier",
		Resource: "products",
		Action:   "delete",
	})
	if err != nil {
		t.Fatalf("ValidatePermission: %v", err)
	}
	if res.Data["is_allowed"].(bool) {
		t.Error("expected cashier to NOT have products.delete")
	}
}

func TestServices_ValidateSecurityAction(t *testing.T) {
	userRepo := &stubUserRepo{}
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo)

	// Setup user with manager role
	userRepo.usersByID = map[string]*types.User{"u1": {ID: "u1", Status: "active"}}
	userRepo.rolesByUserID = map[string]string{"u1": "manager"}

	ctxSelf := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", Role: "manager"})

	// Void sale requires manager+
	res, err := svc.RBAC.ValidateSecurityAction(ctxSelf, types.ValidateSecurityActionRequest{
		UserID: "u1",
		Action: "void_sale",
	})
	if err != nil {
		t.Fatalf("ValidateSecurityAction: %v", err)
	}
	if !res.Data["allowed"].(bool) {
		t.Error("expected manager to be allowed to void sale")
	}

	// Setup user with cashier role
	userRepo.rolesByUserID["u2"] = "cashier"
	userRepo.usersByID["u2"] = &types.User{ID: "u2", Status: "active"}
	ctxCashierSelf := tenant.WithScope(
		context.Background(),
		tenant.Scope{UserID: "u2", TenantID: "t1", Role: "cashier"},
	)
	res, err = svc.RBAC.ValidateSecurityAction(ctxCashierSelf, types.ValidateSecurityActionRequest{
		UserID: "u2",
		Action: "void_sale",
	})
	if err != nil {
		t.Fatalf("ValidateSecurityAction: %v", err)
	}
	if res.Data["allowed"].(bool) {
		t.Error("expected cashier NOT to be allowed to void sale")
	}

	// Cross-user probe without employee.view must fail (cashier cannot read another user's role).
	ctxCashierOther := tenant.WithScope(
		context.Background(),
		tenant.Scope{UserID: "u1", TenantID: "t1", Role: "cashier"},
	)
	if _, err := svc.RBAC.ValidateSecurityAction(ctxCashierOther, types.ValidateSecurityActionRequest{
		UserID: "u2",
		Action: "void_sale",
	}); err == nil {
		t.Fatal("expected forbidden when cashier validates security action for another user")
	}

	// Manager has employee.view — may validate for another user in scope.
	ctxMgrOther := tenant.WithScope(context.Background(), tenant.Scope{UserID: "mgr", TenantID: "t1", Role: "manager"})
	res, err = svc.RBAC.ValidateSecurityAction(ctxMgrOther, types.ValidateSecurityActionRequest{
		UserID: "u2",
		Action: "void_sale",
	})
	if err != nil {
		t.Fatalf("ValidateSecurityAction cross-user as manager: %v", err)
	}
	if res.Data["allowed"].(bool) {
		t.Error("expected cashier u2 NOT to be allowed to void sale")
	}
}

func TestServices_BulkUpdateUserRoles(t *testing.T) {
	userRepo := &stubUserRepo{}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	// Caller is tenant_admin
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"})

	userRepo.usersByID = map[string]*types.User{
		"u1": {ID: "u1", TenantID: "t1"},
		"u2": {ID: "u2", TenantID: "t1"},
	}

	updates := []types.UserRoleUpdate{
		{UserID: "u1", Role: "manager"},
		{UserID: "u2", Role: "cashier"},
	}

	res, err := svc.RBAC.BulkUpdateUserRoles(ctx, types.BulkUpdateUserRolesRequest{Updates: updates})
	if err != nil {
		t.Fatalf("BulkUpdateUserRoles: %v", err)
	}
	if res.Data["updated"].(int) != 2 {
		t.Errorf("expected 2 updated; got %v", res.Data["updated"])
	}
}

func TestServices_BulkUpdateUserRolesRejectsForeignTenantUser(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"foreign": {ID: "foreign", TenantID: "t2"},
	}}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})

	res, err := svc.RBAC.BulkUpdateUserRoles(ctx, types.BulkUpdateUserRolesRequest{
		Updates: []types.UserRoleUpdate{{UserID: "foreign", Role: "cashier"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Data["updated"]; got != 0 {
		t.Fatalf("updated=%v, want 0", got)
	}
	if got := len(repo.data["UserRole"]); got != 0 {
		t.Fatalf("foreign user received %d assignments", got)
	}
}

func TestServices_AssignUserRole(t *testing.T) {
	userRepo := &stubUserRepo{}
	repo := newStubEntityRepo()
	repo.data["User"] = map[string]map[string]any{"u1": {"id": "u1", "tenant_id": "t1"}}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "admin",
	})
	userRepo.usersByID = map[string]*types.User{"u1": {ID: "u1", TenantID: "t1"}}

	res, err := svc.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
		UserID:    "u1",
		RoleType:  "cashier",
		TenantID:  "t1",
		CompanyID: "c1",
		Scope:     "company",
	})
	if err != nil {
		t.Fatalf("AssignUserRole: %v", err)
	}
	if res.Success != true {
		t.Error("expected success")
	}
}

func TestServices_AssignUserRoleRejectsForeignTenantUser(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"foreign": {ID: "foreign", TenantID: "t2"},
	}}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})

	_, err := svc.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
		UserID: "foreign", RoleType: "cashier", TenantID: "t1", CompanyID: "c1",
	})
	if err == nil {
		t.Fatal("expected foreign-tenant target to be rejected")
	}
	if got := len(repo.data["UserRole"]); got != 0 {
		t.Fatalf("foreign user received %d assignments", got)
	}
}

// A person keeps the roles they have when they are given another one, and
// giving the same role again updates that assignment.
func TestServices_AssignUserRoleAddsToTheRolesHeld(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"u1": {ID: "u1", TenantID: "t1"},
	}}
	repo := newStubEntityRepo()
	repo.data["User"] = map[string]map[string]any{"u1": {"id": "u1", "tenant_id": "t1"}}
	repo.data["Role"] = map[string]map[string]any{
		"role-1": {
			"id":             "role-1",
			"tenant_id":      "t1",
			"company_id":     "c1",
			"base_role_type": "manager",
			"is_active":      true,
		},
	}
	repo.data["UserRole"] = map[string]map[string]any{
		"assignment-1": {
			"id":           "assignment-1",
			"auth_user_id": "u1",
			"tenant_id":    "t1",
			"company_id":   "c1",
			"role_type":    "cashier",
			"is_active":    true,
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})

	for range 2 {
		if _, err := svc.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
			UserID: "u1", RoleType: "manager", RoleID: "role-1", TenantID: "t1", CompanyID: "c1",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got := repo.rowField("UserRole", "assignment-1", "role_type"); got != "cashier" {
		t.Fatalf("the role held before became %v", got)
	}
	if got := len(repo.data["UserRole"]); got != 2 {
		t.Fatalf("assignment count=%d, want the cashier role and the new one", got)
	}
}

func TestServices_AssignUserRoleRejectsForeignOrMismatchedCustomRole(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"u1": {ID: "u1", TenantID: "t1"},
	}}
	repo := newStubEntityRepo()
	repo.data["Role"] = map[string]map[string]any{
		"foreign-role": {
			"id":             "foreign-role",
			"tenant_id":      "t2",
			"company_id":     "c2",
			"base_role_type": "manager",
			"is_active":      true,
		},
		"cashier-role": {
			"id":             "cashier-role",
			"tenant_id":      "t1",
			"company_id":     "c1",
			"base_role_type": "cashier",
			"is_active":      true,
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})

	for _, tc := range []struct {
		name   string
		roleID string
	}{
		{name: "foreign tenant and company", roleID: "foreign-role"},
		{name: "base role mismatch", roleID: "cashier-role"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.RBAC.AssignUserRole(ctx, types.AssignUserRoleRequest{
				UserID: "u1", RoleType: "manager", RoleID: tc.roleID, TenantID: "t1", CompanyID: "c1",
			})
			if err == nil {
				t.Fatal("expected custom role assignment to be rejected")
			}
		})
	}
	if got := len(repo.data["UserRole"]); got != 0 {
		t.Fatalf("rejected custom roles created %d assignments", got)
	}
}

func TestServices_AssignTenantAdmin(t *testing.T) {
	userRepo := &stubUserRepo{}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	// platform_admin outranks tenant_admin, so it may assign tenant_admin (DEF-001
	// callerCanAssignRole guard requires the caller's level to be strictly above the
	// target's; a tenant-level 'admin' can no longer mint another tenant_admin).
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "platform_admin"})
	userRepo.usersByID = map[string]*types.User{"u1": {ID: "u1", TenantID: "t1", Email: "u1@example.com"}}

	res, err := svc.RBAC.AssignTenantAdmin(ctx, "u1")
	if err != nil {
		t.Fatalf("AssignTenantAdmin: %v", err)
	}
	if res.Data["role"] != "tenant_admin" {
		t.Errorf("expected tenant_admin; got %v", res.Data["role"])
	}
}

func TestServices_AssignTenantAdminRejectsForeignTenantUser(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"foreign": {ID: "foreign", TenantID: "t2"},
	}}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "caller", Role: "platform_admin",
	})

	if _, err := svc.RBAC.AssignTenantAdmin(ctx, "foreign"); err == nil {
		t.Fatal("expected foreign-tenant target to be rejected")
	}
	if got := len(repo.data["UserRole"]); got != 0 {
		t.Fatalf("foreign user received %d assignments", got)
	}
}

func TestServices_AssignTenantAdminReactivatesTenantScopedRole(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"u1": {ID: "u1", TenantID: "t1"},
	}}
	repo := newStubEntityRepo()
	repo.data["UserRole"] = map[string]map[string]any{
		"revoked-admin": {
			"id": "revoked-admin", "auth_user_id": "u1", "tenant_id": "t1",
			"role_type": "tenant_admin", "is_active": false, "status": "inactive",
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "caller", Role: "platform_admin",
	})

	res, err := svc.RBAC.AssignTenantAdmin(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["status"] != "reactivated" {
		t.Fatalf("status=%v, want reactivated", res.Data["status"])
	}
	if repo.rowField("UserRole", "revoked-admin", "is_active") != true {
		t.Fatal("tenant admin assignment remained inactive")
	}
}

func TestServices_AssignTenantAdminUpdatesExistingTenantScopeInPlace(t *testing.T) {
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"u1": {ID: "u1", TenantID: "t1"},
	}}
	repo := newStubEntityRepo()
	repo.data["UserRole"] = map[string]map[string]any{
		"existing-scope": {
			"id": "existing-scope", "auth_user_id": "u1", "tenant_id": "t1",
			"role_type": "manager", "role_id": "custom-manager", "is_active": true, "status": "active",
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "caller", Role: "platform_admin",
	})

	res, err := svc.RBAC.AssignTenantAdmin(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["status"] != "updated" {
		t.Fatalf("status=%v, want updated", res.Data["status"])
	}
	if got := len(repo.data["UserRole"]); got != 1 {
		t.Fatalf("assignments=%d, want one row per tenant scope", got)
	}
	if got := repo.rowField("UserRole", "existing-scope", "role_type"); got != "tenant_admin" {
		t.Fatalf("role_type=%v, want tenant_admin", got)
	}
	if got := repo.rowField("UserRole", "existing-scope", "role_id"); got != nil {
		t.Fatalf("stale custom role_id=%v, want nil", got)
	}
}

func TestServices_GetUserRoles(t *testing.T) {
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		Role:     "platform_admin",
	})

	// Setup user roles in repo
	repo.data["UserRole"] = map[string]map[string]any{
		"r1": {
			"id":           "r1",
			"auth_user_id": "u1",
			"tenant_id":    "t1",
			"role_type":    "manager",
		},
		"r2": {
			"id":           "r2",
			"auth_user_id": "u2",
			"tenant_id":    "t1",
			"role_type":    "cashier",
		},
	}

	res, err := svc.RBAC.GetUserRoles(ctx, types.GetUserRolesRequest{UserID: "u1", TenantID: "t1"})
	if err != nil {
		t.Fatalf("GetUserRoles: %v", err)
	}
	roles := res
	if len(roles) != 1 {
		t.Errorf("expected 1 role; got %d", len(roles))
	}
	if got := repo.lastListFilters["auth_user_id"]; got != "u1" {
		t.Fatalf("auth_user_id filter=%v, want u1", got)
	}
}

// owner and admin are tenant administrators everywhere else; they list a
// user's roles like tenant_admin does.
func TestServices_GetUserRoles_TenantAdminEquivalents(t *testing.T) {
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	repo.data["UserRole"] = map[string]map[string]any{
		"company-one": {"id": "company-one", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "is_active": true},
		"company-two": {"id": "company-two", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c2", "role_type": "cashier", "is_active": true},
	}
	for _, role := range []string{"tenant_admin", "owner", "admin"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "boss", Role: role})
		roles, err := svc.RBAC.GetUserRoles(ctx, types.GetUserRolesRequest{UserID: "u1", TenantID: "t1", CompanyID: "c1"})
		if err != nil || len(roles) != 2 {
			t.Errorf("%s: roles=%+v err=%v, want both company assignments", role, roles, err)
		}
	}
}

func TestServices_GetUserRolesScopesManagersToTenantAndCurrentCompany(t *testing.T) {
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "manager", Role: "manager",
	})
	repo.data["UserRole"] = map[string]map[string]any{
		"tenant-wide":  {"id": "tenant-wide", "auth_user_id": "u1", "tenant_id": "t1", "role_type": "manager", "is_active": true},
		"company-one":  {"id": "company-one", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "is_active": true},
		"company-two":  {"id": "company-two", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c2", "role_type": "cashier", "is_active": true},
		"other-tenant": {"id": "other-tenant", "auth_user_id": "u1", "tenant_id": "t2", "company_id": "c1", "role_type": "cashier", "is_active": true},
		"global":       {"id": "global", "auth_user_id": "u1", "role_type": "platform_admin", "is_active": true},
	}

	roles, err := svc.RBAC.GetUserRoles(ctx, types.GetUserRolesRequest{UserID: "u1", TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 2 {
		t.Fatalf("roles=%+v, want tenant-wide and current-company assignments only", roles)
	}
	seen := map[string]bool{}
	for _, role := range roles {
		seen[role.ID] = true
	}
	if !seen["tenant-wide"] || !seen["company-one"] {
		t.Fatalf("roles=%+v, want tenant-wide and company-one", roles)
	}
}
