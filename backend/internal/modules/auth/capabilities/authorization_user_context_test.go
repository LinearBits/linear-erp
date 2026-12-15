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

// A system job that acts for a user (a scheduled workflow run acting for its
// owner) gets a context carrying that user's own role, so every context-scoped
// check evaluates the user: permission, data scope and field permissions.
func TestNewAuthorizationPort_ContextForUser(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{"id": "ur-mgr", "auth_user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1", "role_type": "manager", "status": "active", "is_active": true},
		map[string]any{"id": "ur-cash", "auth_user_id": "cash-1", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
	)
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	req := func(user string) plugincaps.AuthorizeRequest {
		return plugincaps.AuthorizeRequest{UserID: user, TenantID: "t1", CompanyID: "c1"}
	}

	if err := port.CheckPermission(system, "vendor", plugincaps.ActionDelete); err == nil {
		t.Fatal("the system context itself holds no permission")
	}
	managerCtx, err := plugincaps.ContextForUser(system, port, req("mgr-1"))
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	if scope := tenant.FromContext(managerCtx); scope.UserID != "mgr-1" || scope.Role != "manager" || scope.TenantID != "t1" || scope.CompanyID != "c1" {
		t.Fatalf("the context must carry the user's own role in the company, got %+v", scope)
	}
	if err := port.CheckPermission(managerCtx, "customer", plugincaps.ActionView); err != nil {
		t.Fatalf("checks made with the user's context evaluate the user: %v", err)
	}

	cashierCtx, err := plugincaps.ContextForUser(system, port, req("cash-1"))
	if err != nil {
		t.Fatalf("cashier: %v", err)
	}
	if err := port.CheckPermission(cashierCtx, "vendor", plugincaps.ActionDelete); err == nil {
		t.Fatal("a cashier's context must not delete vendors")
	}
	// A cashier's data scope is their own records on the entities that carry one.
	if filters := port.ApplyDataScopeToFilters(cashierCtx, "Invoice", map[string]any{}); filters["created_by"] != "cash-1" {
		t.Fatalf("the data scope must be the user's own, got %#v", filters)
	}

	if _, err := plugincaps.ContextForUser(system, port, req("stranger")); err == nil {
		t.Fatal("a user with no role in the tenant must not get a context")
	}
	if _, err := plugincaps.ContextForUser(system, port, req("")); err == nil {
		t.Fatal("a user is required")
	}
	if _, err := plugincaps.ContextForUser(system, authztest.DenyAll{}, req("mgr-1")); err == nil {
		t.Fatal("a port without the extension must fail closed")
	}
}
