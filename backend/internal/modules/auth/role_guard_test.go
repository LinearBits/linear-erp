package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/rbac"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestRoleGenericWriteCannotGrantPermissions(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)),
		userRepo,
	)
	ctx := context.Background()
	if _, err := repo.Create(ctx, "Role", map[string]any{
		"id": "role-1", "name": "Cashier", "is_system_role": false,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RoleCRUD.Create(ctx, map[string]any{
		"name": "Planted", "permissions": []any{map[string]any{"resource": "user", "action": "admin"}},
	}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.RoleCRUD.Update(ctx, "role-1", map[string]any{
		"permissions": []any{map[string]any{"resource": "user", "action": "admin"}},
	}); err == nil {
		t.Fatal("a generic permissions update must be refused")
	}
	if _, err := svc.RoleCRUD.Update(ctx, "role-1", map[string]any{"is_system_role": true}); err == nil {
		t.Fatal("a generic system-role update must be refused")
	}
	for field, value := range map[string]any{
		"data_scope": "all", "field_permissions": map[string]any{"employee": map[string]any{"salary": true}},
		"restrictions": map[string]any{},
	} {
		if _, err := svc.RoleCRUD.Update(ctx, "role-1", map[string]any{field: value}); !apperr.IsForbidden(err) {
			t.Fatalf("a generic %s update: err = %v, want forbidden", field, err)
		}
	}
	updated, err := svc.RoleCRUD.Update(ctx, "role-1", map[string]any{"name": "Floor lead"})
	if err != nil {
		t.Fatalf("attribute update: %v", err)
	}
	if updated["name"] != "Floor lead" {
		t.Fatalf("name = %#v", updated["name"])
	}
	if err := svc.RoleCRUD.Delete(ctx, "role-1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	row, err := repo.Get(ctx, "Role", "role-1")
	if err != nil {
		t.Fatal(err)
	}
	if row["is_system_role"] == true {
		t.Fatal("system-role flag was stored")
	}
	if _, ok := row["permissions"]; ok {
		t.Fatal("permissions were stored on the role")
	}
}

// A generic save, archive or restore of a role is held to the rules of
// updateCustomRolePermissions: a custom role of the caller's company, ranked
// below them. A company admin cannot rename a role at their own rank, nor their
// own role.
func TestRoleGenericWriteIsHeldToTheCallersRank(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{}
	svc := NewServices(
		testDeps(crud.NewCRUDPort(repo), userRepo, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)),
		userRepo,
	)
	for _, role := range []map[string]any{
		{"id": "role-clerk", "tenant_id": "t1", "company_id": "c1", "name": "Clerk", "base_role_type": "cashier", "is_system_role": false},
		{"id": "role-peer", "tenant_id": "t1", "company_id": "c1", "name": "Deputy", "base_role_type": "company_admin", "is_system_role": false},
		{"id": "role-other", "tenant_id": "t1", "company_id": "c2", "name": "Clerk", "base_role_type": "cashier", "is_system_role": false},
	} {
		if _, err := repo.Create(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}), "Role", role); err != nil {
			t.Fatal(err)
		}
	}
	as := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
	}
	rename := func() map[string]any { return map[string]any{"name": "Renamed"} }

	if _, err := svc.RoleCRUD.Update(as("company_admin"), "role-clerk", rename()); err != nil {
		t.Fatalf("company admin renaming a role below them: %v", err)
	}
	if _, err := svc.RoleCRUD.Update(as("company_admin"), "role-peer", rename()); !apperr.IsForbidden(err) {
		t.Fatalf("company admin renaming a role at their rank: %v", err)
	}
	if _, err := svc.RoleCRUD.Update(as("company_admin"), "role-other", rename()); err == nil {
		t.Fatal("company admin changing another company's role must be refused")
	}
	// Archive and restore check the row they wrote, archived or not.
	archived := func(base string) map[string]any {
		return map[string]any{"id": "r", "tenant_id": "t1", "company_id": "c1", "base_role_type": base, "archived": true}
	}
	if err := rbac.RequireRoleManageable(as("company_admin"), archived("company_admin")); !apperr.IsForbidden(err) {
		t.Fatalf("company admin archiving a role at their rank: %v", err)
	}
	if err := rbac.RequireRoleManageable(as("company_admin"), archived("cashier")); err != nil {
		t.Fatalf("company admin archiving a role below them: %v", err)
	}
	if _, err := svc.RoleCRUD.Update(as("tenant_admin"), "role-peer", rename()); err != nil {
		t.Fatalf("workspace owner: %v", err)
	}
}
