package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
)

// ReportService defines the reporting-module contract for generating financial
// statements (trial balance, balance sheet, P&L, cash flow), aging reports
// (AR/AP), inventory valuation, and detailed transaction ledgers.
type ReportService interface {
	GetTrialBalance(ctx context.Context, req types.ReportRequest) (*types.TrialBalanceResponse, error)
	GetBalanceSheet(ctx context.Context, req types.ReportRequest) (*types.BalanceSheetResponse, error)
	GetProfitLoss(ctx context.Context, req types.ReportRequest) (*types.ProfitLossResponse, error)
	// GetProfitLossByCostCenter is GetProfitLoss split by cost center, what
	// has none in a column of its own.
	GetProfitLossByCostCenter(ctx context.Context, req types.ReportRequest) (*types.ProfitLossByCostCenterResponse, error)
	// GetConsolidatedStatements is the trial balance and the profit and loss of
	// several companies side by side with their sum.
	GetConsolidatedStatements(ctx context.Context, req types.ConsolidatedStatementsRequest) (*types.ConsolidatedStatementsResponse, error)
	GetCashFlow(ctx context.Context, req types.ReportRequest) (*types.CashFlowResponse, error)
	// GetCashForecast projects cash week by week from the cash held today
	// and the open receivables and payables.
	GetCashForecast(ctx context.Context, req CashForecastRequest) (*CashForecast, error)
	// GetCollectionsWorklist ranks the customers with receivables past due.
	GetCollectionsWorklist(ctx context.Context, req CollectionsRequest) (*CollectionsWorklist, error)
	// GetBillMatching holds the open supplier bills against what was
	// received and ordered.
	GetBillMatching(ctx context.Context, req BillMatchRequest) (*BillMatching, error)
	// GetVendorScorecards scores each supplier on how they delivered, billed
	// and passed inspection over a window.
	GetVendorScorecards(ctx context.Context, req VendorScorecardRequest) (*VendorScorecards, error)
	// GetLedgerAnomalies puts forward the posted journals of a window that
	// are worth a second look.
	GetLedgerAnomalies(ctx context.Context, req LedgerReviewRequest) (*LedgerReview, error)
	// GetOrderPromising holds the open sales orders against stock and the
	// purchase orders on their way.
	GetOrderPromising(ctx context.Context, req OrderPromisingRequest) (*OrderPromising, error)
	GetARAgingReport(ctx context.Context, req types.ReportRequest) (*types.AgingReportResponse, error)
	GetAPAgingReport(ctx context.Context, req types.ReportRequest) (*types.AgingReportResponse, error)
	GetInventoryValuation(ctx context.Context, req types.ReportRequest) (*types.InventoryValuationResponse, error)
	GetTransactionReport(ctx context.Context, req types.ReportRequest) (*types.TransactionReportResponse, error)
	// GetBudgetVsActual computes a server-side budget-vs-actual comparison using a single
	// SQL aggregate pass instead of pulling all budgets and journals to the browser.
	GetBudgetVsActual(ctx context.Context, req types.BudgetVsActualRequest) (*types.BudgetVsActualResponse, error)
	// GetTaxSummary computes an aggregate tax report (output/input/net) for a date range,
	// replacing the browser-side join of Journal × Account × Invoice.
	GetTaxSummary(ctx context.Context, req types.ReportRequest) (*types.TaxSummaryResponse, error)
	// Tax returns: generated from the tax summary, then filed and approved.
	GenerateTaxReport(ctx context.Context, req GenerateTaxReportRequest) (map[string]any, error)
}
