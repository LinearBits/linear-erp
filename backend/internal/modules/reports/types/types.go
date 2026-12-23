package types

// ReportRequest is the standardized input for all financial and analytical reports.
type ReportRequest struct {
	DateFrom  string `json:"date_from"`
	DateTo    string `json:"date_to"`
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
}

// StatementAccount is one account's posted totals over a report's window:
// Balance is on the account's normal side (debit less credit for assets and
// expenses, credit less debit otherwise).
type StatementAccount struct {
	AccountID      string  `json:"account_id"`
	AccountCode    string  `json:"account_code"`
	AccountName    string  `json:"account_name"`
	AccountType    string  `json:"account_type"`
	AccountSubtype string  `json:"account_subtype"`
	Debit          float64 `json:"debit"`
	Credit         float64 `json:"credit"`
	Balance        float64 `json:"balance"`
}

// TrialBalanceRow is an account with a balance: its net on the debit or the
// credit side.
type TrialBalanceRow struct {
	StatementAccount
	DebitBalance  float64 `json:"debit_balance"`
	CreditBalance float64 `json:"credit_balance"`
}

type TrialBalanceResponse struct {
	Rows        []TrialBalanceRow `json:"rows"`
	TotalDebit  float64           `json:"total_debit"`
	TotalCredit float64           `json:"total_credit"`
	Difference  float64           `json:"difference"`
	IsBalanced  bool              `json:"is_balanced"`
	DateFrom    string            `json:"date_from"`
	DateTo      string            `json:"date_to"`
}

// BalanceSheetResponse is the position at DateTo. Retained earnings include
// prior fiscal years' earnings (derived from the ledger, no closing entry);
// CurrentYearProfit is the earnings since the fiscal year started.
// IsBalanced is false (and Difference the drift) when assets differ from
// liabilities plus equity; Unclassified lists accounts with postings whose
// type no statement section takes.
type BalanceSheetResponse struct {
	Assets struct {
		Current struct {
			Cash        float64 `json:"cash"`
			Receivables float64 `json:"receivables"`
			Inventory   float64 `json:"inventory"`
			Prepaid     float64 `json:"prepaid"`
			Other       float64 `json:"other"`
		} `json:"current"`
		Fixed struct {
			Property                float64 `json:"property"`
			AccumulatedDepreciation float64 `json:"accumulated_depreciation"`
		} `json:"fixed"`
	} `json:"assets"`
	Liabilities struct {
		Current struct {
			Payables float64 `json:"payables"`
			Accrued  float64 `json:"accrued"`
			Other    float64 `json:"other"`
		} `json:"current"`
		LongTerm struct {
			LongTermDebt float64 `json:"long_term_debt"`
		} `json:"long_term"`
	} `json:"liabilities"`
	Equity struct {
		Capital           float64 `json:"capital"`
		RetainedEarnings  float64 `json:"retained_earnings"`
		Other             float64 `json:"other"`
		CurrentYearProfit float64 `json:"current_year_profit"`
	} `json:"equity"`
	TotalCurrentAssets        float64            `json:"total_current_assets"`
	TotalFixedAssets          float64            `json:"total_fixed_assets"`
	TotalAssets               float64            `json:"total_assets"`
	TotalCurrentLiabilities   float64            `json:"total_current_liabilities"`
	TotalLongTermLiabilities  float64            `json:"total_long_term_liabilities"`
	TotalLiabilities          float64            `json:"total_liabilities"`
	TotalEquity               float64            `json:"total_equity"`
	TotalLiabilitiesAndEquity float64            `json:"total_liabilities_and_equity"`
	Difference                float64            `json:"difference"`
	IsBalanced                bool               `json:"is_balanced"`
	Unclassified              []StatementAccount `json:"unclassified"`
	Accounts                  []StatementAccount `json:"accounts"`
	FiscalYearStart           string             `json:"fiscal_year_start"`
	DateTo                    string             `json:"date_to"`
}

// ProfitLossResponse is revenue less cost of sales and expenses over the
// period, by statement line, with the accounts behind it.
type ProfitLossResponse struct {
	Revenue struct {
		Sales         float64 `json:"sales"`
		ServiceIncome float64 `json:"service_income"`
		OtherIncome   float64 `json:"other_income"`
	} `json:"revenue"`
	Expenses struct {
		Salaries     float64 `json:"salaries"`
		Rent         float64 `json:"rent"`
		Utilities    float64 `json:"utilities"`
		Marketing    float64 `json:"marketing"`
		Depreciation float64 `json:"depreciation"`
		Other        float64 `json:"other"`
	} `json:"expenses"`
	TotalRevenue  float64            `json:"total_revenue"`
	TotalCOGS     float64            `json:"total_cogs"`
	GrossProfit   float64            `json:"gross_profit"`
	TotalExpenses float64            `json:"total_expenses"` // operating expenses, cost of sales excluded
	NetProfit     float64            `json:"net_profit"`
	GrossMargin   float64            `json:"gross_margin"` // percent of revenue
	NetMargin     float64            `json:"net_margin"`
	Accounts      []StatementAccount `json:"accounts"`
	DateFrom      string             `json:"date_from"`
	DateTo        string             `json:"date_to"`
}

// CostCenterProfitLoss is one cost center's column.
type CostCenterProfitLoss struct {
	CostCenterID string             `json:"cost_center_id"`
	Code         string             `json:"code"`
	Name         string             `json:"name"`
	Kind         string             `json:"kind"`
	ParentID     string             `json:"parent_id,omitempty"`
	Active       bool               `json:"active"`
	Statement    ProfitLossResponse `json:"statement"`
}

// ProfitLossByCostCenterResponse splits the profit and loss by cost center.
// Every line of Columns and Unassigned adds up to the same line of Total,
// which is the company's profit and loss.
type ProfitLossByCostCenterResponse struct {
	Columns    []CostCenterProfitLoss `json:"columns"`
	Unassigned ProfitLossResponse     `json:"unassigned"`
	Total      ProfitLossResponse     `json:"total"`
	DateFrom   string                 `json:"date_from"`
	DateTo     string                 `json:"date_to"`
}

// CashFlowResponse is the indirect-method cash flow over a period from the
// ledger: net income adjusted by the movement on every non-cash balance sheet
// account. The sections sum to the movement on the cash and bank accounts, so
// OpeningCash + NetCashChange = ClosingCash.
type CashFlowResponse struct {
	Operating struct {
		NetIncome           float64 `json:"net_income"`
		Depreciation        float64 `json:"depreciation"`
		Receivables         float64 `json:"receivables"`
		Inventory           float64 `json:"inventory"`
		Payables            float64 `json:"payables"`
		OtherWorkingCapital float64 `json:"other_working_capital"`
		Total               float64 `json:"total"`
	} `json:"operating"`
	Investing struct {
		FixedAssets float64 `json:"fixed_assets"`
		Total       float64 `json:"total"`
	} `json:"investing"`
	Financing struct {
		Debt   float64 `json:"debt"`
		Equity float64 `json:"equity"`
		Total  float64 `json:"total"`
	} `json:"financing"`
	NetCashChange float64 `json:"net_cash_change"`
	OpeningCash   float64 `json:"opening_cash"`
	ClosingCash   float64 `json:"closing_cash"`
	DateFrom      string  `json:"date_from"`
	DateTo        string  `json:"date_to"`
}

type AgingReportResponse struct {
	Buckets map[string]float64 `json:"buckets"`
	// BucketOrder lists the bucket keys oldest-last: "current", "1-30", ...
	BucketOrder      []string `json:"bucket_order"`
	TotalOutstanding float64  `json:"total_outstanding"`
	Incomplete       bool     `json:"incomplete,omitempty"`
}

type InventoryValuationRow struct {
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	// WarehouseID/WarehouseName name the stock level's warehouse.
	WarehouseID   string  `json:"warehouse_id,omitempty"`
	WarehouseName string  `json:"warehouse_name,omitempty"`
	Quantity      float64 `json:"quantity"`
	UnitCost      float64 `json:"unit_cost"`
	TotalValue    float64 `json:"total_value"`
	// NegativeStock rows have on-hand below zero and are valued at zero.
	NegativeStock bool `json:"negative_stock,omitempty"`
	// CostUnknown rows have no cost on the stock level or the product.
	CostUnknown bool `json:"cost_unknown,omitempty"`
	// ProductDeleted rows are stock still held by a deleted product.
	ProductDeleted bool `json:"product_deleted,omitempty"`
}

type InventoryValuationResponse struct {
	Rows              []InventoryValuationRow `json:"rows"`
	TotalValue        float64                 `json:"total_value"`
	NegativeStockRows int                     `json:"negative_stock_rows,omitempty"`
	UnknownCostRows   int                     `json:"unknown_cost_rows,omitempty"`
	// ValuationMethod is the inventory costing method behind the unit costs
	// (fifo, lifo, weighted_average), or product_cost when the inventory
	// engine could not value the stock and product/stock-level costs were used.
	ValuationMethod string `json:"valuation_method,omitempty"`
	Incomplete      bool   `json:"incomplete,omitempty"`
}

type TransactionReportResponse struct {
	Rows       []map[string]any `json:"rows"`
	Total      int64            `json:"total"`
	DateFrom   string           `json:"date_from"`
	DateTo     string           `json:"date_to"`
	Incomplete bool             `json:"incomplete,omitempty"`
}

// BudgetVsActualRow compares one budget line with the posted ledger: the
// line's account over the line's own period, the same line, account, period
// and amount the budget check enforces.
type BudgetVsActualRow struct {
	LineID       string  `json:"line_id"`
	LineName     string  `json:"line_name"`
	LineStatus   string  `json:"line_status"` // approved|locked
	BudgetID     string  `json:"budget_id"`
	BudgetName   string  `json:"budget_name"`
	BudgetStatus string  `json:"budget_status"` // approved|closed
	AccountID    string  `json:"account_id"`
	AccountCode  string  `json:"account_code"`
	AccountName  string  `json:"account_name"`
	AccountType  string  `json:"account_type"` // revenue lines are met by actuals above budget
	PeriodStart  string  `json:"period_start"` // YYYY-MM-DD
	PeriodEnd    string  `json:"period_end"`   // YYYY-MM-DD
	Budgeted     float64 `json:"budgeted"`     // line amount, company base currency
	Actual       float64 `json:"actual"`       // posted ledger in the account's natural direction
	Encumbered   float64 `json:"encumbered"`   // approved purchase orders not yet received (inventory accounts)
	Variance     float64 `json:"variance"`     // Budgeted - Actual (negative = actual above budget)
	Available    float64 `json:"available"`    // Budgeted - Actual - Encumbered: what the budget check still allows
}

// BudgetVsActualResponse is the budget vs actual report for the budgets of a
// fiscal year.
type BudgetVsActualResponse struct {
	FiscalYear      int                 `json:"fiscal_year"`
	Rows            []BudgetVsActualRow `json:"rows"`
	TotalBudgeted   float64             `json:"total_budgeted"`
	TotalActual     float64             `json:"total_actual"`
	TotalEncumbered float64             `json:"total_encumbered"`
	TotalVariance   float64             `json:"total_variance"`
}

// BudgetVsActualRequest extends ReportRequest with fiscal year.
type BudgetVsActualRequest struct {
	ReportRequest
	FiscalYear int `json:"fiscal_year"`
}

// TaxSummaryResponse is the server-computed tax report for a date range.
// It replaces the browser-side join of Journal × Account × Invoice.
//
// The tax lines break the ledger headline down by source document and add up
// to it: OutputTaxCollected = InvoiceTaxCollected - CreditNoteTax +
// DepositTax + OtherOutputTax, InputTaxPaid = InvoiceTaxPaid + OtherInputTax.
// InvoiceTaxCollected is output tax on sales invoices and POS sales (net of
// their voids), CreditNoteTax the output tax given back on credit notes and
// POS returns, DepositTax the tax booked on customer deposits less what their
// invoices, refunds and voids took off again, InvoiceTaxPaid input tax on bills (net of supplier credit
// notes) and expenses; the Other lines are manual and other journals on the
// tax accounts. TaxableSales/ExemptSales split issued sales invoices' net
// amount (after discounts, before tax) by whether the line carries tax;
// the purchase pair does the same for bills, less supplier credit notes. A
// deposit whose tax is booked is a taxable sale until its invoice replaces it.
type TaxSummaryResponse struct {
	OutputTaxCollected   float64 `json:"output_tax_collected"`
	InputTaxPaid         float64 `json:"input_tax_paid"`
	NetTaxLiability      float64 `json:"net_tax_liability"`
	TotalRevenue         float64 `json:"total_revenue"`
	EffectiveTaxRate     string  `json:"effective_tax_rate"`
	InvoiceTaxCollected  float64 `json:"invoice_tax_collected"`
	InvoiceTaxPaid       float64 `json:"invoice_tax_paid"`
	CreditNoteTax        float64 `json:"credit_note_tax"`
	DepositTax           float64 `json:"deposit_tax"`
	OtherOutputTax       float64 `json:"other_output_tax"`
	OtherInputTax        float64 `json:"other_input_tax"`
	TaxableSales         float64 `json:"taxable_sales"`
	TaxablePurchases     float64 `json:"taxable_purchases"`
	ExemptSales          float64 `json:"exempt_sales"`
	ExemptPurchases      float64 `json:"exempt_purchases"`
	SalesInvoiceCount    int     `json:"sales_invoice_count"`
	PurchaseInvoiceCount int     `json:"purchase_invoice_count"`
	CreditNoteCount      int     `json:"credit_note_count"`
	DateFrom             string  `json:"date_from"`
	DateTo               string  `json:"date_to"`
}
