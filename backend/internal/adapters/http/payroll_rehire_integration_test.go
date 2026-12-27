//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

var december = map[string]any{"period_start": "2026-12-01", "period_end": "2026-12-31"}

func (f *payrollFlow) decemberFinalPay(employee string) map[string]any {
	f.t.Helper()
	return f.run(map[string]any{"period_start": "2026-12-01", "period_end": "2026-12-31", "run_type": "final", "employee_ids": []string{employee}})
}

func (f *payrollFlow) employment(id string) map[string]any {
	f.t.Helper()
	return f.row(`SELECT employment_status, hire_date, termination_date FROM employees WHERE id = $1`, id)
}

// A departure saved by mistake and taken back leaves the employment as it was:
// they never stopped working.
func TestTakingBackADepartureKeepsTheHireDate(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-12-26")
	mona := f.employee("Mona", map[string]any{"salary": 3100, "hire_date": "2020-01-01"})
	omar := f.employee("Omar", map[string]any{"salary": 3100, "hire_date": "2020-01-01"})
	for _, id := range []string{mona, omar} {
		require.Equal(t, http.StatusOK, f.edit("Employee", id, map[string]any{"employment_status": "terminated"}))
		require.Equal(t, "2026-12-26", f.employment(id)["termination_date"])
	}
	kept := map[string]any{"employment_status": "active", "hire_date": "2020-01-01", "termination_date": nil}
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"employment_status": "active", "hire_date": "2020-01-01", "termination_date": "2026-12-26"}))
	require.Equal(t, kept, f.employment(mona))
	f.today("2026-12-27")
	require.Equal(t, http.StatusOK, f.edit("Employee", omar, map[string]any{"employment_status": "active"}))
	require.Equal(t, kept, f.employment(omar), "back on the day after the last one")

	run := f.run(december)
	require.EqualValues(t, 3100, f.slip(run["id"], mona)["gross_pay"])
}

// Somebody hired again after days away starts anew. The days they worked before
// are paid first: no run would pay them once the dates are replaced.
func TestRehireAfterAGapPaysTheEarlierDaysFirst(t *testing.T) {
	f := newPayrollFlow(t)
	leaver := func(name string, extra map[string]any) string {
		f.today("2026-12-10")
		row := map[string]any{"salary": 3100, "hire_date": "2020-01-01"}
		for k, v := range extra {
			row[k] = v
		}
		id := f.employee(name, row)
		require.Equal(t, http.StatusOK, f.edit("Employee", id, map[string]any{"employment_status": "resigned"}))
		f.today("2026-12-20")
		return id
	}
	back := map[string]any{"employment_status": "active"}
	rehired := map[string]any{"employment_status": "active", "hire_date": "2026-12-20", "termination_date": nil}

	mona := leaver("Mona", nil)
	rec := f.serveAs("admin", f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPut, "/Employee/"+mona, back)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "2026-12-10")
	require.Contains(t, rec.Body.String(), "final pay")

	named := leaver("Named", nil)
	require.Equal(t, http.StatusOK, f.edit("Employee", named, map[string]any{"employment_status": "active", "hire_date": "2026-12-20"}))
	require.Equal(t, rehired, f.employment(named))

	// Approved hours are paid whatever the dates, and nobody is owed no salary.
	for name, extra := range map[string]map[string]any{
		"Hourly": {"salary": nil, "salary_type": "hourly", "hourly_rate": 20}, "Unpaid": {"salary": nil},
	} {
		id := leaver(name, extra)
		require.Equal(t, http.StatusOK, f.edit("Employee", id, back), name)
		require.Equal(t, rehired, f.employment(id), name)
	}
	long := leaver("Left long ago", nil)
	f.exec(`UPDATE employees SET termination_date = '2024-03-31' WHERE id = $1`, long)
	require.Equal(t, http.StatusOK, f.edit("Employee", long, back))
	require.Equal(t, rehired, f.employment(long))

	final := f.decemberFinalPay(mona)
	require.EqualValues(t, 1000, f.slip(final["id"], mona)["gross_pay"])
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, back))
	require.Equal(t, rehired, f.employment(mona))

	// The month's run pays the days the final run did not.
	f.approveRun(final["id"])
	run := f.run(december)
	slip := f.slip(run["id"], mona)
	require.EqualValues(t, 1200, slip["gross_pay"], "20 to 31 December")
	require.EqualValues(t, 1200, f.slip(run["id"], named)["gross_pay"])
}

// A final run made before somebody's last day was put off pays them up to the
// old one; the month's run pays the rest.
func TestDaysAfterAFinalPayArePaidByTheMonth(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-12-08")
	mona := f.employee("Mona", map[string]any{"salary": 3100})
	gone := f.employee("Gone", map[string]any{"salary": 3100})
	for _, id := range []string{mona, gone} {
		require.Equal(t, http.StatusOK, f.edit("Employee", id, map[string]any{"employment_status": "resigned", "termination_date": "2026-12-10"}))
	}
	final := f.run(map[string]any{"period_start": "2026-12-01", "period_end": "2026-12-31", "run_type": "final", "employee_ids": []string{mona, gone}})
	require.EqualValues(t, 2000, final["total_gross"])
	f.approveRun(final["id"])
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"termination_date": "2026-12-20"}))
	f.employee("Stays", map[string]any{"salary": 3100})
	run := f.run(december)
	require.EqualValues(t, 1000, f.slip(run["id"], mona)["gross_pay"], "11 to 20 December")
	require.Equal(t, 0, f.count(`SELECT count(*) FROM payslips WHERE payroll_run_id = $1 AND employee_id = $2`, run["id"], gone))
	require.Contains(t, run["notes"], "FP-2026-12")
}
