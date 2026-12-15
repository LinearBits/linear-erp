package rbac

import (
	"context"
	"os"
	"testing"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/setupadmin"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const testBootstrapTenantID = "3fe04af4-c111-55e1-950d-90b8d9fd3534"

func bootstrapCtx(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: testBootstrapTenantID,
		UserID:   userID,
		Role:     "setup_admin",
	})
}

func bootstrapSvcWithRoles(t *testing.T, roles []map[string]any) *Service {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	for _, row := range roles {
		if _, err := repo.Create(context.Background(), "UserRole", row); err != nil {
			t.Fatalf("seed role: %v", err)
		}
	}
	port := crud.NewCRUDPort(repo)
	return NewService(Deps{
		CRUD:  port,
		Users: &fakeUserRepo{findByID: activeUsersIn(testBootstrapTenantID)},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
}

func TestBootstrapAssignTenantAdmin_ZeroRoleSuccess(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")
	if !setupadmin.Enabled() {
		t.Fatal("env not configured for test")
	}

	svc := bootstrapSvcWithRoles(t, nil)
	ctx := bootstrapCtx("u1")
	res, err := svc.BootstrapAssignTenantAdmin(ctx, "u1")
	if err != nil {
		t.Fatalf("BootstrapAssignTenantAdmin: %v", err)
	}
	if !res.Success {
		t.Fatalf("res=%+v", res)
	}
}

func TestBootstrapAssignTenantAdmin_RejectsExistingRole(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")

	svc := bootstrapSvcWithRoles(t, []map[string]any{{
		"id": "r1", "auth_user_id": "u1", "tenant_id": testBootstrapTenantID,
		"role_type": "cashier", "is_active": true,
	}})
	ctx := bootstrapCtx("u1")
	_, err := svc.BootstrapAssignTenantAdmin(ctx, "u1")
	if err == nil {
		t.Fatal("expected error when user already has roles")
	}
}

func TestBootstrapAssignTenantAdmin_SelfOnly(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")

	svc := bootstrapSvcWithRoles(t, nil)
	ctx := bootstrapCtx("u1")
	_, err := svc.BootstrapAssignTenantAdmin(ctx, "u2")
	if err == nil {
		t.Fatal("expected self-only rejection")
	}
}

func TestBootstrapAssignTenantAdmin_BlockedInProduction(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "production")

	svc := bootstrapSvcWithRoles(t, nil)
	ctx := bootstrapCtx("u1")
	_, err := svc.BootstrapAssignTenantAdmin(ctx, "u1")
	if err == nil {
		t.Fatal("expected production block")
	}
}

func TestBootstrapAssignTenantAdmin_RejectsExistingTenantAdmin(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")

	svc := bootstrapSvcWithRoles(t, []map[string]any{{
		"id": "r1", "auth_user_id": "u1", "tenant_id": testBootstrapTenantID,
		"role_type": "tenant_admin", "is_active": true,
	}})
	ctx := bootstrapCtx("u1")
	_, err := svc.BootstrapAssignTenantAdmin(ctx, "u1")
	if err == nil {
		t.Fatal("expected rejection when tenant_admin already assigned")
	}
}

func TestBootstrapAssignTenantAdmin_ScopedTenantSuccess(t *testing.T) {
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	t.Setenv("APP_ENV", "development")

	svc := bootstrapSvcWithRoles(t, nil)
	ctx := bootstrapCtx("u1")
	_, err := svc.BootstrapAssignTenantAdmin(ctx, "u1")
	if err != nil {
		t.Fatalf("scoped tenant bootstrap: %v", err)
	}
	_ = os.Getenv("ALLOW_SETUP_ADMIN")
}
