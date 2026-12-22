//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// A bonus, a penalty and pay held for somebody else go through approval, the
// month's run, its journal, and back again when the run is reversed.
func TestPayItemsThroughPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	mona := f.employee("Mona", map[string]any{"salary": 6000, "employee_number": "E-1"})
	item := func(data map[string]any) string {
		data["employee_id"] = mona
		return f.create(flowRunner, "PayrollPayItem", data)
	}
	bonus := item(map[string]any{"name": "Eid bonus", "kind": "earning", "amount": 1000, "effective_date": "2026-06-10"})
	penalty := item(map[string]any{"name": "Till shortage", "kind": "deduction", "amount": 250, "effective_date": "2026-06-12"})
	court := item(map[string]any{"name": "Court order", "kind": "deduction", "amount": 300, "books_to": "withheld", "effective_date": "2026-06-01"})
	later := item(map[string]any{"name": "July bonus", "kind": "earning", "amount": 50, "effective_date": "2026-07-01"})
	require.Equal(t, http.StatusForbidden, f.serve(f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/PayrollPayItem",
		map[string]any{"employee_id": mona, "name": "Gift", "amount": 5, "effective_date": "2026-06-10", "status": "approved"}).Code, "nobody creates an approved item")

	f.refused(flowRunner, "approvePayrollPayItems", map[string]any{"ids": []string{bonus}}, http.StatusForbidden)
	ids := []string{bonus, penalty, court, later}
	require.EqualValues(t, 4, f.call(flowApprover, "approvePayrollPayItems", map[string]any{"ids": ids})["approved"])
	require.EqualValues(t, 4, f.call(flowApprover, "approvePayrollPayItems", map[string]any{"ids": ids})["already_approved"])
	rec := f.serve(f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPut, "/PayrollPayItem/"+bonus, map[string]any{"amount": 9999})
	require.GreaterOrEqual(t, rec.Code, 400, "an approved item was edited: %s", rec.Body.String())

	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	slip := f.slip(run["id"], mona)
	require.EqualValues(t, 7000, slip["gross_pay"])
	require.EqualValues(t, 550, slip["total_deductions"])
	require.EqualValues(t, 6450, slip["net_pay"])
	require.EqualValues(t, 250, slip["cost_recovered"])
	require.Equal(t, 3, f.count(`SELECT count(*) FROM payroll_pay_items WHERE paid_in_run_id = $1 AND payslip_id = $2 AND status = 'in_run'`, run["id"], slip["id"]))
	require.Equal(t, "approved", f.row(`SELECT status FROM payroll_pay_items WHERE id = $1`, later)["status"])
	f.refused(flowApprover, "cancelPayrollPayItem", map[string]any{"id": bonus, "reason": "late"}, http.StatusConflict)

	f.call(flowApprover, "approvePayrollRun", map[string]any{"payroll_run_id": run["id"]})
	require.Equal(t, map[string]float64{"6000": 6750, "2130": -300, "2110": -6450}, f.journal("payroll-run:"+run["id"].(string)))
	require.EqualValues(t, 300, f.row(`SELECT outstanding FROM payroll_liabilities WHERE company_id = $1 AND liability = 'deductions'`, f.companyID)["outstanding"])

	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong bonus", "reversal_date": "2026-06-30"})
	require.Equal(t, 4, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1 AND status = 'approved' AND paid_in_run_id IS NULL AND payslip_id IS NULL`, f.companyID))
	f.call(flowApprover, "cancelPayrollPayItem", map[string]any{"id": bonus, "reason": "wrong amount"})
	again := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	require.EqualValues(t, 6000, f.slip(again["id"], mona)["gross_pay"])

	// Another company sees none of it.
	other := newPayrollFlow(t)
	require.Equal(t, http.StatusNotFound, other.serve(other.fns, other.tenantID, other.companyID, flowApprover, http.MethodPost, "/approvePayrollPayItems", map[string]any{"id": later}).Code)
	require.Equal(t, http.StatusNotFound, other.serve(other.fns, other.tenantID, other.companyID, flowApprover, http.MethodPost, "/cancelPayrollPayItem", map[string]any{"id": later, "reason": "x"}).Code)
	require.GreaterOrEqual(t, other.serve(other.entities, other.tenantID, other.companyID, flowRunner, http.MethodPost, "/PayrollPayItem",
		map[string]any{"employee_id": mona, "name": "Theirs", "amount": 5, "effective_date": "2026-06-01"}).Code, 400)
}

// What the pay cannot cover waits as an item of its own for the next run.
func TestPayItemDeductionCarriesForwardHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	emp := f.employee("Omar", map[string]any{"salary": 1000})
	id := f.create(flowRunner, "PayrollPayItem", map[string]any{"employee_id": emp, "name": "Broken till", "kind": "deduction", "amount": 1600, "effective_date": "2026-06-01"})
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": id})
	june := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	require.EqualValues(t, 0, f.slip(june["id"], emp)["net_pay"])
	require.Contains(t, june["notes"], "Broken till 600.00")
	rest := f.row(`SELECT * FROM payroll_pay_items WHERE split_from_id = $1`, id)
	require.EqualValues(t, 600, rest["amount"])
	require.Equal(t, "approved", rest["status"])
	f.call(flowApprover, "approvePayrollRun", map[string]any{"payroll_run_id": june["id"]})
	july := f.run(map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31"})
	require.EqualValues(t, 400, f.slip(july["id"], emp)["net_pay"])
}

// A bonus run and a final pay run share days with the regular one: nobody is
// paid the same days twice, and the runs are approved in order.
func TestOffCycleAndFinalRunsHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	stays := f.employee("Stays", map[string]any{"salary": 3000})
	left := f.employee("Left", map[string]any{"salary": 3000, "employment_status": "terminated", "termination_date": "2026-06-10"})
	june := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"}
	with := func(extra map[string]any) map[string]any {
		out := map[string]any{}
		for _, m := range []map[string]any{june, extra} {
			for k, v := range m {
				out[k] = v
			}
		}
		return out
	}
	approve := func(run map[string]any) {
		t.Helper()
		f.call(flowApprover, "approvePayrollRun", map[string]any{"payroll_run_id": run["id"]})
	}

	f.refused(flowRunner, "processPayroll", with(map[string]any{"run_type": "final"}), http.StatusUnprocessableEntity)
	final := f.run(with(map[string]any{"run_type": "final", "employee_ids": []string{left}}))
	require.Equal(t, "FP-2026-06", final["run_number"])
	require.EqualValues(t, 1000, final["total_net"])
	bonus := f.create(flowRunner, "PayrollPayItem", map[string]any{"employee_id": stays, "name": "Bonus", "amount": 500, "effective_date": "2026-06-15"})
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": bonus})
	approve(final)
	offCycle := f.run(with(map[string]any{"run_type": "off_cycle"}))
	require.Equal(t, "OC-2026-06", offCycle["run_number"])
	require.EqualValues(t, 500, offCycle["total_net"])
	f.refused(flowRunner, "processPayroll", june, http.StatusConflict) // the bonus run comes first
	approve(offCycle)
	regular := f.run(june)
	require.EqualValues(t, 3000, regular["total_net"], "the leaver's days and the bonus are paid by the other runs")
	require.Contains(t, regular["notes"], "FP-2026-06")
	f.refused(flowRunner, "processPayroll", june, http.StatusConflict)

	approve(regular)
	f.refused(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": offCycle["id"], "reason": "x", "reversal_date": "2026-06-30"}, http.StatusConflict)
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": regular["id"], "reason": "x", "reversal_date": "2026-06-30"})
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": offCycle["id"], "reason": "x", "reversal_date": "2026-06-30"})
}

func TestImportPayItemsHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	f.employee("Mona Ali", map[string]any{"salary": 6000, "employee_number": "E-1"})
	f.employee("Omar Said", map[string]any{"salary": 6000})
	importID := uuid.NewString()
	rows := []map[string]any{
		{"employee": "e-1", "name": "Commission", "amount": 120.5, "effective_date": "2026-06-10"},
		{"employee": "omar said", "name": "Late", "kind": "deduction", "amount": 40, "effective_date": "2026-06-10"},
	}
	bad := f.call(flowRunner, "importPayrollPayItems", map[string]any{"import_id": importID, "rows": append(rows[:1:1], map[string]any{"employee": "nobody", "name": "X", "amount": 1, "effective_date": "2026-06-10"})})
	require.Len(t, bad["errors"], 1)
	require.Equal(t, 0, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1`, f.companyID), "a file with a bad row writes nothing")

	// Two people press import at once: the file is written once.
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/importPayrollPayItems", map[string]any{"import_id": importID, "rows": rows})
		})
	}
	wg.Wait()
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payroll_pay_items WHERE company_id = $1 AND status = 'draft'`, f.companyID))
	require.Equal(t, true, f.call(flowRunner, "importPayrollPayItems", map[string]any{"import_id": importID, "rows": rows})["already_imported"])
}

// Dates on a salary component and on an employee's assignment of it.
func TestSalaryComponentDatesHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	emp := f.employee("Mona", map[string]any{"salary": 3000})
	housing := f.create(flowRunner, "SalaryComponent", map[string]any{"name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 600, "is_active": true, "applies_to": "selected"})
	assign := func(from, to any, amount float64) map[string]any {
		return map[string]any{"employee_id": emp, "salary_component_id": housing, "amount": amount, "starts_on": from, "ends_on": to}
	}
	f.create(flowRunner, "EmployeeSalaryComponent", assign(nil, "2026-06-15", 600))
	rec := f.serve(f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/EmployeeSalaryComponent", assign("2026-06-10", nil, 900))
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	f.create(flowRunner, "EmployeeSalaryComponent", assign("2026-06-16", nil, 900))
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	require.EqualValues(t, 3750, f.slip(run["id"], emp)["gross_pay"], "half a month at 600 and half at 900")
}
