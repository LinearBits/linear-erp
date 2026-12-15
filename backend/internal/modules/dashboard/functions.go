package dashboard

import (
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions registers all dashboard-related function handlers.
func RegisterFunctions(registry *functions.Registry, svc types.Service, cfg types.ConfigService) {
	// Home-dashboard reads follow the Dashboard route (dashboard:view). The
	// services then leave out, or refuse, what the caller may not view: sales
	// figures need sale:view (a stock clerk's dashboard shows no takings).
	functions.RegisterTyped(
		registry,
		"getDashboardData",
		svc.GetDashboardData,
		functions.WithPermission("dashboard", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getDashboardSales",
		svc.GetDashboardSales,
		functions.WithPermission("dashboard", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getKPIMetrics",
		svc.GetKPIMetrics,
		functions.WithPermission("dashboard", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// Shop landing tiles (sales today, open invoices, recent activity); never cached.
	functions.RegisterTyped(
		registry,
		"getShopDashboard",
		svc.GetShopDashboard,
		functions.WithPermission("dashboard", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getTopProducts",
		svc.GetTopProducts,
		functions.WithPermission("dashboard", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// The Reports page's figures follow its route (reports:view), not the home
	// dashboard's; the service also asks for sale:view.
	functions.RegisterTyped(
		registry,
		"getSalesAnalytics",
		svc.GetSalesAnalytics,
		functions.WithPermission("report", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	// Reads follow the tenant routes (DashboardDesigner → dashboard:view).
	// Writes change tenant/company/role dashboards for everyone, so they
	// need settings:configure, as the REST routes do.
	functions.RegisterTyped(registry, "listWidgetTypes", cfg.ListWidgetTypes,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "listDashboardTemplates", cfg.ListDashboardTemplates,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveDashboardTemplate", cfg.SaveDashboardTemplate,
		functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "saveWidgetInstance", cfg.SaveWidgetInstance,
		functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "deleteWidgetInstance", cfg.DeleteWidgetInstance,
		functions.WithPermission("settings", plugincaps.ActionConfigure))
	functions.RegisterTyped(registry, "listWidgetInstances", cfg.ListWidgetInstances,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "resolveDashboardForUser", cfg.ResolveDashboardForUser,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "queryWidgetData", cfg.QueryWidgetData,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "queryWidgetsData", cfg.QueryWidgetsData,
		functions.WithPermission("dashboard", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "assignDashboardToRole", cfg.AssignDashboardToRole,
		functions.WithPermission("settings", plugincaps.ActionConfigure))
}
