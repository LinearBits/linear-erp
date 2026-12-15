package rbac

import (
	"context"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCheckRoleSwitchRateLimit_BlockedWhenDenied(t *testing.T) {
	svc, _ := rbacSvcWithRepo(t)
	svc.rateLimiter = fakeRateLimiter{allow: func(_ context.Context, _ string, _ int, _ time.Duration) (bool, error) {
		return false, nil
	}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", Role: "manager"})
	_, err := svc.CheckRoleSwitchRateLimit(ctx, authtypes.CheckRoleSwitchRateLimitRequest{UserID: "u1"})
	if err == nil {
		t.Fatal("expected rate limit error")
	}
}

func TestEnsureUserRole_CreatesRow(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})
	if err := svc.EnsureUserRole(ctx, "u-new", "cashier", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	items, _, err := repo.List(ctx, "UserRole", map[string]any{"auth_user_id": "u-new"}, 10, 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%d err=%v", len(items), err)
	}
}

func TestEnsureUserRole_SkipsUnchangedRole(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("UserRole", map[string]any{
		"id": "legacy-role-id", "auth_user_id": "u-existing", "role_type": "company_admin",
		"tenant_id": "t1", "company_id": "c1", "is_active": true,
	})
	audited := false
	svc.audit = funcAuditWriter{write: func(context.Context, string, string, string, map[string]any) {
		audited = true
	}}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})
	if err := svc.EnsureUserRole(ctx, "u-existing", "company_admin", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	if audited {
		t.Fatal("unchanged role should not be audited as an assignment")
	}
}

func TestEnsureUserRole_ReactivatesRevokedAssignment(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("UserRole", map[string]any{
		"id": "revoked-role", "auth_user_id": "u-existing", "role_type": "company_admin",
		"tenant_id": "t1", "company_id": "c1", "is_active": false, "status": "inactive",
	})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin",
	})
	if err := svc.EnsureUserRole(ctx, "u-existing", "company_admin", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "UserRole", "revoked-role")
	if err != nil {
		t.Fatal(err)
	}
	if row["is_active"] != true || row["status"] != "active" {
		t.Fatalf("assignment was not reactivated: %+v", row)
	}
}

func TestEnsureUserRole_ClearsStaleCustomRoleWhenBaseRoleChanges(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("UserRole", map[string]any{
		"id": "custom-role", "auth_user_id": "u-existing", "role_type": "manager",
		"role_id": "manager-custom", "tenant_id": "t1", "company_id": "c1", "is_active": true,
	})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin",
	})
	if err := svc.EnsureUserRole(ctx, "u-existing", "cashier", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "UserRole", "custom-role")
	if err != nil {
		t.Fatal(err)
	}
	if row["role_id"] != nil {
		t.Fatalf("stale role_id=%v, want nil", row["role_id"])
	}
}

func TestEnsureUserRole_RejectsMutatingEqualPrivilegeAssignment(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("UserRole", map[string]any{
		"id": "manager-role", "auth_user_id": "u-existing", "role_type": "manager",
		"tenant_id": "t1", "company_id": "c1", "is_active": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "manager", Role: "manager",
	})

	if err := svc.EnsureUserRole(ctx, "u-existing", "cashier", "t1", "c1"); err == nil {
		t.Fatal("expected manager to be unable to overwrite an existing manager assignment")
	}
	row, err := repo.Get(ctx, "UserRole", "manager-role")
	if err != nil {
		t.Fatal(err)
	}
	if row["role_type"] != "manager" {
		t.Fatalf("role_type=%v, want unchanged manager", row["role_type"])
	}
}

func TestEnsureUserRole_UpdatesTheActiveRowNotAnOlderRevokedOne(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "a-revoked", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "revoked", "is_active": false,
		},
		map[string]any{
			"id": "b-active", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin",
	})
	if err := svc.EnsureUserRole(ctx, "u1", "supervisor", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	revoked, _ := repo.Get(ctx, "UserRole", "a-revoked")
	active, _ := repo.Get(ctx, "UserRole", "b-active")
	if userRoleAdministrativelyActive(revoked) || active["role_type"] != "supervisor" {
		t.Fatalf("a second assignment was activated in the company: revoked=%#v active=%#v", revoked, active)
	}
}

func TestEnsureUserRole_CompanyCallerCannotGrantInAnotherCompany(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "manager", Role: "manager",
	})
	if err := svc.EnsureUserRole(ctx, "u1", "cashier", "t1", "c2"); err == nil {
		t.Fatal("expected a grant outside the caller's company to be refused")
	}
	rows, _, err := repo.List(ctx, "UserRole", map[string]any{"auth_user_id": "u1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("role granted in another company: %#v", rows)
	}
	if err := svc.EnsureUserRole(ctx, "u1", "cashier", "t1", "c1"); err != nil {
		t.Fatalf("grant in the caller's own company: %v", err)
	}
}
