package dashboard

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubDashboardSvc struct{}

func (stubDashboardSvc) GetDashboardData(ctx context.Context, req types.DashboardRequest) (types.DashboardDataResponse, error) {
	return types.DashboardDataResponse{Metrics: map[string]any{"ok": true}}, nil
}

func (stubDashboardSvc) GetDashboardSales(ctx context.Context, req types.DashboardRequest) (types.DashboardSalesResponse, error) {
	return types.DashboardSalesResponse{}, nil
}

func (stubDashboardSvc) GetKPIMetrics(ctx context.Context, req types.DashboardRequest) (types.KPIMetricsResponse, error) {
	return types.KPIMetricsResponse{}, nil
}

func (stubDashboardSvc) GetTopProducts(ctx context.Context, req types.DashboardRequest) (types.TopProductsResponse, error) {
	return types.TopProductsResponse{}, nil
}

func (stubDashboardSvc) GetShopDashboard(ctx context.Context, req types.ShopDashboardRequest) (types.ShopDashboardResponse, error) {
	return types.ShopDashboardResponse{}, nil
}

func (stubDashboardSvc) GetSalesAnalytics(ctx context.Context, req types.SalesAnalyticsRequest) (types.SalesAnalyticsResponse, error) {
	return types.SalesAnalyticsResponse{}, nil
}

type stubConfigSvc struct{}

func (stubConfigSvc) ListWidgetTypes(context.Context, types.ListWidgetTypesRequest) (types.ListWidgetTypesResponse, error) {
	return types.ListWidgetTypesResponse{}, nil
}
func (stubConfigSvc) ListDashboardTemplates(context.Context, types.ListDashboardTemplatesRequest) (types.ListDashboardTemplatesResponse, error) {
	return types.ListDashboardTemplatesResponse{}, nil
}
func (stubConfigSvc) SaveDashboardTemplate(context.Context, types.SaveDashboardTemplateRequest) (types.SaveDashboardTemplateResponse, error) {
	return types.SaveDashboardTemplateResponse{}, nil
}
func (stubConfigSvc) SaveWidgetInstance(context.Context, types.SaveWidgetInstanceRequest) (types.SaveWidgetInstanceResponse, error) {
	return types.SaveWidgetInstanceResponse{}, nil
}
func (stubConfigSvc) DeleteWidgetInstance(context.Context, types.DeleteWidgetInstanceRequest) (types.DeleteWidgetInstanceResponse, error) {
	return types.DeleteWidgetInstanceResponse{}, nil
}
func (stubConfigSvc) ListWidgetInstances(context.Context, types.ListWidgetInstancesRequest) (types.ListWidgetInstancesResponse, error) {
	return types.ListWidgetInstancesResponse{}, nil
}
func (stubConfigSvc) ResolveDashboardForUser(context.Context, types.ResolveDashboardRequest) (types.ResolveDashboardResponse, error) {
	return types.ResolveDashboardResponse{}, nil
}
func (stubConfigSvc) QueryWidgetData(context.Context, types.QueryWidgetDataRequest) (types.QueryWidgetDataResponse, error) {
	return types.QueryWidgetDataResponse{}, nil
}
func (stubConfigSvc) QueryWidgetsData(context.Context, types.QueryWidgetsDataRequest) (types.QueryWidgetsDataResponse, error) {
	return types.QueryWidgetsDataResponse{}, nil
}
func (stubConfigSvc) AssignDashboardToRole(context.Context, types.AssignDashboardToRoleRequest) (types.AssignDashboardToRoleResponse, error) {
	return types.AssignDashboardToRoleResponse{}, nil
}

func TestRegisterFunctions_DashboardWritesNeedConfigure(t *testing.T) {
	t.Parallel()
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDashboardSvc{}, stubConfigSvc{})
	for _, name := range []string{"saveDashboardTemplate", "saveWidgetInstance", "deleteWidgetInstance", "assignDashboardToRole"} {
		perm, ok := reg.GetPermission(name)
		if !ok || perm.Resource != "settings" || perm.Action != string(plugincaps.ActionConfigure) {
			t.Errorf("%s permission = %+v, want settings:configure", name, perm)
		}
	}
}

func TestRegisterFunctions_DashboardReadsNeedDashboardView(t *testing.T) {
	t.Parallel()
	reg := functions.NewRegistry()
	RegisterFunctions(reg, stubDashboardSvc{}, stubConfigSvc{})
	for _, name := range []string{
		"getDashboardData",
		"getDashboardSales",
		"getKPIMetrics",
		"getTopProducts",
		"queryWidgetData",
		"queryWidgetsData",
		"listWidgetTypes",
		"listDashboardTemplates",
		"listWidgetInstances",
		"resolveDashboardForUser",
	} {
		perm, ok := reg.GetPermission(name)
		if !ok || perm.Resource != "dashboard" || perm.Action != string(plugincaps.ActionView) {
			t.Errorf("%s permission = %+v, want dashboard:view", name, perm)
		}
	}
	// The Reports page's figures follow the Reports route.
	if perm, ok := reg.GetPermission("getSalesAnalytics"); !ok || perm.Resource != "report" || perm.Action != string(plugincaps.ActionView) {
		t.Errorf("getSalesAnalytics permission = %+v, want report:view", perm)
	}
}
