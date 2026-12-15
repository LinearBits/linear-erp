package dashboard

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var dashboardManifest = pluginkit.New("dashboard").
	Title("Dashboard").
	Description("KPI widgets, sales charts and top-product metrics for the home dashboard.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Requires(
		pluginkit.Capability(plugincaps.CapReportsGeneration),
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		pluginkit.Capability(plugincaps.CapCustomerLookup),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapSalesLookup),
		// The figures are computed by the modules owning the rows.
		pluginkit.Capability(plugincaps.CapSalesReporting),
		pluginkit.Capability(plugincaps.CapFinanceDocuments),
		pluginkit.Capability(plugincaps.CapInventoryLowStock),
		pluginkit.Capability(plugincaps.CapCatalogProductReads),
	).
	Perm("dashboard", "view").
	Perm("report", "view").
	Perm("settings", "configure").
	Perm("widget_builder", "view").
	Functions(
		"assignDashboardToRole",
		"deleteWidgetInstance",
		"getDashboardData",
		"getDashboardSales",
		"getKPIMetrics",
		"getSalesAnalytics",
		"getShopDashboard",
		"getTopProducts",
		"listDashboardTemplates",
		"listReportDatasets",
		"listReportFieldValues",
		"listWidgetInstances",
		"listWidgetTypes",
		"queryWidgetData",
		"queryWidgetsData",
		"resolveDashboardForUser",
		"runReport",
		"saveDashboardTemplate",
		"saveWidgetInstance",
	).
	Build()

func (m *DashboardModule) Manifest() pluginkit.Manifest { return dashboardManifest }

var _ pluginkit.Plugin = (*DashboardModule)(nil)
