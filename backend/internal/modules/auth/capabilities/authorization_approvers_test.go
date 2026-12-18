package capabilities

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func TestAuthorizationPort_CountCompanyApprovers(t *testing.T) {
	role := func(id, user, company, roleType string, active bool) map[string]any {
		return map[string]any{"id": id, "auth_user_id": user, "tenant_id": "t1", "company_id": company, "role_type": roleType, "status": "active", "is_active": active}
	}
	user := func(id, status string) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "status": status}
	}
	tests := []struct {
		name  string
		roles []map[string]any
		users []map[string]any
		limit int
		want  int
	}{
		{
			name:  "only the owner: no other approver",
			roles: []map[string]any{role("r1", "owner-1", "c1", "owner", true), role("r2", "cash-1", "c1", "cashier", true)},
			users: []map[string]any{user("owner-1", "active"), user("cash-1", "active")},
			want:  0,
		},
		{
			name:  "owner and a manager",
			roles: []map[string]any{role("r1", "owner-1", "", "owner", true), role("r2", "mgr-1", "c1", "manager", true)},
			users: []map[string]any{user("owner-1", "active"), user("mgr-1", "active")},
			want:  1,
		},
		{
			name:  "manager of another company does not count",
			roles: []map[string]any{role("r1", "owner-1", "c1", "owner", true), role("r2", "mgr-2", "c2", "manager", true)},
			users: []map[string]any{user("owner-1", "active"), user("mgr-2", "active")},
			want:  0,
		},
		{
			name:  "deactivated manager and inactive role do not count",
			roles: []map[string]any{role("r1", "owner-1", "c1", "owner", true), role("r2", "mgr-1", "c1", "manager", true), role("r3", "mgr-3", "c1", "manager", false)},
			users: []map[string]any{user("owner-1", "active"), user("mgr-1", "inactive"), user("mgr-3", "active")},
			want:  0,
		},
		{
			name:  "counting stops at the limit",
			roles: []map[string]any{role("r1", "a", "c1", "owner", true), role("r2", "b", "c1", "manager", true), role("r3", "c", "c1", "manager", true)},
			users: []map[string]any{user("a", "active"), user("b", "active"), user("c", "active")},
			limit: 1,
			want:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("UserRole", tt.roles...)
			repo.Seed("User", tt.users...)
			port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner-1", Role: "owner"})
			got, err := plugincaps.CountCompanyApprovers(ctx, port, plugincaps.AuthorizeRequest{
				UserID: "owner-1", TenantID: "t1", CompanyID: "c1", Resource: "commission_entries", Action: "edit",
			}, tt.limit)
			if err != nil || got != tt.want {
				t.Fatalf("CountCompanyApprovers = %d, %v; want %d", got, err, tt.want)
			}
		})
	}
	if _, err := plugincaps.CountCompanyApprovers(context.Background(), authztest.DenyAll{}, plugincaps.AuthorizeRequest{TenantID: "t1", CompanyID: "c1"}, 2); err == nil {
		t.Fatal("a port without the extension must fail closed")
	}
}

type countingCRUDPort struct {
	plugincaps.CRUDPort
	userRoleReads atomic.Int32
	userReads     atomic.Int32
	roleReads     atomic.Int32
}

func (c *countingCRUDPort) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	switch entity {
	case "UserRole":
		c.userRoleReads.Add(1)
	case "User":
		c.userReads.Add(1)
	case "Role":
		c.roleReads.Add(1)
	}
	return c.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

type countingPermEngine struct {
	pluginkit.PermissionEngine
	limitChecks atomic.Int32
}

func (e *countingPermEngine) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	e.limitChecks.Add(1)
	return e.PermissionEngine.CheckPermissionWithLimits(ctx, resource, action)
}

func TestAuthorizationPort_CountCompanyApprovers_BatchesQueriesAndMemoizesRoles(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Role", map[string]any{
		"id": "custom-mgr-role", "tenant_id": "t1", "base_role_type": "manager",
	})
	repo.Seed("UserRole", map[string]any{
		"id": "r-owner", "auth_user_id": "owner-1", "tenant_id": "t1", "company_id": "c1",
		"role_type": "owner", "status": "active", "is_active": true,
	})
	repo.Seed("User", map[string]any{"id": "owner-1", "tenant_id": "t1", "status": "active"})

	// 80 cashiers (non-approvers): must not trigger any User queries.
	for i := 0; i < 80; i++ {
		uid := fmt.Sprintf("cashier-%d", i)
		repo.Seed("UserRole", map[string]any{
			"id": fmt.Sprintf("ur-c-%d", i), "auth_user_id": uid, "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true,
		})
		repo.Seed("User", map[string]any{"id": uid, "tenant_id": "t1", "status": "active"})
	}
	// 15 system managers (10 active, 5 inactive) + 5 custom-role managers inheriting base_role_type.
	for i := 0; i < 15; i++ {
		uid := fmt.Sprintf("mgr-%d", i)
		status := "active"
		if i >= 10 {
			status = "inactive"
		}
		repo.Seed("UserRole", map[string]any{
			"id": fmt.Sprintf("ur-m-%d", i), "auth_user_id": uid, "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true,
		})
		repo.Seed("User", map[string]any{"id": uid, "tenant_id": "t1", "status": status})
	}
	for i := 0; i < 5; i++ {
		uid := fmt.Sprintf("custom-mgr-%d", i)
		// Custom role without base_role_type on UserRole; uses manager role_type so default RBAC resolves while still inheriting Role.base_role_type.
		repo.Seed("UserRole", map[string]any{
			"id": fmt.Sprintf("ur-cm-%d", i), "auth_user_id": uid, "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "role_id": "custom-mgr-role", "status": "active", "is_active": true,
		})
		repo.Seed("User", map[string]any{"id": uid, "tenant_id": "t1", "status": "active"})
	}

	crudWrapper := &countingCRUDPort{CRUDPort: crud.NewCRUDPort(repo)}
	engineWrapper := &countingPermEngine{PermissionEngine: NewAuthcorePermissionEngine()}
	port := NewAuthorizationPort(crudWrapper, engineWrapper)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner-1", Role: "owner"})

	got, err := plugincaps.CountCompanyApprovers(ctx, port, plugincaps.AuthorizeRequest{
		UserID: "owner-1", TenantID: "t1", CompanyID: "c1", Resource: "commission_entries", Action: "edit",
	}, 50)
	if err != nil {
		t.Fatalf("CountCompanyApprovers error: %v", err)
	}
	if got != 15 {
		t.Fatalf("CountCompanyApprovers = %d, want 15 (10 active managers + 5 active custom-role managers)", got)
	}
	if ur := crudWrapper.userRoleReads.Load(); ur != 2 {
		t.Fatalf("expected 2 initial UserRole queries (tenant + company) and 0 per-user re-queries, got %d", ur)
	}
	if r := crudWrapper.roleReads.Load(); r != 1 {
		t.Fatalf("expected 1 batched Role query for custom roles, got %d", r)
	}
	if u := crudWrapper.userReads.Load(); u != 1 {
		t.Fatalf("expected 1 batched User query for approver candidates, got %d", u)
	}
	if checks := engineWrapper.limitChecks.Load(); checks != 3 {
		t.Fatalf("expected 3 memoized role permission checks (cashier, manager, custom-mgr-role), got %d", checks)
	}

	// Also verify zero User queries when only non-approver roles exist besides caller.
	onlyCashiers := testutil.NewMockEntityRepository()
	onlyCashiers.Seed("UserRole",
		map[string]any{"id": "r1", "auth_user_id": "owner-1", "tenant_id": "t1", "company_id": "c1", "role_type": "owner", "status": "active", "is_active": true},
		map[string]any{"id": "r2", "auth_user_id": "c1-user", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
		map[string]any{"id": "r3", "auth_user_id": "c2-user", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
	)
	cashierCRUD := &countingCRUDPort{CRUDPort: crud.NewCRUDPort(onlyCashiers)}
	cashierPort := NewAuthorizationPort(cashierCRUD, NewAuthcorePermissionEngine())
	zeroCount, err := plugincaps.CountCompanyApprovers(ctx, cashierPort, plugincaps.AuthorizeRequest{
		UserID: "owner-1", TenantID: "t1", CompanyID: "c1", Resource: "commission_entries", Action: "edit",
	}, 5)
	if err != nil || zeroCount != 0 {
		t.Fatalf("only cashiers: got %d, %v; want 0", zeroCount, err)
	}
	if u := cashierCRUD.userReads.Load(); u != 0 {
		t.Fatalf("expected 0 User queries when no role can approve, got %d", u)
	}
}
