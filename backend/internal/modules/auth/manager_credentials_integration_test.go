package auth

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_VerifyManagerCredentials_Success(t *testing.T) {
	res, err := verifyManagerWithEmployment(t, "active")
	if err != nil {
		t.Fatalf("VerifyManagerCredentials: %v", err)
	}
	if !res.Success || res.Data["verified"] != true {
		t.Fatalf("res=%+v", res)
	}
}

// As with a PIN, a manager who no longer works here approves nothing with
// their email and password either.
func TestServices_VerifyManagerCredentials_RefusesNonWorkingApprover(t *testing.T) {
	for _, status := range []string{"suspended", "on_leave", "terminated"} {
		if _, err := verifyManagerWithEmployment(t, status); !apperr.IsForbidden(err) {
			t.Errorf("%s approver: err = %v, want forbidden", status, err)
		}
	}
}

func verifyManagerWithEmployment(t *testing.T, employment string) (types.AuthActionResponse, error) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("mgr-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := &types.User{
		ID: "mgr-1", TenantID: "t1", Email: "mgr@example.com",
		PasswordHash: string(hash), Status: "active",
	}
	userRepo := &stubUserRepo{
		usersByEmail:  map[string]*types.User{"mgr@example.com": user},
		usersByID:     map[string]*types.User{"mgr-1": user},
		rolesByUserID: map[string]string{"mgr-1": "manager"},
	}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1",
		"employment_status": employment, "full_name": "Manager One",
	})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})

	return svc.Credentials.VerifyManagerCredentials(ctx, types.VerifyManagerCredentialsRequest{
		Email: "mgr@example.com", Password: "mgr-pass", CompanyID: "c1",
	})
}

func TestServices_VerifyManagerCredentials_CashierRejected(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("cash-pass"), bcrypt.DefaultCost)
	user := &types.User{
		ID: "c1", TenantID: "t1", Email: "cash@example.com",
		PasswordHash: string(hash), Status: "active",
	}
	userRepo := &stubUserRepo{
		usersByEmail:  map[string]*types.User{"cash@example.com": user},
		usersByID:     map[string]*types.User{"c1": user},
		rolesByUserID: map[string]string{"c1": "cashier"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository()), userRepo, jwtMgr), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "cashier"})

	_, err := svc.Credentials.VerifyManagerCredentials(ctx, types.VerifyManagerCredentialsRequest{
		Email: "cash@example.com", Password: "cash-pass",
	})
	if err == nil {
		t.Fatal("expected cashier to be rejected as approver")
	}
}

func TestServices_VerifyManagerCredentials_Validation(t *testing.T) {
	svc := NewServices(testDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository()), &stubUserRepo{}, nil), &stubUserRepo{})
	_, err := svc.Credentials.VerifyManagerCredentials(context.Background(), types.VerifyManagerCredentialsRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

// A member sets their first till PIN without a current one; once one is set,
// changing it needs it.
func TestServices_ChangeOwnPIN_FirstPINNeedsNoCurrentOne(t *testing.T) {
	user := &types.User{ID: "u-new", TenantID: "t1", Status: "active"}
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u-new": user}, rolesByUserID: map[string]string{"u-new": "cashier"}}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "e-new", "user_id": "u-new", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"})
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-new", EmployeeID: "e-new", Role: "cashier"})

	if err := svc.Credentials.ChangeOwnPIN(ctx, "", "4821"); err != nil {
		t.Fatalf("first PIN: %v", err)
	}
	stored, _ := repo.Get(ctx, "Employee", "e-new")
	if bcrypt.CompareHashAndPassword([]byte(stored["pos_pin_hash"].(string)), []byte("4821")) != nil {
		t.Fatal("the first PIN was not stored")
	}
	if err := svc.Credentials.ChangeOwnPIN(ctx, "", "9999"); apperr.HTTPStatus(err) != 422 {
		t.Fatalf("changing a set PIN without it: err = %v, want 422", err)
	}
	if err := svc.Credentials.ChangeOwnPIN(ctx, "4821", "9999"); err != nil {
		t.Fatalf("changing with the current PIN: %v", err)
	}
}
