package rbac

import (
	"context"
	"testing"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// user_roles keys the account by auth_user_id; the lookup must match the
// account and the role type, and nothing else.
func TestFindActiveUserRole_MatchesAccountAndRole(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{
		"id": "r-other-role", "auth_user_id": "u1", "tenant_id": "t1", "role_type": "cashier", "is_active": true,
	})
	repo.Seed("UserRole", map[string]any{
		"id": "r-other-user", "auth_user_id": "u2", "tenant_id": "t1", "role_type": "manager", "is_active": true,
	})
	repo.Seed("UserRole", map[string]any{
		"id": "r-match", "auth_user_id": "u1", "tenant_id": "t1", "role_type": "manager", "is_active": true,
	})
	svc := NewService(Deps{
		CRUD:  crud.NewCRUDPort(repo),
		Users: &fakeUserRepo{},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})

	row, err := svc.FindActiveUserRole(ctx, "u1", "t1", "", "manager")
	if err != nil {
		t.Fatal(err)
	}
	if row == nil || row["id"] != "r-match" {
		t.Fatalf("row = %#v, want r-match", row)
	}

	row, err = svc.FindActiveUserRole(ctx, "u1", "t1", "", "supervisor")
	if err != nil || row != nil {
		t.Fatalf("unassigned role: row=%#v err=%v", row, err)
	}
}

// A company-scoped lookup never returns the same role type held in another
// company (a role switch must not move the session there); tenant-wide rows match.
func TestFindActiveUserRole_CompanyScoped(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole", map[string]any{
		"id": "r-a", "auth_user_id": "u1", "tenant_id": "t1", "company_id": "cA", "role_type": "manager", "is_active": true,
	})
	repo.Seed("UserRole", map[string]any{
		"id": "r-admin", "auth_user_id": "u1", "tenant_id": "t1", "role_type": "tenant_admin", "is_active": true,
	})
	svc := NewService(Deps{
		CRUD:  crud.NewCRUDPort(repo),
		Users: &fakeUserRepo{},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})

	if row, err := svc.FindActiveUserRole(ctx, "u1", "t1", "cB", "manager"); err != nil || row != nil {
		t.Fatalf("other company: row=%#v err=%v", row, err)
	}
	if row, _ := svc.FindActiveUserRole(ctx, "u1", "t1", "cA", "manager"); row == nil || row["id"] != "r-a" {
		t.Fatalf("own company: row=%#v", row)
	}
	if row, _ := svc.FindActiveUserRole(ctx, "u1", "t1", "cB", "tenant_admin"); row == nil || row["id"] != "r-admin" {
		t.Fatalf("tenant-wide: row=%#v", row)
	}
}
