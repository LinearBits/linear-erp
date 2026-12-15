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

// An approver's refund limit is read from the approver's own role, never the
// caller's: a supervisor approving from an admin session keeps the 500 limit.
func TestNewAuthorizationPort_RoleLimitsForUser(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{"id": "ur-sup", "auth_user_id": "sup-1", "tenant_id": "t1", "company_id": "c1", "role_type": "supervisor", "status": "active", "is_active": true},
		map[string]any{"id": "ur-mgr", "auth_user_id": "mgr-1", "tenant_id": "t1", "company_id": "c1", "role_type": "manager", "status": "active", "is_active": true},
		map[string]any{"id": "ur-cash", "auth_user_id": "cash-1", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active", "is_active": true},
	)
	port := NewAuthorizationPort(crud.NewCRUDPort(repo), NewAuthcorePermissionEngine())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"})
	req := func(user string) plugincaps.AuthorizeRequest {
		return plugincaps.AuthorizeRequest{UserID: user, TenantID: "t1", CompanyID: "c1", Resource: "return", Action: "create"}
	}

	sup, err := plugincaps.RoleLimitsForUser(ctx, port, req("sup-1"))
	if err != nil {
		t.Fatalf("supervisor: %v", err)
	}
	if !sup.CanRefund || sup.MaxRefundAmount != 500 {
		t.Fatalf("supervisor limits %+v, want CanRefund with a 500 limit", sup)
	}
	mgr, err := plugincaps.RoleLimitsForUser(ctx, port, req("mgr-1"))
	if err != nil || !mgr.CanRefund || mgr.MaxRefundAmount != 0 {
		t.Fatalf("manager limits %+v err %v, want unlimited refunds", mgr, err)
	}
	if cash, err := plugincaps.RoleLimitsForUser(ctx, port, req("cash-1")); err == nil && cash.CanRefund {
		t.Fatalf("cashier may refund: %+v", cash)
	}
	if _, err := plugincaps.RoleLimitsForUser(ctx, port, req("stranger")); err == nil {
		t.Fatal("a user with no role in the tenant resolved limits")
	}
	if _, err := plugincaps.RoleLimitsForUser(ctx, authztest.DenyAll{}, req("sup-1")); err == nil {
		t.Fatal("a port without the extension must fail closed")
	}
}
