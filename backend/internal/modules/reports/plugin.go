package reports

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var reportsManifest = pluginkit.New("reports").
	Title("Reports").
	Description("Scheduled and on-demand business reports with configurable filters and layouts.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	PermSet("report", "view", "create", "edit", "delete", "export").
	Perm("invoice", "view").
	Perm("journalentry", "view").
	Perm("budget", "view").
	Perm("inventory_reports", "view").
	Provides(pluginkit.Capability(plugincaps.CapReportsGeneration)).
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapBudgeting),
		// Consolidated statements check their reader in every company they add up.
		pluginkit.Capability(plugincaps.CapCompanyActing),
		pluginkit.Capability(plugincaps.CapCatalogLookup),
		// The collections worklist names the customers it lists.
		pluginkit.Capability(plugincaps.CapCustomerLookup),
		pluginkit.Capability(plugincaps.CapFinanceLookup),
		pluginkit.Capability(plugincaps.CapInventoryLookup),
	).
	PermSet("taxreport", "view", "create").
	Functions(
		"getTrialBalance",
		"getBalanceSheet",
		"getProfitLoss",
		"getProfitLossByCostCenter",
		"getConsolidatedStatements",
		"getCashFlow",
		"getCashForecast",
		"getCollectionsWorklist",
		"getBillMatching",
		"getVendorScorecards",
		"getLedgerAnomalies",
		"getOrderPromising",
		"getARAgingReport",
		"getAPAgingReport",
		"getInventoryValuation",
		"getTransactionReport",
		"getBudgetVsActual",
		"getTaxSummary",
		"generateTaxReport",
		"listReportSchedules",
		"listReportScheduleRuns",
		"saveReportSchedule",
		"setReportScheduleActive",
		"deleteReportSchedule",
		"sendReportSchedule",
	).
	PersonalData(personalData...).
	Build()

func (m *Module) Manifest() pluginkit.Manifest { return reportsManifest }

var _ pluginkit.Plugin = (*Module)(nil)
