package rbac

import (
	"context"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func rbacSvcWithUserHooks(t *testing.T) (*Service, *stubUserRepo) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{
		users: map[string]*authtypes.User{
			"u1": {ID: "u1", TenantID: "t1", Status: "active"},
			"u2": {ID: "u2", TenantID: "t1", Status: "active"},
		},
		roles: map[string]*authrepo.ResolvedRoleIdentity{
			"u1": {RoleType: "manager"},
			"u2": {RoleType: "cashier"},
		},
	}
	port := crud.NewCRUDPort(repo)
	svc := NewService(Deps{
		CRUD: port,
		Users: &fakeUserRepo{
			findByID: func(_ context.Context, userID string) (*authtypes.User, error) {
				return userRepo.users[userID], nil
			},
			getResolvedRoleIdentity: func(_ context.Context, userID string) (*authrepo.ResolvedRoleIdentity, error) {
				return userRepo.roles[userID], nil
			},
		},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	return svc, userRepo
}

type stubUserRepo struct {
	users map[string]*authtypes.User
	roles map[string]*authrepo.ResolvedRoleIdentity
}

func TestRBACService_ValidateSecurityAction_VoidSale(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", Role: "manager"})
	res, err := svc.ValidateSecurityAction(ctx, authtypes.ValidateSecurityActionRequest{
		UserID: "u1", Action: "void_sale",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["allowed"] != true {
		t.Fatalf("res=%+v", res.Data)
	}
}

func TestRBACService_ValidateSecurityAction_CashierDenied(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u2", TenantID: "t1", Role: "cashier"})
	res, err := svc.ValidateSecurityAction(ctx, authtypes.ValidateSecurityActionRequest{
		UserID: "u2", Action: "void_sale",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["allowed"] == true {
		t.Fatalf("res=%+v", res.Data)
	}
}

func TestRBACService_BulkUpdateUserRoles(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "admin-1", TenantID: "t1", Role: "tenant_admin",
	})
	res, err := svc.BulkUpdateUserRoles(ctx, authtypes.BulkUpdateUserRolesRequest{
		Updates: []authtypes.UserRoleUpdate{{UserID: "u2", Role: "sales_rep"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success {
		t.Fatalf("res=%+v", res)
	}
}

func TestRBACService_ValidatePermission(t *testing.T) {
	svc, _ := rbacSvcWithUserHooks(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "admin"})
	res, err := svc.ValidatePermission(ctx, authtypes.ValidatePermissionRequest{
		Role: "admin", Resource: "product", Action: "view",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["is_allowed"] != true {
		t.Fatalf("res=%+v", res.Data)
	}
}

// A user with no role in the tenant is allowed nothing (the check fails
// closed instead of answering as a cashier).
func TestRBACService_ValidateSecurityAction_NoRoleDenied(t *testing.T) {
	svc, users := rbacSvcWithUserHooks(t)
	users.users["u3"] = &authtypes.User{ID: "u3", TenantID: "t1", Status: "active"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u3", TenantID: "t1"})
	res, err := svc.ValidateSecurityAction(ctx, authtypes.ValidateSecurityActionRequest{
		UserID: "u3", Action: "apply_discount",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["allowed"] == true {
		t.Fatalf("res=%+v", res.Data)
	}
}
