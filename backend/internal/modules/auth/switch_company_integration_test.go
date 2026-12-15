package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_SwitchCompany_Success(t *testing.T) {
	user := &types.User{ID: "u1", TenantID: "t1", Email: "staff@example.com", Status: "active"}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{"u1": user},
		activeCompanyRoles: map[string][]string{
			"u1": {"c2"},
		},
		rolesByUserID:    map[string]string{"u1": "manager"},
		companyRoleTypes: map[string]string{"c2": "manager"},
		companyTenantIDs: map[string]string{"c2": "t1"},
	}
	entityRepo := testutil.NewMockEntityRepository()
	entityRepo.Seed("Company", map[string]any{"id": "c2", "tenant_id": "t1"})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(entityRepo), userRepo, jwtMgr), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager",
	})

	res, err := svc.Session.SwitchCompany(ctx, "c2")
	if err != nil {
		t.Fatalf("SwitchCompany: %v", err)
	}
	if res == nil || res.AccessToken == "" {
		t.Fatalf("res=%+v", res)
	}
}

func TestServices_SwitchCompany_DeniedWithoutAccess(t *testing.T) {
	user := &types.User{ID: "u1", TenantID: "t1", Status: "active"}
	userRepo := &stubUserRepo{
		usersByID:          map[string]*types.User{"u1": user},
		activeCompanyRoles: map[string][]string{"u1": {"c1"}},
		companyTenantIDs:   map[string]string{"c-other": "t1"},
	}
	entityRepo := testutil.NewMockEntityRepository()
	entityRepo.Seed("Company", map[string]any{"id": "c-other", "tenant_id": "t1"})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(entityRepo), userRepo, jwtMgr), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	_, err := svc.Session.SwitchCompany(ctx, "c-other")
	if err == nil {
		t.Fatal("expected forbidden without company access")
	}
}
