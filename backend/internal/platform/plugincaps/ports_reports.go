package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// reports.generation
// ---------------------------------------------------------------------------

// FinancialStatementRequest is a request to generate a financial statement (trial balance, balance sheet, P&L, or cash flow).
type FinancialStatementRequest struct {
	CompanyID   string    // required: identifies the company
	ReportType  string    // required: "trial_balance" | "balance_sheet" | "profit_loss" | "cash_flow"
	PeriodStart time.Time // required: period start date
	PeriodEnd   time.Time // required: period end date
	Comparisons bool      // optional: include period-over-period comparisons
}

// FinancialStatementResponse is the result of a financial statement generation.
type FinancialStatementResponse struct {
	ReportType  string         // echoes the requested report type
	CompanyID   string         // echoes the company ID
	PeriodStart time.Time      // echoes the period
	PeriodEnd   time.Time      // echoes the period
	Data        map[string]any // report-specific data (accounts, balances, comparisons, etc.)
	GeneratedAt time.Time      // when the report was generated
}

// AgingReportRequest is a request to generate an aging report (AR/AP aging).
type AgingReportRequest struct {
	CompanyID     string    // required: identifies the company
	ReportType    string    // required: "ar_aging" | "ap_aging"
	AsOfDate      time.Time // required: cutoff date for aging buckets
	DaysOfBuckets []int     // optional: aging bucket boundaries (e.g., [30, 60, 90])
}

// AgingReportResponse is the result of an aging report generation.
type AgingReportResponse struct {
	ReportType  string         // echoes the requested report type
	CompanyID   string         // echoes the company ID
	AsOfDate    time.Time      // echoes the cutoff date
	Data        map[string]any // aging bucket data (entities, amounts by age)
	GeneratedAt time.Time      // when the report was generated
}

// InventoryValuationRequest is a request to generate an inventory valuation report.
type InventoryValuationRequest struct {
	CompanyID       string    // required: identifies the company
	AsOfDate        time.Time // required: valuation date
	ValuationMethod string    // optional: "fifo" | "lifo" | "weighted_avg" (default: system configured)
}

// InventoryValuationResponse is the result of an inventory valuation report.
type InventoryValuationResponse struct {
	CompanyID   string         // echoes the company ID
	AsOfDate    time.Time      // echoes the valuation date
	Method      string         // method used for valuation
	Data        map[string]any // product SKUs and their valuations
	TotalValue  float64        // aggregate inventory value
	GeneratedAt time.Time      // when the report was generated
}

// TransactionReportRequest is a request to generate a transaction report or ledger.
type TransactionReportRequest struct {
	CompanyID   string    // required: identifies the company
	AccountID   string    // optional: filter to specific account
	PeriodStart time.Time // optional: date range start
	PeriodEnd   time.Time // optional: date range end
	Limit       int       // optional: max rows (default 1000)
}

// TransactionReportResponse is the result of a transaction report.
type TransactionReportResponse struct {
	CompanyID    string           // echoes the company ID
	AccountID    string           // echoes the account filter (if any)
	PeriodStart  time.Time        // echoes period (if specified)
	PeriodEnd    time.Time        // echoes period (if specified)
	Transactions []map[string]any // transaction rows
	RowCount     int              // count of transactions returned
	Incomplete   bool             // the report stopped at its row limit
	GeneratedAt  time.Time        // when the report was generated
}

// ReportsGenerationPort is the reports generation capability provided by the reports module.
// Other modules (sales, accounting workflows, dashboards) use this to pull financial statements,
// aging reports, and transaction details without importing reports directly.
type ReportsGenerationPort interface {
	// GenerateStatement generates a financial statement (trial balance, balance sheet, P&L, cash flow).
	GenerateStatement(ctx context.Context, req FinancialStatementRequest) (*FinancialStatementResponse, error)
	// GenerateAgingReport generates an AR/AP aging report.
	GenerateAgingReport(ctx context.Context, req AgingReportRequest) (*AgingReportResponse, error)
	// GenerateInventoryValuation generates an inventory valuation report.
	GenerateInventoryValuation(ctx context.Context, req InventoryValuationRequest) (*InventoryValuationResponse, error)
	// GenerateTransactionReport generates a transaction or ledger report.
	GenerateTransactionReport(ctx context.Context, req TransactionReportRequest) (*TransactionReportResponse, error)
}
