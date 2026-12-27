package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestConsolidateKeepsDifferentAccountsWithOneCodeApart(t *testing.T) {
	row := func(id, code, name, kind string, debit, credit float64) plugincaps.FinanceLedgerAggregateRow {
		return plugincaps.FinanceLedgerAggregateRow{AccountID: id, AccountCode: code, AccountName: name, AccountType: kind, Debit: debit, Credit: credit}
	}
	var out types.ConsolidatedStatementsResponse
	consolidate([][]plugincaps.FinanceLedgerAggregateRow{
		{row("a1", "1000", "Cash", "asset", 100, 0), row("a2", "4000", "Sales", "revenue", 0, 100), row("a3", "1500", "Vans", "asset", 0, 0)},
		{row("b1", "1000", "cash ", "asset", 0, 40), row("b2", "4000", "Fees", "revenue", 0, 10), row("b3", "5000", "Rent", "expense", 50, 0)},
	}, nil, &out)

	lines := map[string]types.ConsolidatedLine{}
	for _, line := range out.TrialBalance {
		lines[line.Code+" "+line.Name] = line
	}
	require.Len(t, lines, 4, "an account with nothing on it is left out")
	require.Equal(t, []float64{100, -40}, lines["1000 Cash"].Amounts)
	require.Equal(t, []float64{-100, 0}, lines["4000 Sales"].Amounts)
	require.Equal(t, []float64{0, -10}, lines["4000 Fees"].Amounts)
	require.InDelta(t, 110, out.TotalDebit, 1e-9)
	require.InDelta(t, 110, out.TotalCredit, 1e-9)
	require.InDelta(t, 60, out.TotalProfitLoss.NetProfit, 1e-9)
	require.InDelta(t, out.ProfitLoss[0].NetProfit+out.ProfitLoss[1].NetProfit, out.TotalProfitLoss.NetProfit, 1e-9)
}

func ledgerRow(code, name, kind string, amount float64) plugincaps.FinanceLedgerAggregateRow {
	return plugincaps.FinanceLedgerAggregateRow{AccountID: code, AccountCode: code, AccountName: name, AccountType: kind, Debit: max(amount, 0), Credit: max(-amount, 0)}
}

func TestConsolidatedTotalsCountLinesTooSmallToShow(t *testing.T) {
	var out types.ConsolidatedStatementsResponse
	consolidate([][]plugincaps.FinanceLedgerAggregateRow{{
		ledgerRow("1000", "Cash", "asset", 100.0049), ledgerRow("2000", "Loan", "liability", -100), ledgerRow("4000", "Rounding", "revenue", -0.0049),
	}}, nil, &out)
	require.Len(t, out.TrialBalance, 2)
	require.InDelta(t, 100.0049, out.TotalDebit, 1e-9)
	require.InDelta(t, out.TotalDebit, out.TotalCredit, 1e-9)
}

func about(partner, class, currency, code, name, kind string, amount, document float64) plugincaps.FinanceIntercompanyRow {
	account := ledgerRow(code, name, kind, 0)
	return plugincaps.FinanceIntercompanyRow{PartnerCompanyID: partner, Class: class, Currency: currency, Account: account, Amount: amount, DocumentAmount: document}
}

func TestEliminateTakesOutWhatBothCompaniesSay(t *testing.T) {
	// a sold b 1,000 dollars of goods and b booked 800 of it; b's books are in
	// a currency worth a fifth of a's, at a rate that has moved since.
	var out types.ConsolidatedStatementsResponse
	eliminated := eliminate([]companyBooks{
		{id: "a", rate: 1, about: []plugincaps.FinanceIntercompanyRow{
			about("b", plugincaps.IntercompanyReceivable, "USD", "1100", "Receivables", "asset", 1100, 1100),
			about("b", plugincaps.IntercompanySales, "USD", "4000", "Sales", "revenue", -600, -1000),
			about("b", plugincaps.IntercompanySales, "USD", "2300", "Deferred revenue", "liability", -400, 0),
			about("c", plugincaps.IntercompanyReceivable, "USD", "1100", "Receivables", "asset", 7, 7),
		}},
		{id: "b", rate: 0.19, about: []plugincaps.FinanceIntercompanyRow{
			about("a", plugincaps.IntercompanyPayable, "USD", "2100", "Payables", "liability", -5500, -1100),
			about("a", plugincaps.IntercompanyPurchases, "USD", "5000", "Cost of goods", "expense", 4000, 800),
		}},
	}, &out)
	require.Equal(t, 1, out.OutsideLinks)
	require.Equal(t, []types.ConsolidatedMismatch{{
		Kind: types.MismatchSales, CompanyID: "a", OtherCompanyID: "b", Currency: "USD", Amount: 1000, OtherAmount: 800, Difference: 200,
	}}, out.Mismatches)

	consolidate([][]plugincaps.FinanceLedgerAggregateRow{
		{ledgerRow("1100", "Receivables", "asset", 1107), ledgerRow("4000", "Sales", "revenue", -600), ledgerRow("2300", "Deferred revenue", "liability", -400), ledgerRow("2200", "Tax", "liability", -107)},
		{ledgerRow("2100", "Payables", "liability", -5500*0.19), ledgerRow("5000", "Cost of goods", "expense", 4000*0.19), ledgerRow("1160", "Input tax", "asset", 1500*0.19)},
	}, eliminated, &out)
	lines := map[string]types.ConsolidatedLine{}
	var column float64
	for _, line := range out.TrialBalance {
		lines[line.Name] = line
		column += line.Elimination
	}
	require.InDelta(t, 0, column, 1e-9)
	require.InDelta(t, 7, lines["Receivables"].Total, 1e-9)
	require.InDelta(t, 0, lines["Payables"].Total, 1e-9)
	require.InDelta(t, 1100-5500*0.19, lines["Exchange difference on balances between companies"].Total, 1e-9)
	require.InDelta(t, -600*0.2, lines["Sales"].Total, 1e-9, "a fifth of the sale is not in the other company's books")
	require.InDelta(t, -400*0.2, lines["Deferred revenue"].Total, 1e-9)
	require.InDelta(t, 0, lines["Cost of goods"].Total, 1e-9)
	require.InDelta(t, out.TotalDebit, out.TotalCredit, 1e-9)
	require.InDelta(t, 4000*0.19-800, lines["Exchange difference on sales between companies"].Total, 1e-9)
	require.InDelta(t, 480, out.EliminationProfitLoss.TotalRevenue*-1, 1e-9)
}

func TestEveryCompanyOfALargeWorkspaceIsRead(t *testing.T) {
	const others = 1100
	repo := newMockRepo()
	companies := []map[string]any{{"id": "z-active", "tenant_id": "t1", "name": "Head office", "currency": "USD"}}
	for i := range others {
		companies = append(companies, map[string]any{"id": fmt.Sprintf("c%04d", i), "tenant_id": "t1", "name": "Branch", "currency": "USD"})
	}
	repo.seed("Company", companies...)
	svc := &DefaultReportService{repo: repo, deps: pluginkit.ServiceDeps{Registry: pluginkit.NewServiceRegistry()}}
	read, unreadable, err := svc.readableCompanies(context.Background(), "t1", "z-active")
	require.NoError(t, err)
	require.Len(t, read, 1, "the active company is read however many there are")
	require.Equal(t, others, unreadable, "every other company is accounted for")
}
