package rbac

import (
	"context"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func rbacSvcWithRepo(t *testing.T) (*Service, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	svc := NewService(Deps{
		CRUD:  port,
		Users: &fakeUserRepo{findByID: activeUsersIn("t1")},
		TxMgr: testutil.NoOpTxManager{},
		RateLimiter: fakeRateLimiter{allow: func(context.Context, string, int, time.Duration) (bool, error) {
			return true, nil
		}},
		Audit: platformaudit.NullWriter{},
	})
	return svc, repo
}

func TestCreateCustomRole_Success(t *testing.T) {
	svc, _ := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})

	out, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{
		Name:         "Store Lead",
		BaseRoleType: "manager",
		Permissions: []authtypes.CustomRolePermissionEntry{
			{Resource: "sale", Action: "view", Granted: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RoleID == "" || out.Name != "Store Lead" {
		t.Fatalf("out=%+v", out)
	}
}

// The base role is stored lower-cased: sign-in and the policy lookups compare
// roles.base_role_type with the canonical role names.
func TestCreateCustomRole_StoresCanonicalBaseRoleType(t *testing.T) {
	svc, repo := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin",
	})

	out, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{Name: "Store Lead", BaseRoleType: " Manager "})
	if err != nil {
		t.Fatal(err)
	}
	role, err := repo.Get(ctx, "Role", out.RoleID)
	if err != nil {
		t.Fatal(err)
	}
	if role["base_role_type"] != "manager" || out.BaseRoleType != "manager" {
		t.Fatalf("base_role_type stored %q, returned %q; want manager", role["base_role_type"], out.BaseRoleType)
	}
}

func TestCreateCustomRole_ValidationErrors(t *testing.T) {
	svc, _ := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"})
	_, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{BaseRoleType: "manager"})
	if err == nil {
		t.Fatal("expected name required")
	}
}

func TestCreateCustomRole_RejectsUnknownAndEqualPrivilegeBase(t *testing.T) {
	svc, _ := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "tenant_admin",
	})
	for _, baseRoleType := range []string{"invented_role", "tenant_admin"} {
		if _, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{
			Name: "Invalid", BaseRoleType: baseRoleType,
		}); err == nil {
			t.Fatalf("expected base role %q to be rejected", baseRoleType)
		}
	}
}
