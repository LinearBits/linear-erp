package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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

// employmentsOf stands in for HR's AccountEmployments.
type employmentsOf struct {
	plugincaps.HRAccountsPort
	records []plugincaps.AccountEmployment
}

func (e employmentsOf) AccountEmployments(context.Context, string, string, string) ([]plugincaps.AccountEmployment, error) {
	return e.records, nil
}

func twoCompanyMember(t *testing.T, records ...plugincaps.AccountEmployment) (*Services, *stubUserRepo, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-a", "tenant_id": "t1", "company_id": "c1", "user_id": "user-5", "employment_status": "active"},
		map[string]any{"id": "emp-b", "tenant_id": "t1", "company_id": "c2", "user_id": "user-5", "employment_status": "active"},
	)
	repo.Seed("UserRole",
		map[string]any{"id": "role-a", "tenant_id": "t1", "company_id": "c1", "auth_user_id": "user-5", "role_type": "cashier", "is_active": true, "status": "active"},
		map[string]any{"id": "role-b", "tenant_id": "t1", "company_id": "c2", "auth_user_id": "user-5", "role_type": "cashier", "is_active": true, "status": "active"},
	)
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"user-5": {ID: "user-5", EmployeeID: "emp-a", Status: "active", TenantID: "t1", DefaultCompanyID: "c1"},
	}}
	userRepo.rolesByUserID = map[string]string{"user-5": "cashier"}
	userRepo.activeCompanyRoles = map[string][]string{"user-5": {"c1", "c2"}}
	deps := testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0))
	deps.Registry.Register(plugincaps.CapHRAccounts, plugincaps.HRAccountsPort(employmentsOf{records: records}))
	return NewServices(deps, userRepo), userRepo, repo
}

func roleState(t *testing.T, repo *testutil.MockEntityRepository, company, id string) (bool, string) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: company})
	row, err := repo.Get(ctx, "UserRole", id)
	if err != nil {
		t.Fatal(err)
	}
	return conv.ToBool(row["is_active"]), conv.AsString(row["status"])
}

// Leaving one company of the workspace ends that company's roles only: the
// person still works in the other, whichever record is the account's own.
func TestSyncEmployeeLoginStatus_LeavingOneCompanyKeepsTheLogin(t *testing.T) {
	both := []plugincaps.AccountEmployment{
		{ID: "emp-a", CompanyID: "c1", EmploymentStatus: "active"},
		{ID: "emp-b", CompanyID: "c2", EmploymentStatus: "active"},
	}
	for _, tc := range []struct{ employee, company, ended, kept, keptCompany string }{
		{"emp-b", "c2", "role-b", "role-a", "c1"},
		{"emp-a", "c1", "role-a", "role-b", "c2"},
	} {
		t.Run(tc.employee, func(t *testing.T) {
			svc, userRepo, repo := twoCompanyMember(t, both...)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: tc.company, UserID: "admin-1", Role: "tenant_admin"})
			if err := svc.Users.SyncEmployeeLoginStatus(ctx, tc.employee, "terminated"); err != nil {
				t.Fatal(err)
			}
			if got := userRepo.usersByID["user-5"].Status; got != "active" {
				t.Fatalf("login = %q, want active: they still work in the other company", got)
			}
			if active, status := roleState(t, repo, tc.company, tc.ended); active || status != "revoked" {
				t.Fatalf("role in the company left = active %v, %q; want revoked", active, status)
			}
			if active, _ := roleState(t, repo, tc.keptCompany, tc.kept); !active {
				t.Fatal("the other company's role was ended")
			}
		})
	}
}

// Leaving the last company closes the login.
func TestSyncEmployeeLoginStatus_LeavingTheLastCompanyClosesTheLogin(t *testing.T) {
	svc, userRepo, _ := twoCompanyMember(t,
		plugincaps.AccountEmployment{ID: "emp-a", CompanyID: "c1", EmploymentStatus: "terminated"},
		plugincaps.AccountEmployment{ID: "emp-b", CompanyID: "c2", EmploymentStatus: "active"},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2", UserID: "admin-1", Role: "tenant_admin"})
	if err := svc.Users.SyncEmployeeLoginStatus(ctx, "emp-b", "terminated"); err != nil {
		t.Fatal(err)
	}
	if got := userRepo.usersByID["user-5"].Status; got != "inactive" {
		t.Fatalf("login = %q, want inactive", got)
	}
}

// An equal rank may close a colleague's login through HR, but not reopen one
// an administrator may have closed.
func TestSyncEmployeeLoginStatus_ReopeningNeedsAHigherRank(t *testing.T) {
	svc, userRepo := authSvcForEmployees(t)
	userRepo.usersByID = map[string]*types.User{
		"mgr-2": {ID: "mgr-2", EmployeeID: "emp-m2", Status: "inactive", TenantID: "t1", DefaultCompanyID: "c1"},
	}
	userRepo.rolesByUserID = map[string]string{"mgr-2": "manager"}
	userRepo.activeCompanyRoles = map[string][]string{"mgr-2": {"c1"}}
	peer := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-1", Role: "manager"})
	if err := svc.Users.SyncEmployeeLoginStatus(peer, "emp-m2", "active"); !apperr.IsForbidden(err) {
		t.Fatalf("a peer reopening the login: err = %v, want forbidden", err)
	}
	if got := userRepo.usersByID["mgr-2"].Status; got != "inactive" {
		t.Fatalf("login = %q, want still inactive", got)
	}
	if err := svc.Users.SyncEmployeeLoginStatus(adminCtx(), "emp-m2", "active"); err != nil {
		t.Fatalf("an administrator reopening the login: %v", err)
	}
	if got := userRepo.usersByID["mgr-2"].Status; got != "active" {
		t.Fatalf("login = %q, want active", got)
	}
}

// Re-linking a login to another employee record moves both links in the
// save and signs the login's tokens out: a token still naming the previous
// record would show that person's payslips and till sessions.
func TestUpdateUser_RelinkMovesTheLinkAndRevokesTokens(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "user-7", "employment_status": "active"},
		map[string]any{"id": "emp-2", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"},
	)
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"user-7": {ID: "user-7", EmployeeID: "emp-1", Status: "active", TenantID: "t1", DefaultCompanyID: "c1"},
	}}
	userRepo.rolesByUserID = map[string]string{"user-7": "cashier"}
	userRepo.activeCompanyRoles = map[string][]string{"user-7": {"c1"}}
	jwt := &logoutTokenRecorder{JWTManager: platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)}
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwt), userRepo)

	next := "emp-2"
	if _, err := svc.Users.UpdateUser(adminCtx(), "user-7", types.UpdateUserRequest{EmployeeID: &next}); err != nil {
		t.Fatal(err)
	}
	if jwt.revokedUser != "user-7" {
		t.Fatal("the login's tokens still carry the previous employee record")
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if row, _ := repo.Get(ctx, "Employee", "emp-2"); conv.AsString(row["user_id"]) != "user-7" {
		t.Fatalf("new record user_id = %v, want user-7", row["user_id"])
	}
	if row, _ := repo.Get(ctx, "Employee", "emp-1"); conv.AsString(row["user_id"]) != "" {
		t.Fatalf("previous record still names the login: %v", row["user_id"])
	}
}
