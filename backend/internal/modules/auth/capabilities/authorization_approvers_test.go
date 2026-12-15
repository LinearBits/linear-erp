package capabilities

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
