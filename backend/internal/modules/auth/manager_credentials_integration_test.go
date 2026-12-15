package auth

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_VerifyManagerCredentials_Success(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("mgr-pass"), bcrypt.DefaultCost)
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
		"employment_status": "active", "full_name": "Manager One",
	})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "cashier-1", Role: "cashier",
	})

	res, err := svc.Credentials.VerifyManagerCredentials(ctx, types.VerifyManagerCredentialsRequest{
		Email: "mgr@example.com", Password: "mgr-pass", CompanyID: "c1",
	})
	if err != nil {
		t.Fatalf("VerifyManagerCredentials: %v", err)
	}
	if !res.Success || res.Data["verified"] != true {
		t.Fatalf("res=%+v", res)
	}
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
