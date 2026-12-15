package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// terminationFixture is a member working in c1 and c2, whose tokens and live
// connections the test watches.
func terminationFixture(t *testing.T, records ...plugincaps.AccountEmployment) (*Services, *stubUserRepo, *logoutTokenRecorder, *[]string) {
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
	jwt := &logoutTokenRecorder{JWTManager: platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)}
	deps := testDeps(crud.NewCRUDPort(repo), userRepo, jwt)
	deps.Registry.Register(plugincaps.CapHRAccounts, plugincaps.HRAccountsPort(employmentsOf{records: records}))

	var signedOut []string
	platformauth.SetWSDisconnectUser(func(userID string) { signedOut = append(signedOut, userID) })
	t.Cleanup(func() { platformauth.SetWSDisconnectUser(nil) })
	return NewServices(deps, userRepo), userRepo, jwt, &signedOut
}

// Termination signs the person out only once HR's save has committed: a
// refresh between an early revocation and the commit would still find the
// login active and mint a token that outlives it.
func TestSyncEmployeeLoginStatus_SignsOutAfterTheSaveCommits(t *testing.T) {
	svc, userRepo, jwt, signedOut := terminationFixture(t,
		plugincaps.AccountEmployment{ID: "emp-a", CompanyID: "c1", EmploymentStatus: "active"},
	)
	ctx, hooks := db.ContextWithCommitHooks(tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"}))

	if err := svc.Users.SyncEmployeeLoginStatus(ctx, "emp-a", "terminated"); err != nil {
		t.Fatal(err)
	}
	if got := userRepo.usersByID["user-5"].Status; got != "inactive" {
		t.Fatalf("login = %q, want inactive (written in the save's transaction)", got)
	}
	if jwt.revokedUser != "" || len(*signedOut) != 0 {
		t.Fatalf("signed out before the commit: tokens of %q, connections %v", jwt.revokedUser, *signedOut)
	}
	hooks.Run()
	if jwt.revokedUser != "user-5" {
		t.Fatalf("tokens revoked for %q after the commit, want user-5", jwt.revokedUser)
	}
	if len(*signedOut) != 1 || (*signedOut)[0] != "user-5" {
		t.Fatalf("live connections closed for %v, want [user-5]", *signedOut)
	}
}

// Leaving one of two companies ends that company's roles and, after the
// commit, closes the person's live connections so none keeps working in the
// company they left.
func TestSyncEmployeeLoginStatus_LeavingOneCompanyClosesLiveConnections(t *testing.T) {
	svc, userRepo, jwt, signedOut := terminationFixture(t,
		plugincaps.AccountEmployment{ID: "emp-a", CompanyID: "c1", EmploymentStatus: "active"},
		plugincaps.AccountEmployment{ID: "emp-b", CompanyID: "c2", EmploymentStatus: "active"},
	)
	ctx, hooks := db.ContextWithCommitHooks(tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c2", UserID: "admin-1", Role: "tenant_admin"}))

	if err := svc.Users.SyncEmployeeLoginStatus(ctx, "emp-b", "terminated"); err != nil {
		t.Fatal(err)
	}
	if jwt.revokedUser != "" || len(*signedOut) != 0 {
		t.Fatal("signed out before the commit")
	}
	hooks.Run()
	if got := userRepo.usersByID["user-5"].Status; got != "active" {
		t.Fatalf("login = %q, want active: they still work in c1", got)
	}
	if jwt.revokedUser != "user-5" || len(*signedOut) != 1 {
		t.Fatalf("after the commit: tokens of %q revoked, connections closed %v", jwt.revokedUser, *signedOut)
	}
}
