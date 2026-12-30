package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func agg(id, typ, subtype string, debit, credit float64) plugincaps.FinanceLedgerAggregateRow {
	return plugincaps.FinanceLedgerAggregateRow{
		AccountID: id, AccountCode: id, AccountName: id, AccountType: typ, AccountSubtype: subtype, Debit: debit, Credit: credit,
	}
}

func TestStatementBalancesKeepLedgerPrecision(t *testing.T) {
	for _, amount := range []float64{0.001, 0.0001} {
		accounts := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
			agg("cash", "asset", "cash", amount, 0),
			agg("capital", "equity", "equity", 0, amount),
			agg("noise", "asset", "cash", 0.1+0.2, 0.3),
		})
		tb := buildTrialBalance(accounts)
		if !tb.IsBalanced || len(tb.Rows) != 2 || tb.TotalDebit != amount || tb.TotalCredit != amount {
			t.Fatalf("trial balance lost %v: %+v", amount, tb)
		}
		if bs := buildBalanceSheet(accounts, 0); !bs.IsBalanced || bs.Difference != 0 {
			t.Fatalf("balanced ledger reported a difference: %+v", bs)
		}
		unbalanced := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
			agg("cash", "asset", "cash", amount, 0),
		})
		if tb := buildTrialBalance(unbalanced); tb.IsBalanced || tb.Difference != amount {
			t.Fatalf("trial balance missed %v: %+v", amount, tb)
		}
		if bs := buildBalanceSheet(unbalanced, 0); bs.IsBalanced || bs.Difference != amount {
			t.Fatalf("balance sheet missed %v: %+v", amount, bs)
		}
	}
}

// Earnings before the fiscal year are retained earnings; this year's are the
// current-year profit. Both come from the ledger, no closing entry.
func TestGetBalanceSheet_SplitsEarningsAtFiscalYearStart(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "fiscal_year_start": 7})
	stub := &ledgerArgsStub{byWindow: map[string][]plugincaps.FinanceLedgerAggregateRow{
		// Cumulative to 2026-03-31: 1,000 capital, 700 of sales in all.
		"..2026-03-31": {
			agg("1000", "asset", "cash", 1700, 0),
			agg("3000", "equity", "equity", 0, 1000),
			agg("4000", "revenue", "sales_revenue", 0, 700),
		},
		// The fiscal year from 2025-07-01: 250 of it.
		"2025-07-01..2026-03-31": {
			agg("1000", "asset", "cash", 250, 0),
			agg("4000", "revenue", "sales_revenue", 0, 250),
		},
	}}
	svc := serviceWithLedger(repo, stub)
	req := defaultParams()
	req.DateFrom, req.DateTo = "2026-03-01", "2026-03-31"
	bs, err := svc.GetBalanceSheet(testCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if bs.FiscalYearStart != "2025-07-01" || bs.Equity.CurrentYearProfit != 250 || bs.Equity.RetainedEarnings != 450 {
		t.Fatalf("equity = %+v (fiscal year %s), want current year 250, retained 450 from 2025-07-01", bs.Equity, bs.FiscalYearStart)
	}
	if !bs.IsBalanced || bs.TotalEquity != 1700 || bs.Assets.Current.Cash != 1700 {
		t.Fatalf("balance sheet = %+v, want balanced at 1700", bs)
	}
}

func TestBuildBalanceSheet_ReportsDriftAndUnclassifiedAccounts(t *testing.T) {
	accounts := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
		agg("1000", "asset", "cash", 500, 0),
		agg("3000", "equity", "equity", 0, 400),
		agg("9000", "suspense", "", 0, 100),
	})
	bs := buildBalanceSheet(accounts, 0)
	if bs.IsBalanced || bs.Difference != 100 {
		t.Fatalf("balance sheet balanced=%v difference=%v, want unbalanced by 100", bs.IsBalanced, bs.Difference)
	}
	if len(bs.Unclassified) != 1 || bs.Unclassified[0].AccountID != "9000" {
		t.Fatalf("unclassified = %+v, want account 9000", bs.Unclassified)
	}
}

func TestBuildProfitLoss_SeparatesCostOfSales(t *testing.T) {
	pl := buildProfitLoss(statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
		agg("4000", "revenue", "sales_revenue", 0, 1000),
		agg("4100", "revenue", "service_revenue", 0, 200),
		agg("4200", "revenue", "other_revenue", 0, 50),
		agg("5000", "expense", "cost_of_goods_sold", 400, 0),
		agg("6100", "expense", "rent_expense", 100, 0),
		agg("6200", "expense", "depreciation_expense", 30, 0),
		agg("6900", "expense", "general_expense", 20, 0),
	}))
	if pl.TotalRevenue != 1250 || pl.Revenue.Sales != 1000 || pl.Revenue.ServiceIncome != 200 || pl.Revenue.OtherIncome != 50 {
		t.Fatalf("revenue = %+v", pl.Revenue)
	}
	if pl.TotalCOGS != 400 || pl.GrossProfit != 850 || pl.TotalExpenses != 150 || pl.NetProfit != 700 {
		t.Fatalf("P&L = %+v, want cost of sales 400, gross 850, operating expenses 150, net 700", pl)
	}
	if pl.Expenses.Rent != 100 || pl.Expenses.Depreciation != 30 || pl.Expenses.Other != 20 {
		t.Fatalf("expenses = %+v", pl.Expenses)
	}
	if pl.GrossMargin != 68 || pl.NetMargin != 56 {
		t.Fatalf("margins gross %v net %v, want 68 and 56", pl.GrossMargin, pl.NetMargin)
	}
}

// Buying equipment with a loan and depreciating it: the sections still add up
// to the cash movement.
func TestBuildCashFlow_ClassifiesActivities(t *testing.T) {
	period := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
		agg("1000", "asset", "cash", 5000, 3000),
		agg("1500", "asset", "fixed_asset", 3000, 0),
		agg("1590", "asset", "accumulated_depreciation", 0, 100),
		agg("2500", "liability", "long_term_liability", 0, 5000),
		agg("6200", "expense", "depreciation_expense", 100, 0),
	})
	cf := buildCashFlow(period, 2500)
	if cf.Operating.NetIncome != -100 || cf.Operating.Depreciation != 100 || cf.Operating.Total != 0 {
		t.Fatalf("operating = %+v, want a 100 loss added back by 100 depreciation", cf.Operating)
	}
	if cf.Investing.FixedAssets != -3000 || cf.Financing.Debt != 5000 {
		t.Fatalf("investing %+v financing %+v, want -3000 and 5000", cf.Investing, cf.Financing)
	}
	if cf.NetCashChange != 2000 || cf.Operating.Total+cf.Investing.Total+cf.Financing.Total != cf.NetCashChange {
		t.Fatalf("net cash change %v, want 2000 from the sections", cf.NetCashChange)
	}
	if cf.OpeningCash != 500 || cf.ClosingCash != 2500 {
		t.Fatalf("opening %v closing %v, want 500 and 2500", cf.OpeningCash, cf.ClosingCash)
	}
}

func TestFiscalYearStart(t *testing.T) {
	for _, c := range []struct {
		asOf  string
		month int
		want  string
	}{
		{"2026-03-31", 1, "2026-01-01"},
		{"2026-03-31", 4, "2025-04-01"},
		{"2026-04-01", 4, "2026-04-01"},
		{"2026-12-31", 0, "2026-01-01"},
	} {
		if got := fiscalYearStart(c.asOf, c.month); got != c.want {
			t.Errorf("fiscalYearStart(%s, %d) = %s, want %s", c.asOf, c.month, got, c.want)
		}
	}
}

// A role limited to its own records gets no company-wide statement.
func TestStatements_RefuseOwnRecordsRoles(t *testing.T) {
	svc := serviceWithLedger(newMockRepo(), &ledgerArgsStub{}).(*DefaultReportService)
	svc.authz = authztest.RealAuthorizationPort()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-1", Role: "cashier",
	})
	calls := map[string]func() error{
		"trial balance": func() error { _, err := svc.GetTrialBalance(ctx, defaultParams()); return err },
		"balance sheet": func() error { _, err := svc.GetBalanceSheet(ctx, defaultParams()); return err },
		"profit & loss": func() error { _, err := svc.GetProfitLoss(ctx, defaultParams()); return err },
		"cash flow":     func() error { _, err := svc.GetCashFlow(ctx, defaultParams()); return err },
		"AR aging":      func() error { _, err := svc.GetARAgingReport(ctx, defaultParams()); return err },
		"tax summary":   func() error { _, err := svc.GetTaxSummary(ctx, defaultParams()); return err },
	}
	for name, call := range calls {
		if err := call(); !apperr.IsForbidden(err) {
			t.Errorf("%s for a cashier: err = %v, want forbidden", name, err)
		}
	}
	svc.authz = authztest.RealAuthorizationPort()
	if _, err := svc.GetTrialBalance(testCtx(), defaultParams()); err != nil {
		t.Fatalf("trial balance for a tenant admin: %v", err)
	}
}

// Every statement line reads exactly the subtypes the standard chart (finance
// seedChartOfAccounts) uses for it; a subtype no chart account carries would
// leave its line at zero.
func TestStatementGroups_StandardChartSubtypes(t *testing.T) {
	for group, subtypes := range map[string]struct {
		set  map[string]bool
		want []string
	}{
		"cash":                 {bsCash, []string{"cash", "cash_in_transit"}},
		"receivables":          {bsReceivables, []string{"accounts_receivable"}},
		"inventory":            {bsInventory, []string{"inventory", "raw_materials_inventory", "finished_goods_inventory"}},
		"prepaid":              {bsPrepaid, []string{"prepaid_expense"}},
		"fixed":                {bsFixedAssets, []string{"fixed_asset"}},
		"depreciation (asset)": {bsAccumulatedDepreciation, []string{"accumulated_depreciation"}},
		"payables":             {bsPayables, []string{"accounts_payable"}},
		"accrued": {bsAccrued, []string{"landed_cost_clearing", "goods_received_not_invoiced", "payroll_payable",
			"payroll_tax_payable", "payroll_deductions_payable", "benefits_payable", "employer_contributions_payable",
			"employee_payable", "tips_payable", "commissions_payable"}},
		"long-term debt":    {bsLongTermDebt, []string{"long_term_liability"}},
		"capital":           {bsCapital, []string{"equity", "opening_balance_equity"}},
		"retained earnings": {bsRetainedEarnings, []string{"retained_earnings"}},
		"sales":             {plSalesRevenue, []string{"sales_revenue", "sales_returns"}},
		"service income":    {plServiceRevenue, []string{"service_revenue"}},
		"cost of sales":     {plCOGS, []string{"cost_of_goods_sold", "purchase_price_variance", "inventory_adjustment"}},
		"salaries":          {plSalaries, []string{"payroll_expense", "benefits_expense", "employer_contributions_expense"}},
		"rent":              {plRent, []string{"rent_expense"}},
		"utilities":         {plUtilities, []string{"utilities_expense"}},
		"marketing":         {plMarketing, []string{"marketing_expense"}},
		"depreciation":      {plDepreciation, []string{"depreciation_expense"}},
	} {
		if len(subtypes.set) != len(subtypes.want) {
			t.Errorf("%s reads %d subtypes, want exactly %v", group, len(subtypes.set), subtypes.want)
		}
		for _, s := range subtypes.want {
			if !subtypes.set[s] {
				t.Errorf("%s does not take subtype %s", group, s)
			}
		}
	}
}
