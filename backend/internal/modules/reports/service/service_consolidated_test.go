package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestConsolidateKeepsDifferentAccountsWithOneCodeApart(t *testing.T) {
	row := func(id, code, name, kind string, debit, credit float64) plugincaps.FinanceLedgerAggregateRow {
		return plugincaps.FinanceLedgerAggregateRow{AccountID: id, AccountCode: code, AccountName: name, AccountType: kind, Debit: debit, Credit: credit}
	}
	var out types.ConsolidatedStatementsResponse
	consolidate([][]plugincaps.FinanceLedgerAggregateRow{
		{row("a1", "1000", "Cash", "asset", 100, 0), row("a2", "4000", "Sales", "revenue", 0, 100), row("a3", "1500", "Vans", "asset", 0, 0)},
		{row("b1", "1000", "cash ", "asset", 0, 40), row("b2", "4000", "Fees", "revenue", 0, 10), row("b3", "5000", "Rent", "expense", 50, 0)},
	}, &out)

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
