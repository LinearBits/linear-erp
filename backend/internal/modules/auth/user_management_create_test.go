package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_CreateUserWithDetails_GivenPassword(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	userRepo := &stubUserRepo{companyTenantIDs: map[string]string{"c1": "t1"}}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)

	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "platform_admin",
		UserID:    "admin-1",
	})

	req := types.CreateUserWithDetailsRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		Email:     "newuser@example.com",
		Password:  "StrongPassword123!",
		FullName:  "New User",
		Role:      "read_only",
	}

	user, err := svc.Users.CreateUserWithDetails(ctx, req)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if user == nil {
		t.Fatal("expected user to be returned")
	}
	if user.Email != "newuser@example.com" {
		t.Errorf("expected email newuser@example.com, got %q", user.Email)
	}
	if user.TenantID != "t1" {
		t.Errorf("expected tenant t1, got %q", user.TenantID)
	}
}

func TestServices_CreateUserWithDetails(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	userRepo := &stubUserRepo{companyTenantIDs: map[string]string{"c1": "t1"}}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)

	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "platform_admin",
		UserID:    "admin-1",
	})

	req := types.CreateUserWithDetailsRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		Email:     "detailsuser@example.com",
		FullName:  "Details User",
		Role:      "read_only",
		Position:  "Manager",
	}

	user, err := svc.Users.CreateUserWithDetails(ctx, req)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if user == nil {
		t.Fatal("expected user to be returned")
	}
	if user.Email != "detailsuser@example.com" {
		t.Errorf("expected email detailsuser@example.com, got %q", user.Email)
	}
	if user.Position != "Manager" {
		t.Errorf("expected position Manager, got %q", user.Position)
	}
}

func TestServices_CreateUser_SetupAdminBootstrap(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{companyTenantIDs: map[string]string{"c1": "t1"}}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)

	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		SignupMode: tenant.SignupModeTenantBootstrap,
	})

	user, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		Email:    "setup@example.com",
		Password: "StrongPassword123!",
		FullName: "Setup User",
		Role:     "setup_admin",
	})
	if err != nil {
		t.Fatalf("expected no error for setup_admin bootstrap, got: %v", err)
	}
	if user == nil {
		t.Fatal("expected user to be returned")
	}
	if user.Email != "setup@example.com" {
		t.Errorf("expected email setup@example.com, got %q", user.Email)
	}
	if user.TenantID != "" {
		t.Errorf("expected empty tenant for bootstrap setup_admin, got %q", user.TenantID)
	}
}

// Sign-in looks accounts up by the lower-cased address, so an address typed
// with capitals must be stored lower-cased or the account can never sign in.
func TestServices_CreateUserWithDetails_StoresLowerCasedEmail(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	userRepo := &stubUserRepo{companyTenantIDs: map[string]string{"c1": "t1"}}
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret", 0)), userRepo, WithAuthTokenStore(newMemoryAuthTokenStore()))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "platform_admin", UserID: "admin-1",
	})

	user, err := svc.Users.CreateUserWithDetails(ctx, types.CreateUserWithDetailsRequest{
		TenantID: "t1", CompanyID: "c1", Email: " Jane.Doe@Example.COM ", Password: "StrongPassword123!",
		FullName: "Jane Doe", Role: "read_only",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if user.Email != "jane.doe@example.com" {
		t.Fatalf("stored email = %q, want jane.doe@example.com", user.Email)
	}
	if _, err := userRepo.FindByEmail(ctx, "jane.doe@example.com"); err != nil {
		t.Fatalf("the address sign-in looks up is not found: %v", err)
	}

	// The same address in another case is the same account.
	if _, err := svc.Users.CreateUserWithDetails(ctx, types.CreateUserWithDetailsRequest{
		TenantID: "t1", CompanyID: "c1", Email: "JANE.DOE@example.com", Password: "StrongPassword123!",
		FullName: "Jane Doe", Role: "read_only",
	}); !errors.Is(err, types.ErrEmailTaken) {
		t.Fatalf("duplicate in another case: want ErrEmailTaken, got %v", err)
	}

	updated, err := svc.Users.UpdateUser(ctx, user.ID, types.UpdateUserRequest{Email: "Jane.Smith@Example.com"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Email != "jane.smith@example.com" {
		t.Fatalf("updated email = %q, want jane.smith@example.com", updated.Email)
	}
}

// A new employee's POS role is the one the editor sent; "No POS Access" (an
// empty pos_role) used to be replaced by the system role, which made a
// back-office manager a till manager. Only a request that sends no pos_role
// falls back to the system role.
func TestServices_CreateUserWithDetails_NoPOSAccessGrantsNoPOSRole(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	userRepo := &stubUserRepo{companyTenantIDs: map[string]string{"c1": "t1"}}
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret", 0)), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "platform_admin", UserID: "admin-1"})

	posRoleOf := func(email string, posRole *string) string {
		t.Helper()
		if _, err := svc.Users.CreateUserWithDetails(ctx, types.CreateUserWithDetailsRequest{
			TenantID: "t1", CompanyID: "c1", Email: email, Password: "StrongPassword123!", FullName: "New User",
			Role: "manager", RoleType: "manager", PosRole: posRole,
		}); err != nil {
			t.Fatalf("create %s: %v", email, err)
		}
		rows, _, err := repo.List(ctx, "Employee", map[string]any{"email": email}, 5, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("employee of %s: %v, %v", email, rows, err)
		}
		role, _ := rows[0]["pos_role"].(string)
		return role
	}
	none := ""
	if got := posRoleOf("no-pos@example.com", &none); got != "" {
		t.Fatalf("pos_role with No POS Access = %q, want none", got)
	}
	if got := posRoleOf("default-pos@example.com", nil); got != "manager" {
		t.Fatalf("pos_role when none was sent = %q, want the system role", got)
	}
}
