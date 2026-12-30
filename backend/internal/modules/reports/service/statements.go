package service

import (
	"math"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Statement lines are keyed by account_subtype within the account's type
// (asset, liability, equity on the balance sheet; revenue, expense on the
// P&L). Each section's last line is the remainder against the type's total,
// so a section always reconciles with the ledger whatever subtypes a company
// uses.
var (
	// Cash in the safe (cash_in_transit) is cash: a till float moved from the
	// safe to the drawer changes neither the cash line nor the cash flow.
	bsCash                    = groupOf("cash", "cash_in_transit")
	bsReceivables             = groupOf("accounts_receivable")
	bsInventory               = groupOf("inventory", "raw_materials_inventory", "finished_goods_inventory")
	bsPrepaid                 = groupOf("prepaid_expense")
	bsFixedAssets             = groupOf("fixed_asset")
	bsAccumulatedDepreciation = groupOf("accumulated_depreciation")
	bsPayables                = groupOf("accounts_payable")
	bsAccrued                 = groupOf("landed_cost_clearing", "goods_received_not_invoiced", "payroll_payable",
		"payroll_tax_payable", "payroll_deductions_payable", "benefits_payable", "employer_contributions_payable",
		"employee_payable", "tips_payable", "commissions_payable")
	bsLongTermDebt     = groupOf("long_term_liability")
	bsCapital          = groupOf("equity", "opening_balance_equity")
	bsRetainedEarnings = groupOf("retained_earnings")

	plSalesRevenue   = groupOf("sales_revenue", "sales_returns")
	plServiceRevenue = groupOf("service_revenue")
	plCOGS           = groupOf("cost_of_goods_sold", "purchase_price_variance", "inventory_adjustment")
	plSalaries       = groupOf("payroll_expense", "benefits_expense", "employer_contributions_expense")
	plRent           = groupOf("rent_expense")
	plUtilities      = groupOf("utilities_expense")
	plMarketing      = groupOf("marketing_expense")
	plDepreciation   = groupOf("depreciation_expense")
)

// statementTypes are the chart's account types.
var statementTypes = groupOf("asset", "liability", "equity", "revenue", "expense")

const balanceTolerance = 0.005

func groupOf(subtypes ...string) map[string]bool {
	out := make(map[string]bool, len(subtypes))
	for _, s := range subtypes {
		out[s] = true
	}
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// debitNormal reports an account type measured debit minus credit.
func debitNormal(accountType string) bool { return accountType == "asset" || accountType == "expense" }

// statementAccounts turns ledger aggregates into accounts with their natural
// balance, by account code.
func statementAccounts(rows []plugincaps.FinanceLedgerAggregateRow) []types.StatementAccount {
	out := make([]types.StatementAccount, 0, len(rows))
	for _, r := range rows {
		if r.AccountID == "" {
			continue
		}
		t := strings.ToLower(r.AccountType)
		balance := r.Debit - r.Credit
		if !debitNormal(t) {
			balance = -balance
		}
		name := r.AccountName
		if name == "" {
			name = r.AccountID
		}
		out = append(out, types.StatementAccount{
			AccountID: r.AccountID, AccountCode: r.AccountCode, AccountName: name, AccountType: t,
			AccountSubtype: strings.ToLower(r.AccountSubtype), Debit: r.Debit, Credit: r.Credit, Balance: balance,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AccountCode != out[j].AccountCode {
			return out[i].AccountCode < out[j].AccountCode
		}
		return out[i].AccountName < out[j].AccountName
	})
	return out
}

// sumNatural is the natural balance of the accounts of accountType whose
// subtype is in group (every account of the type for a nil group).
func sumNatural(accounts []types.StatementAccount, accountType string, group map[string]bool) float64 {
	var total float64
	for _, a := range accounts {
		if a.AccountType == accountType && (group == nil || group[a.AccountSubtype]) {
			total += a.Balance
		}
	}
	return total
}

func netEarnings(accounts []types.StatementAccount) float64 {
	return sumNatural(accounts, "revenue", nil) - sumNatural(accounts, "expense", nil)
}

// ofTypes keeps the accounts of the given types.
func ofTypes(accounts []types.StatementAccount, want ...string) []types.StatementAccount {
	keep := groupOf(want...)
	var out []types.StatementAccount
	for _, a := range accounts {
		if keep[a.AccountType] {
			out = append(out, a)
		}
	}
	return out
}

func buildTrialBalance(accounts []types.StatementAccount) types.TrialBalanceResponse {
	resp := types.TrialBalanceResponse{Rows: []types.TrialBalanceRow{}}
	for _, a := range accounts {
		net := money.Round(a.Debit-a.Credit, money.MaxDecimals)
		if net == 0 {
			continue
		}
		row := types.TrialBalanceRow{StatementAccount: a}
		if net > 0 {
			row.DebitBalance = net
		} else {
			row.CreditBalance = -net
		}
		resp.Rows = append(resp.Rows, row)
		resp.TotalDebit += row.DebitBalance
		resp.TotalCredit += row.CreditBalance
	}
	resp.Difference = money.Round(resp.TotalDebit-resp.TotalCredit, money.MaxDecimals)
	resp.IsBalanced = resp.Difference == 0
	return resp
}

func marginPercent(part, revenue float64) float64 {
	if revenue == 0 {
		return 0
	}
	return round2(part / revenue * 100)
}

func buildProfitLoss(accounts []types.StatementAccount) types.ProfitLossResponse {
	var r types.ProfitLossResponse
	r.TotalRevenue = sumNatural(accounts, "revenue", nil)
	r.Revenue.Sales = sumNatural(accounts, "revenue", plSalesRevenue)
	r.Revenue.ServiceIncome = sumNatural(accounts, "revenue", plServiceRevenue)
	r.Revenue.OtherIncome = r.TotalRevenue - r.Revenue.Sales - r.Revenue.ServiceIncome

	r.TotalCOGS = sumNatural(accounts, "expense", plCOGS)

	allExpenses := sumNatural(accounts, "expense", nil)
	r.Expenses.Salaries = sumNatural(accounts, "expense", plSalaries)
	r.Expenses.Rent = sumNatural(accounts, "expense", plRent)
	r.Expenses.Utilities = sumNatural(accounts, "expense", plUtilities)
	r.Expenses.Marketing = sumNatural(accounts, "expense", plMarketing)
	r.Expenses.Depreciation = sumNatural(accounts, "expense", plDepreciation)
	r.Expenses.Other = allExpenses - r.TotalCOGS - r.Expenses.Salaries - r.Expenses.Rent - r.Expenses.Utilities -
		r.Expenses.Marketing - r.Expenses.Depreciation
	r.TotalExpenses = allExpenses - r.TotalCOGS
	r.GrossProfit = r.TotalRevenue - r.TotalCOGS
	r.NetProfit = r.GrossProfit - r.TotalExpenses
	r.GrossMargin = marginPercent(r.GrossProfit, r.TotalRevenue)
	r.NetMargin = marginPercent(r.NetProfit, r.TotalRevenue)
	r.Accounts = ofTypes(accounts, "revenue", "expense")
	if r.Accounts == nil {
		r.Accounts = []types.StatementAccount{}
	}
	return r
}

// buildBalanceSheet is the position from cumulative balances;
// currentYearProfit is the earnings since the fiscal year started, the rest
// of the cumulative earnings is shown under retained earnings.
func buildBalanceSheet(cumulative []types.StatementAccount, currentYearProfit float64) types.BalanceSheetResponse {
	var b types.BalanceSheetResponse
	asset := func(g map[string]bool) float64 { return sumNatural(cumulative, "asset", g) }
	liability := func(g map[string]bool) float64 { return sumNatural(cumulative, "liability", g) }
	equity := func(g map[string]bool) float64 { return sumNatural(cumulative, "equity", g) }

	b.Assets.Fixed.Property = asset(bsFixedAssets)
	b.Assets.Fixed.AccumulatedDepreciation = asset(bsAccumulatedDepreciation)
	b.Assets.Current.Cash = asset(bsCash)
	b.Assets.Current.Receivables = asset(bsReceivables)
	b.Assets.Current.Inventory = asset(bsInventory)
	b.Assets.Current.Prepaid = asset(bsPrepaid)
	b.TotalAssets = asset(nil)
	b.TotalFixedAssets = b.Assets.Fixed.Property + b.Assets.Fixed.AccumulatedDepreciation
	b.Assets.Current.Other = b.TotalAssets - b.TotalFixedAssets - b.Assets.Current.Cash - b.Assets.Current.Receivables -
		b.Assets.Current.Inventory - b.Assets.Current.Prepaid
	b.TotalCurrentAssets = b.TotalAssets - b.TotalFixedAssets

	b.Liabilities.LongTerm.LongTermDebt = liability(bsLongTermDebt)
	b.Liabilities.Current.Payables = liability(bsPayables)
	b.Liabilities.Current.Accrued = liability(bsAccrued)
	b.TotalLiabilities = liability(nil)
	b.TotalLongTermLiabilities = b.Liabilities.LongTerm.LongTermDebt
	b.Liabilities.Current.Other = b.TotalLiabilities - b.TotalLongTermLiabilities - b.Liabilities.Current.Payables -
		b.Liabilities.Current.Accrued
	b.TotalCurrentLiabilities = b.TotalLiabilities - b.TotalLongTermLiabilities

	earnings := netEarnings(cumulative)
	equityAccounts := equity(nil)
	b.Equity.Capital = equity(bsCapital)
	retained := equity(bsRetainedEarnings)
	b.Equity.RetainedEarnings = retained + (earnings - currentYearProfit)
	b.Equity.Other = equityAccounts - b.Equity.Capital - retained
	b.Equity.CurrentYearProfit = currentYearProfit
	b.TotalEquity = equityAccounts + earnings
	b.TotalLiabilitiesAndEquity = b.TotalLiabilities + b.TotalEquity
	b.Difference = money.Round(b.TotalAssets-b.TotalLiabilitiesAndEquity, money.MaxDecimals)
	b.IsBalanced = b.Difference == 0

	b.Unclassified = []types.StatementAccount{}
	for _, a := range cumulative {
		if !statementTypes[a.AccountType] && (a.Debit != 0 || a.Credit != 0) {
			b.Unclassified = append(b.Unclassified, a)
		}
	}
	if len(b.Unclassified) > 0 {
		b.IsBalanced = false
	}
	b.Accounts = ofTypes(cumulative, "asset", "liability", "equity")
	if b.Accounts == nil {
		b.Accounts = []types.StatementAccount{}
	}
	return b
}

// buildCashFlow is the indirect-method cash flow over a period: net income
// adjusted by the period's movement on every non-cash balance sheet account.
// By double entry the sections sum to the movement on the cash accounts.
func buildCashFlow(period []types.StatementAccount, closingCash float64) types.CashFlowResponse {
	var c types.CashFlowResponse
	c.Operating.NetIncome = netEarnings(period)
	for _, a := range period {
		// A balance sheet account's cash effect is the opposite of its debit
		// movement.
		effect := a.Credit - a.Debit
		switch a.AccountType {
		case "revenue", "expense":
			continue
		case "asset":
			switch {
			case bsCash[a.AccountSubtype]:
				c.NetCashChange -= effect
			case bsAccumulatedDepreciation[a.AccountSubtype]:
				c.Operating.Depreciation += effect
			case bsFixedAssets[a.AccountSubtype]:
				c.Investing.FixedAssets += effect
			case bsReceivables[a.AccountSubtype]:
				c.Operating.Receivables += effect
			case bsInventory[a.AccountSubtype]:
				c.Operating.Inventory += effect
			default:
				c.Operating.OtherWorkingCapital += effect
			}
		case "liability":
			switch {
			case bsLongTermDebt[a.AccountSubtype]:
				c.Financing.Debt += effect
			case bsPayables[a.AccountSubtype]:
				c.Operating.Payables += effect
			default:
				c.Operating.OtherWorkingCapital += effect
			}
		case "equity":
			c.Financing.Equity += effect
		default:
			c.Operating.OtherWorkingCapital += effect
		}
	}
	c.Operating.Total = c.Operating.NetIncome + c.Operating.Depreciation + c.Operating.Receivables +
		c.Operating.Inventory + c.Operating.Payables + c.Operating.OtherWorkingCapital
	c.Investing.Total = c.Investing.FixedAssets
	c.Financing.Total = c.Financing.Debt + c.Financing.Equity
	c.ClosingCash = closingCash
	c.OpeningCash = closingCash - c.NetCashChange
	return c
}

// cashBalance is the cumulative natural balance of the cash and bank accounts.
func cashBalance(cumulative []types.StatementAccount) float64 {
	return sumNatural(cumulative, "asset", bsCash)
}
