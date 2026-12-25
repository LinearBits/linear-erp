//go:build integration

package http_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// leaverSettings are figures made up for the tests: the product ships none.
func (f *payrollFlow) leaverSettings() {
	f.t.Helper()
	f.call(flowRunner, "updateHRSettings", map[string]any{
		"leaving_month_days":            30,
		"end_of_service_tiers":          []map[string]any{{"from_years": 0, "amount": 10, "unit": "days"}, {"from_years": 1, "amount": 0.5, "unit": "months"}},
		"end_of_service_resigned_tiers": []map[string]any{{"from_years": 0, "percent": 50}},
		"end_of_service_taxable":        false,
	})
}

func (f *payrollFlow) paidOutLeave(name, how string, days float64) string {
	f.t.Helper()
	id := f.leaveType(name, true)
	f.exec(`UPDATE leave_types SET days_per_year = $2, leaving_payout = $3 WHERE id = $1`, id, days, how)
	return id
}

func settlementOf(answer map[string]any) map[string]any {
	found, _ := answer["settlement"].(map[string]any)
	return found
}

// A leaver is settled once: leave, end of service, other pay and equipment are
// prepared by one person, approved by another, paid by the final run with the
// salary and the loan, and undone in the opposite order.
func TestFinalSettlementThroughTheFinalRun(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-20")
	f.leaverSettings()
	annual := f.paidOutLeave("Annual", "earned", 24)
	f.paidOutLeave("Sick", "none", 15)
	mona := f.employee("Mona", map[string]any{"salary": 3000, "hire_date": "2024-07-01", "employee_number": "E-1"})
	f.exec(`INSERT INTO leave_balances (id, tenant_id, company_id, employee_id, leave_type_id, year, balance, used_days) VALUES ($1, $2, $3, $4, $5, 2026, 20, 4)`,
		uuid.NewString(), f.tenantID, f.companyID, mona, annual)
	loan := f.create(flowRunner, "EmployeeLoan", map[string]any{"employee_id": mona, "kind": "loan", "principal": 600, "installment_amount": 100, "first_deduction_date": "2026-06-30"})
	f.call(flowApprover, "approveEmployeeLoan", map[string]any{"id": loan})
	f.call(flowApprover, "payOutEmployeeLoan", map[string]any{"id": loan, "payment_date": "2026-06-20", "payment_method": "cash"})

	f.exec(`UPDATE employees SET termination_date = '2026-06-30', leaving_status = 'resigned' WHERE id = $1`, mona)

	require.Nil(t, f.call(flowRunner, "getFinalSettlement", map[string]any{"employee_id": mona})["settlement"])
	request := map[string]any{"employee_id": mona, "notes": "Handed in her badge", "lines": []map[string]any{
		{"line_type": "other_pay", "name": "Notice pay", "amount": 200},
		{"line_type": "equipment", "name": "Phone not returned", "amount": 150},
	}}
	draft := f.call(flowRunner, "prepareFinalSettlement", request)
	// 12 of the 24 days are earned by June 30, 4 are taken: 8 days at 100. Two
	// years earn 10 days and half a month, and she resigned: half of 2500.
	require.EqualValues(t, 2, draft["service_years"])
	lines := draft["lines"].([]any)
	require.Len(t, lines, 4)
	require.EqualValues(t, 800, lines[0].(map[string]any)["amount"])
	require.EqualValues(t, 8, lines[0].(map[string]any)["days"])
	require.EqualValues(t, 1250, lines[1].(map[string]any)["amount"])
	require.EqualValues(t, 2250, draft["total_pay"])
	require.EqualValues(t, 150, draft["total_deductions"])
	require.EqualValues(t, 600, draft["loans_owed"])
	again := f.call(flowRunner, "prepareFinalSettlement", request)
	require.Equal(t, draft["id"], again["id"], "preparing again replaces the draft")
	require.Equal(t, 4, f.count(`SELECT count(*) FROM final_settlement_lines WHERE settlement_id = $1`, draft["id"]))
	require.Equal(t, 0, f.count(`SELECT count(*) FROM payroll_pay_items WHERE source_type = 'final_settlement' AND company_id = $1`, f.companyID))

	// Four eyes, and what it was worked out from has to be still true.
	id := map[string]any{"id": draft["id"]}
	f.refused(flowRunner, "approveFinalSettlement", id, http.StatusForbidden)
	f.exec(`UPDATE leave_balances SET balance = 19, used_days = 5 WHERE employee_id = $1`, mona)
	f.refused(flowApprover, "approveFinalSettlement", id, http.StatusConflict)
	f.exec(`UPDATE leave_balances SET balance = 20, used_days = 4 WHERE employee_id = $1`, mona)

	// Two people approve at once: the lines are written once.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() {
			codes[i] = f.serve(f.fns, f.tenantID, f.companyID, flowApprover, http.MethodPost, "/approveFinalSettlement", id).Code
		})
	}
	wg.Wait()
	require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
	require.Equal(t, true, f.call(flowApprover, "approveFinalSettlement", id)["already_done"])
	require.Equal(t, 4, f.count(`SELECT count(*) FROM payroll_pay_items WHERE source_id = $1 AND status = 'approved' AND effective_date = '2026-06-30'`, draft["id"]))
	require.EqualValues(t, 12, f.row(`SELECT balance FROM leave_balances WHERE employee_id = $1`, mona)["balance"])
	require.Equal(t, 1, f.count(`SELECT count(*) FROM leave_balance_adjustments WHERE employee_id = $1 AND days = -8`, mona))
	f.refused(flowRunner, "prepareFinalSettlement", request, http.StatusConflict)
	item := f.row(`SELECT id FROM payroll_pay_items WHERE source_id = $1 LIMIT 1`, draft["id"])["id"]
	f.refused(flowApprover, "cancelPayrollPayItem", map[string]any{"id": item, "reason": "x"}, http.StatusConflict)
	require.Equal(t, http.StatusConflict, f.edit("Employee", mona, map[string]any{"termination_date": "2026-07-15"}), "the dates stay while it waits to be paid")

	// The final run pays the salary, the settlement and takes the whole loan.
	june := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "run_type": "final", "employee_ids": []string{mona}}
	run := f.run(june)
	slip := f.slip(run["id"], mona)
	require.EqualValues(t, 3000+2250, slip["gross_pay"])
	require.EqualValues(t, 150+600, slip["total_deductions"])
	require.EqualValues(t, 4500, slip["net_pay"])
	require.EqualValues(t, 3000+800+200, slip["taxable_pay"], "the award is not taxed, by the company's setting")
	paid := settlementOf(f.call(flowRunner, "getFinalSettlement", id))
	require.EqualValues(t, 0, paid["waiting"])
	require.Equal(t, run["run_number"], paid["runs"].([]any)[0].(map[string]any)["run_number"])
	f.refused(flowApprover, "cancelFinalSettlement", map[string]any{"id": draft["id"], "reason": "she stays"}, http.StatusConflict)
	f.approveRun(run["id"])
	require.EqualValues(t, 5250-150, f.journal("payroll-run:" + run["id"].(string))["6000"])

	// Back again: the run, then the settlement.
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "she stays", "reversal_date": "2026-06-30"})
	f.refused(flowApprover, "cancelFinalSettlement", id, http.StatusUnprocessableEntity)
	f.call(flowApprover, "cancelFinalSettlement", map[string]any{"id": draft["id"], "reason": "she stays"})
	require.Equal(t, true, f.call(flowApprover, "cancelFinalSettlement", map[string]any{"id": draft["id"], "reason": "she stays"})["already_done"])
	require.EqualValues(t, 20, f.row(`SELECT balance FROM leave_balances WHERE employee_id = $1`, mona)["balance"])
	require.Equal(t, 4, f.count(`SELECT count(*) FROM payroll_pay_items WHERE source_id = $1 AND status = 'cancelled'`, draft["id"]))
	require.Nil(t, f.call(flowRunner, "getFinalSettlement", map[string]any{"employee_id": mona})["settlement"])
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"termination_date": "2026-07-15"}))
	require.NotEqual(t, draft["id"], f.call(flowRunner, "prepareFinalSettlement", request)["id"])

	f.requireTenantOnly("final_settlements", "final_settlement_lines")
	other := newPayrollFlow(t)
	other.refused(flowRunner, "getFinalSettlement", map[string]any{"employee_id": mona}, http.StatusNotFound)
	other.refused(flowRunner, "getFinalSettlement", id, http.StatusNotFound)
	other.refused(flowRunner, "prepareFinalSettlement", request, http.StatusNotFound)
	other.refused(flowApprover, "approveFinalSettlement", id, http.StatusNotFound)
	other.refused(flowApprover, "cancelFinalSettlement", map[string]any{"id": draft["id"], "reason": "x"}, http.StatusNotFound)
}

// With nothing set, a leaver is owed nothing the system made up; what cannot be
// worked out says what is missing.
func TestFinalSettlementShipsWithoutFigures(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-20")
	account := uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, account, f.tenantID, account+"@example.test")
	omar := f.employee("Omar", map[string]any{"salary": 3000, "hire_date": "2016-01-01", "user_id": account})
	who := map[string]any{"employee_id": omar}
	require.Contains(t, f.call(flowRunner, "getFinalSettlement", who)["blocked"], "last working day")
	f.refused(flowRunner, "prepareFinalSettlement", who, http.StatusUnprocessableEntity)
	f.exec(`UPDATE employees SET termination_date = '2026-06-30' WHERE id = $1`, omar)
	leave := f.leaveType("Annual", true)
	f.exec(`UPDATE leave_types SET days_per_year = 21 WHERE id = $1`, leave)
	draft := f.call(flowRunner, "prepareFinalSettlement", who)
	require.Empty(t, draft["lines"])
	require.EqualValues(t, 0, draft["total_pay"])
	f.refused(flowApprover, "approveFinalSettlement", map[string]any{"id": draft["id"]}, http.StatusUnprocessableEntity)

	f.exec(`UPDATE leave_types SET leaving_payout = 'balance' WHERE id = $1`, leave)
	require.Contains(t, f.refused(flowRunner, "prepareFinalSettlement", who, http.StatusUnprocessableEntity), "divided by")
	f.call(flowRunner, "updateHRSettings", map[string]any{"leaving_month_days": 30})
	require.EqualValues(t, 2100, f.call(flowRunner, "prepareFinalSettlement", who)["total_pay"])
	f.refused(flowRunner, "updateHRSettings", map[string]any{"end_of_service_tiers": []map[string]any{{"from_years": 1, "amount": 1, "unit": "weeks"}}}, http.StatusUnprocessableEntity)

	// Nobody settles their own leaving.
	f.refused(account, "prepareFinalSettlement", who, http.StatusForbidden)
	f.refused(account, "approveFinalSettlement", map[string]any{"id": draft["id"]}, http.StatusForbidden)
}

// One run pays a leaver's settlement and a raise from the middle of the month out of
// two departments. Undoing it clears every account of every cost center, also
// after the people moved to another department.
func TestReversedPayrollClearsEveryCostCenter(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-20")
	f.leaverSettings()
	row := func(table string, columns map[string]any) string {
		id := uuid.NewString()
		names, marks, args := "id, tenant_id, company_id", "$1, $2, $3", []any{id, f.tenantID, f.companyID}
		for name, value := range columns {
			args = append(args, value)
			names, marks = names+", "+name, marks+fmt.Sprintf(", $%d", len(args))
		}
		f.exec(`INSERT INTO `+table+` (`+names+`) VALUES (`+marks+`)`, args...)
		return id
	}
	departments, centers := map[string]string{}, map[string]string{}
	for _, name := range []string{"Shop", "Office", "Depot"} {
		centers[name] = row("cost_centers", map[string]any{"code": name, "name": name, "status": "active"})
		departments[name] = row("departments", map[string]any{"name": name, "cost_center": name})
	}
	mona := f.employee("Mona", map[string]any{"salary": 3333.33, "hire_date": "2024-07-01", "department_id": departments["Shop"]})
	omar := f.employee("Omar", map[string]any{"salary": 2777.77, "department_id": departments["Office"]})
	f.call(flowRunner, "changeEmployeePay", map[string]any{"employee_id": omar, "effective_from": "2026-06-12", "salary": 3111.11, "reason": "raise"})
	f.exec(`UPDATE employees SET termination_date = '2026-06-17', leaving_status = 'resigned' WHERE id = $1`, mona)
	settled := f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona, "lines": []map[string]any{
		{"line_type": "other_pay", "name": "Notice pay", "amount": 200.01}, {"line_type": "equipment", "name": "Phone", "amount": 33.34},
	}})
	f.call(flowApprover, "approveFinalSettlement", map[string]any{"id": settled["id"]})

	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	f.approveRun(run["id"])
	booked := func() map[string]float64 {
		t.Helper()
		out := map[string]float64{}
		rows, err := f.db.Query(f.ctx, `SELECT regexp_replace(a.account_code, '^.*-', '') || ' ' || COALESCE(c.name, ''), round(sum(l.debit - l.credit), 2)::float8
			FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id JOIN chart_of_accounts a ON a.id = l.account_id LEFT JOIN cost_centers c ON c.id = l.cost_center_id
			WHERE j.company_id = $1 AND j.status IN ('posted', 'reversed') GROUP BY 1 HAVING abs(sum(l.debit - l.credit)) > 0.00001`, f.companyID)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var key string
			var net float64
			require.NoError(t, rows.Scan(&key, &net))
			out[key] = net
		}
		require.NoError(t, rows.Err())
		return out
	}
	before := booked()
	leaver, stayer := f.slip(run["id"], mona), f.slip(run["id"], omar)
	require.InDelta(t, conv.ToFloat64(leaver["gross_pay"])-33.34, before["6000 Shop"], 0.001, "%v", before)
	require.InDelta(t, conv.ToFloat64(stayer["gross_pay"]), before["6000 Office"], 0.001, "%v", before)
	require.Zero(t, before["6000 "], "%v", before)

	f.exec(`UPDATE employees SET department_id = $2 WHERE id = $1`, omar, departments["Depot"])
	f.exec(`UPDATE cost_centers SET status = 'inactive' WHERE id = $1`, centers["Shop"])
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong month", "reversal_date": "2026-06-30"})
	require.Empty(t, booked())
	f.call(flowApprover, "cancelFinalSettlement", map[string]any{"id": settled["id"], "reason": "she stays"})
}
