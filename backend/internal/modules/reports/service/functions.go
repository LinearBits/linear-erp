package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires reports-owned RPCs. A report needs the right to read
// what it sums: the ledger statements need journal entry rights, aging needs
// invoice rights, budget vs actual budget rights and the tax summary tax report
// rights. Company-wide reports also refuse roles limited to their own records.
func RegisterFunctions(registry *functions.Registry, svc ReportService) {
	functions.RegisterTyped(
		registry,
		"getTrialBalance",
		svc.GetTrialBalance,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getBalanceSheet",
		svc.GetBalanceSheet,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getProfitLoss",
		svc.GetProfitLoss,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getProfitLossByCostCenter",
		svc.GetProfitLossByCostCenter,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"getConsolidatedStatements",
		svc.GetConsolidatedStatements,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
		functions.WithWholeCompany(),
	)
	functions.RegisterTyped(
		registry,
		"getCashFlow",
		svc.GetCashFlow,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// The forecast starts from the ledger's cash and adds the open items:
	// the ledger right, as for the cash flow statement it extends.
	functions.RegisterTyped(
		registry,
		"getCashForecast",
		svc.GetCashForecast,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// The worklist reads the same open items as the receivables aging.
	functions.RegisterTyped(
		registry,
		"getCollectionsWorklist",
		svc.GetCollectionsWorklist,
		functions.WithPermission("invoice", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getBillMatching",
		svc.GetBillMatching,
		functions.WithPermission("invoice", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getLedgerAnomalies",
		svc.GetLedgerAnomalies,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// Order promising reads the open sales orders and what can fill them.
	functions.RegisterTyped(
		registry,
		"getOrderPromising",
		svc.GetOrderPromising,
		functions.WithPermission("salesorder", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// Scorecards read purchase orders and what was received against them.
	functions.RegisterTyped(
		registry,
		"getVendorScorecards",
		svc.GetVendorScorecards,
		functions.WithPermission("purchaseorder", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getARAgingReport",
		svc.GetARAgingReport,
		functions.WithPermission("invoice", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getAPAgingReport",
		svc.GetAPAgingReport,
		functions.WithPermission("invoice", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getInventoryValuation",
		svc.GetInventoryValuation,
		// The inventory reports grant: the valuation page's own, shared with
		// the COGS report, rather than the finance reports grant.
		functions.WithPermission("inventory_reports", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getTransactionReport",
		svc.GetTransactionReport,
		functions.WithPermission("journalentry", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getBudgetVsActual",
		svc.GetBudgetVsActual,
		functions.WithPermission("budget", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(
		registry,
		"getTaxSummary",
		svc.GetTaxSummary,
		functions.WithPermission("taxreport", plugincaps.ActionView),
		functions.WithReadOnly(),
	)
	// Tax returns are generated from the tax summary, never typed in.
	functions.RegisterTyped(registry, "generateTaxReport", svc.GenerateTaxReport,
		functions.WithPermission("taxreport", plugincaps.ActionCreate))
}
