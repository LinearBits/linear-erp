package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
)

func TestAccrualTakesCommissionOffWhatIsOwed(t *testing.T) {
	net := func(gross, penalty, commission float64) map[string]float64 {
		slip := map[string]any{"id": "s1", "gross_pay": gross, "total_deductions": penalty, "net_pay": gross - penalty, "cost_recovered": penalty, "commission_pay": commission}
		a, err := payslipAmounts(slip, 2)
		require.NoError(t, err)
		out, sum := map[string]float64{}, 0.0
		for _, line := range accrualLines(a, []departmentCost{{amounts: a}}) {
			require.True(t, (line.Debit > 0) != (line.Credit > 0), "%+v", line)
			out[line.AccountID] += line.Debit - line.Credit
			sum += line.Debit - line.Credit
		}
		require.InDelta(t, 0, sum, 0.001)
		return out
	}
	require.Equal(t, map[string]float64{"payroll_expense": 1000, "payroll_payable": -1000}, net(1000, 0, 0))
	require.Equal(t, map[string]float64{"payroll_expense": 1000, "commissions_payable": 200, "payroll_payable": -1200}, net(1200, 0, 200))
	require.Equal(t, map[string]float64{"payroll_expense": -30, "commissions_payable": 100, "payroll_payable": -70}, net(100, 30, 100), "a penalty out of commission alone")
	_, err := payslipAmounts(map[string]any{"id": "s1", "gross_pay": 100, "net_pay": 100, "commission_pay": 101}, 2)
	require.ErrorContains(t, err, "more commission than its gross pay")
}

func TestCommissionItemsAreCountedApart(t *testing.T) {
	p := earningItems([]payItem{
		{id: "c", name: "Sales commission", booksTo: types.PayItemBooksToCommission, earning: true, taxable: true, amount: 120.25},
		{id: "b", name: "Bonus", booksTo: types.PayItemBooksToExpense, earning: true, amount: 10},
	}, 2)
	require.EqualValues(t, 130.25, p.earnings)
	require.EqualValues(t, 120.25, p.commission)
	require.EqualValues(t, 120.25, p.taxable)
}

// Only a payroll run writes commission: typed as an earning it is a cost, and as
// a deduction it is refused.
func TestNobodyTypesACommissionItem(t *testing.T) {
	item := map[string]any{"name": "Commission", "kind": "earning", "amount": 5.0, "books_to": "commission", "effective_date": "2026-06-01"}
	require.NoError(t, normalizePayItem(item, 2))
	require.Equal(t, types.PayItemBooksToExpense, item["books_to"])
	item["kind"], item["books_to"] = "deduction", "commission"
	require.Error(t, normalizePayItem(item, 2))
}
