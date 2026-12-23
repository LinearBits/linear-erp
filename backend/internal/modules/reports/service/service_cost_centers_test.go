package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestProfitLossByCostCenterAddsUp(t *testing.T) {
	row := func(center, account, kind, subtype string, debit, credit float64) plugincaps.FinanceCostCenterLedgerRow {
		return plugincaps.FinanceCostCenterLedgerRow{CostCenterID: center, FinanceLedgerAggregateRow: plugincaps.FinanceLedgerAggregateRow{
			AccountID: account, AccountCode: account, AccountType: kind, AccountSubtype: subtype, Debit: debit, Credit: credit,
		}}
	}
	got := buildProfitLossByCostCenter([]plugincaps.FinanceCostCenterLedgerRow{
		row("city", "4000", "revenue", "sales_revenue", 0, 100),
		row("", "4000", "revenue", "sales_revenue", 0, 30),
		row("gone", "4000", "revenue", "sales_revenue", 0, 5),
		row("city", "6100", "expense", "rent_expense", 40, 0),
		row("closed", "6100", "expense", "rent_expense", 7, 0),
		row("city", "1000", "asset", "cash", 60, 0),
	}, []plugincaps.FinanceCostCenter{
		{ID: "city", Code: "C", Name: "City", Active: true},
		{ID: "closed", Code: "X", Name: "Closed"},
		{ID: "idle", Code: "I", Name: "Idle", Active: true},
		{ID: "old", Code: "O", Name: "Old"},
	})
	var ids []string
	revenue, net := got.Unassigned.TotalRevenue, got.Unassigned.NetProfit
	for _, c := range got.Columns {
		ids = append(ids, c.CostCenterID)
		revenue += c.Statement.TotalRevenue
		net += c.Statement.NetProfit
	}
	require.Equal(t, []string{"city", "closed", "idle"}, ids, "a cost center in use has a column, a closed one only with postings")
	require.InDelta(t, 35, got.Unassigned.TotalRevenue, 1e-9, "a cost center the company does not have is unassigned")
	require.InDelta(t, 135, got.Total.TotalRevenue, 1e-9)
	require.InDelta(t, got.Total.TotalRevenue, revenue, 1e-9)
	require.InDelta(t, got.Total.NetProfit, net, 1e-9)
	require.InDelta(t, 60, got.Columns[0].Statement.NetProfit, 1e-9)
}
