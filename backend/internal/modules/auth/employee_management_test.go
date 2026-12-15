package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func authSvcForEmployees(t *testing.T) (*Services, *stubUserRepo) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{}}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)
	return svc, userRepo
}

func adminCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})
}

// A leaver's login closes and a returning employee's reopens.
func TestSyncEmployeeLoginStatus_FollowsEmployment(t *testing.T) {
	svc, userRepo := authSvcForEmployees(t)
	userRepo.usersByID = map[string]*types.User{
		"user-3": {ID: "user-3", EmployeeID: "emp-3", Status: "active", TenantID: "t1", DefaultCompanyID: "c1"},
	}
	userRepo.rolesByUserID = map[string]string{"user-3": "cashier"}

	for _, step := range []struct{ employment, login string }{
		{"terminated", "inactive"},
		{"active", "active"},
		{"on_leave", "inactive"},
		{"probation", "active"},
	} {
		if err := svc.Users.SyncEmployeeLoginStatus(adminCtx(), "emp-3", step.employment); err != nil {
			t.Fatalf("%s: %v", step.employment, err)
		}
		u := userRepo.usersByID["user-3"]
		if u.Status != step.login {
			t.Fatalf("%s: login %q, want %q", step.employment, u.Status, step.login)
		}
	}
}

// A locked or suspended account is not reopened by an employment change, and
// an employee without an account is no error.
func TestSyncEmployeeLoginStatus_LeavesOtherStatusesAndUnlinked(t *testing.T) {
	svc, userRepo := authSvcForEmployees(t)
	userRepo.usersByID = map[string]*types.User{
		"user-4": {ID: "user-4", EmployeeID: "emp-4", Status: "locked", TenantID: "t1", DefaultCompanyID: "c1"},
	}
	if err := svc.Users.SyncEmployeeLoginStatus(adminCtx(), "emp-4", "active"); err != nil {
		t.Fatal(err)
	}
	if got := userRepo.usersByID["user-4"].Status; got != "locked" {
		t.Fatalf("locked account status = %q", got)
	}
	if err := svc.Users.SyncEmployeeLoginStatus(adminCtx(), "emp-none", "terminated"); err != nil {
		t.Fatalf("unlinked employee: %v", err)
	}
}

// A manager with employee:edit must not deactivate the login of someone who
// outranks them through the employee record.
func TestSyncEmployeeLoginStatus_RefusesHigherRankedLinkedUser(t *testing.T) {
	svc, userRepo := authSvcForEmployees(t)
	userRepo.usersByID = map[string]*types.User{
		"admin-1":   {ID: "admin-1", EmployeeID: "emp-admin", Status: "active", TenantID: "t1", DefaultCompanyID: "c1"},
		"cashier-1": {ID: "cashier-1", EmployeeID: "emp-cashier", Status: "active", TenantID: "t1", DefaultCompanyID: "c1"},
	}
	userRepo.rolesByUserID = map[string]string{"admin-1": "tenant_admin", "cashier-1": "cashier"}
	userRepo.activeCompanyRoles = map[string][]string{"cashier-1": {"c1"}}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "manager-1", Role: "manager",
	})
	if err := svc.Users.SyncEmployeeLoginStatus(ctx, "emp-admin", "terminated"); !apperr.IsForbidden(err) {
		t.Fatalf("terminating a tenant admin's employee record: want forbidden, got %v", err)
	}
	if got := userRepo.usersByID["admin-1"].Status; got != "active" {
		t.Fatalf("tenant admin login status = %q, want active", got)
	}
	if err := svc.Users.SyncEmployeeLoginStatus(ctx, "emp-cashier", "terminated"); err != nil {
		t.Fatalf("terminating a cashier: %v", err)
	}
	if got := userRepo.usersByID["cashier-1"].Status; got != "inactive" {
		t.Fatalf("cashier login status = %q, want inactive", got)
	}
}
