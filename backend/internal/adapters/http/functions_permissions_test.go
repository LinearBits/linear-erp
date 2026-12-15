package http

import (
	"context"
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// testAuthorizationPort is a minimal plugincaps.AuthorizationPort backed
// directly by platform/authcore's context-scoped RBAC resolution, used only
// so these unit tests can exercise real allow/deny decisions without pulling
// in the auth module (which would create an import cycle back into
// adapters/http via its handler wiring).
type testAuthorizationPort struct{}

func (testAuthorizationPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := platformauth.CheckPermission(ctx, req.Resource, platformauth.Action(req.Action)); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (testAuthorizationPort) CheckPermission(ctx context.Context, resource, action string) error {
	return platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (testAuthorizationPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	limits, err := platformauth.CheckPermissionWithLimits(ctx, resource, platformauth.Action(action))
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{
		MaxDiscountPercent: limits.MaxDiscountPercent,
		CanVoidSale:        limits.CanVoidSale,
		CanRefund:          limits.CanRefund,
		MaxRefundAmount:    limits.MaxRefundAmount,
		CanAdjustStock:     limits.CanAdjustStock,
		MaxStockAdjustment: limits.MaxStockAdjustment,
		CanApproveOrders:   limits.CanApproveOrders,
		CanManageUsers:     limits.CanManageUsers,
		CanExportData:      limits.CanExportData,
		CanConfigureSystem: limits.CanConfigureSystem,
	}, nil
}

func (testAuthorizationPort) GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error) {
	return nil, nil
}

func (testAuthorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (testAuthorizationPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (testAuthorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (testAuthorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

var testAuthz plugincaps.AuthorizationPort = testAuthorizationPort{}

func TestEnsureFunctionPermission_UnknownFunction(t *testing.T) {
	reg := functions.NewRegistry()
	ctx := context.Background()
	// Strict mode is now unconditional — unregistered functions are always denied.
	t.Run("always_deny", func(t *testing.T) {
		if err := ensureFunctionPermission(ctx, testAuthz, reg, "notInRegistry"); err == nil {
			t.Fatal("expected forbidden for unregistered function")
		}
	})
}

func TestEnsureFunctionPermission_AllowAll_Functions(t *testing.T) {
	// Functions explicitly marked allowAll:true must pass without a permission check.
	reg := functions.NewRegistry()
	for _, fn := range []string{"get_session", "get_session_summary", "get_open_sessions", "get_register", "getRegister", "heartbeat", "getEntitySchema"} {
		reg.RegisterFunc(fn, nil, functions.WithAllowAll())
	}

	ctx := context.Background() // no role in context
	for _, fn := range []string{"get_session", "get_session_summary", "get_open_sessions", "get_register", "getRegister", "heartbeat", "getEntitySchema"} {
		fn := fn
		t.Run(fn, func(t *testing.T) {
			if err := ensureFunctionPermission(ctx, testAuthz, reg, fn); err != nil {
				t.Fatalf("allowAll function %q: expected nil, got %v", fn, err)
			}
		})
	}
}

func TestEnsureFunctionPermission_TenantAdmin_Allowed(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("adjustStock", nil, functions.WithPermission("stocklevel", platformauth.ActionEdit))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "tenant_admin",
	})
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "adjustStock"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureFunctionPermission_Viewer_Denied(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("adjustStock", nil, functions.WithPermission("stocklevel", platformauth.ActionEdit))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "viewer",
	})
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "adjustStock"); err == nil {
		t.Fatal("expected forbidden")
	}
}

func TestEnsureFunctionPermission_Unauthenticated(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("adjustStock", nil, functions.WithPermission("stocklevel", platformauth.ActionEdit))

	if err := ensureFunctionPermission(context.Background(), testAuthz, reg, "adjustStock"); err == nil {
		t.Fatal("expected error without role")
	}
}

func TestEnsureFunctionPermission_Cashier_PosInitData(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("getPosInitData", nil, functions.WithPermission("pos", platformauth.ActionView))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "cashier",
	})
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "getPosInitData"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureFunctionPermission_Manager_ResolveDashboard(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("resolveDashboardForUser", nil, functions.WithPermission("dashboard", platformauth.ActionView))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "manager",
	})
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "resolveDashboardForUser"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureFunctionPermission_Manager_DashboardDesignerFunctions(t *testing.T) {
	reg := functions.NewRegistry()
	for _, fn := range []string{
		"listDashboardTemplates",
		"saveDashboardTemplate",
		"assignDashboardToRole",
		"listWidgetInstances",
		"listWidgetTypes",
		"deleteWidgetInstance",
	} {
		reg.RegisterFunc(fn, nil, functions.WithPermission("dashboard", platformauth.ActionView))
	}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "manager",
	})
	for _, fn := range []string{
		"listDashboardTemplates",
		"saveDashboardTemplate",
		"assignDashboardToRole",
		"listWidgetInstances",
		"listWidgetTypes",
		"deleteWidgetInstance",
	} {
		fn := fn
		t.Run(fn, func(t *testing.T) {
			if err := ensureFunctionPermission(ctx, testAuthz, reg, fn); err != nil {
				t.Fatalf("manager should pass dashboard:view for %q: %v", fn, err)
			}
		})
	}
}

func TestEnsureFunctionPermission_Manager_WidgetBuilderFunctions(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("saveWidgetInstance", nil, functions.WithPermission("widget_builder", platformauth.ActionView))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "manager",
	})
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "saveWidgetInstance"); err != nil {
		t.Fatalf("manager should pass widget_builder:view for saveWidgetInstance: %v", err)
	}
}

func TestEnsureFunctionPermission_CustomerDeniedDataFunctions(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("listCustomers", nil, functions.WithPermission("customer", platformauth.ActionView))
	reg.RegisterFunc("getRecentSales", nil, functions.WithPermission("sale", platformauth.ActionView))
	reg.RegisterFunc("listPlugins", nil, functions.WithPermission("plugins", platformauth.ActionView))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "u1", Role: "customer", CustomerID: "cust-1",
	})
	for _, fn := range []string{"listCustomers", "getRecentSales"} {
		if err := ensureFunctionPermission(ctx, testAuthz, reg, fn); err == nil {
			t.Fatalf("%s: customer must not reach unscoped data functions", fn)
		}
	}
	if err := ensureFunctionPermission(ctx, testAuthz, reg, "listPlugins"); err != nil {
		t.Fatalf("shell function denied: %v", err)
	}
}
