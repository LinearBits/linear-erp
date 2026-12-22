//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// leave adds an approved leave request of a type.
func (f *payrollFlow) leave(employeeID, leaveType, from, to string) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status, days)
		VALUES ($1, $2, $3, $4, $5, $6::date, $7::date, 'approved', 1)`, id, f.tenantID, f.companyID, employeeID, leaveType, from, to)
	return id
}

func (f *payrollFlow) leaveType(name string, paid bool) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO leave_types (id, tenant_id, company_id, name, is_paid) VALUES ($1, $2, $3, $4, $5)`, id, f.tenantID, f.companyID, name, paid)
	return id
}

// approvedHours gives an employee an approved timesheet of one day.
func (f *payrollFlow) approvedHours(employeeID, day string, hours float64) string {
	f.t.Helper()
	sheet := uuid.NewString()
	f.exec(`INSERT INTO timesheets (id, tenant_id, company_id, employee_id, period_start, period_end, status) VALUES ($1, $2, $3, $4, $5::date, $5::date, 'approved')`,
		sheet, f.tenantID, f.companyID, employeeID, day)
	f.exec(`INSERT INTO timesheet_entries (id, tenant_id, company_id, timesheet_id, employee_id, work_date, hours) VALUES ($1, $2, $3, $4, $5, $6::date, $7)`,
		uuid.NewString(), f.tenantID, f.companyID, sheet, employeeID, day, hours)
	return sheet
}

func (f *payrollFlow) approveRun(runID any) {
	f.t.Helper()
	f.call(flowApprover, "approvePayrollRun", map[string]any{"payroll_run_id": runID})
}

// An hourly employee is paid approved paid leave: in a period of leave alone,
// for leave approved after its run, and never twice. Leave cancelled after it
// was paid comes off the next pay, and undoing a run undoes all of it.
func TestHourlyPaidLeaveThroughPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	annual, unpaid := f.leaveType("Annual", true), f.leaveType("Unpaid", false)
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	sami := f.employee("Sami", map[string]any{"salary_type": "monthly", "salary": 3000})
	// Before payroll paid hourly leave: it stays as it was.
	f.leave(hana, annual, "2026-03-02", "2026-03-02")
	// Mon 6 and Tue 7 April; Thu 9 April is typed into a timesheet already.
	paid := f.leave(hana, annual, "2026-04-06", "2026-04-07")
	f.leave(hana, annual, "2026-04-09", "2026-04-09")
	f.leave(hana, unpaid, "2026-04-13", "2026-04-13")
	f.leave(sami, annual, "2026-04-06", "2026-04-07")
	f.approvedHours(hana, "2026-04-09", 8)

	april := map[string]any{"period_start": "2026-04-01", "period_end": "2026-04-30", "pay_date": "2026-04-30"}
	run := f.run(april)
	slip := f.slip(run["id"], hana)
	require.EqualValues(t, 80, slip["base_salary"])
	require.EqualValues(t, 240, slip["gross_pay"])
	require.Equal(t, true, slip["is_hourly"])
	require.EqualValues(t, 3000, f.slip(run["id"], sami)["gross_pay"], "a salary already covers leave")
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payslip_lines WHERE payslip_id = $1 AND line_type = 'earning' AND name = 'Paid leave (2 days, 16 h)' AND amount = 160 AND is_taxable`, slip["id"]))
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payroll_paid_days WHERE payslip_id = $1 AND leave_request_id = $2 AND status = 'paid' AND hours = 8 AND amount = 80`, slip["id"], paid))

	// Cancelling the run frees the days; running it again pays them again.
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
	require.Zero(t, f.count(`SELECT count(*) FROM payroll_paid_days WHERE company_id = $1`, f.companyID))
	run = f.run(april)
	require.EqualValues(t, 240, f.slip(run["id"], hana)["gross_pay"])
	f.approveRun(run["id"])

	// 20 April is approved after the April run; 7 April is cancelled.
	f.leave(hana, annual, "2026-04-20", "2026-04-20")
	f.exec(`UPDATE leave_requests SET end_date = '2026-04-06' WHERE id = $1`, paid)
	f.approvedHours(hana, "2026-05-04", 20)
	may := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-31"})
	slip = f.slip(may["id"], hana)
	require.EqualValues(t, 200, slip["base_salary"])
	require.EqualValues(t, 80, slip["unpaid_leave_deduction"])
	require.EqualValues(t, 200, slip["gross_pay"], "20 h, a late day of leave, less the cancelled one")
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payroll_paid_days WHERE recovered_in_run_id = $1 AND paid_day = '2026-04-07' AND status = 'recovered'`, may["id"]))
	f.approveRun(may["id"])

	f.call(flowRunner, "reversePayrollRun", map[string]any{"payroll_run_id": may["id"], "reason": "wrong hours", "reversal_date": "2026-05-31"})
	require.Zero(t, f.count(`SELECT count(*) FROM payroll_paid_days WHERE payroll_run_id = $1`, may["id"]))
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payroll_paid_days WHERE payroll_run_id = $1 AND status = 'paid' AND recovered_in_run_id IS NULL`, run["id"]))
	again := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-31"})
	require.EqualValues(t, 200, f.slip(again["id"], hana)["gross_pay"])
}

// Public holidays are not paid until the company says so.
func TestHourlyHolidayPayHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	for _, day := range []string{"2026-04-01", "2026-04-02"} {
		f.exec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date) VALUES ($1, $2, $3, 'Holiday', $4::date)`, uuid.NewString(), f.tenantID, f.companyID, day)
	}
	f.approvedHours(hana, "2026-04-02", 6)
	april := map[string]any{"period_start": "2026-04-01", "period_end": "2026-04-30", "pay_date": "2026-04-30"}
	for _, step := range []struct {
		pay   string
		gross float64
	}{{"", 60}, {"when_not_worked", 60 + 80 + 20}, {"always", 60 + 160}} {
		if step.pay != "" {
			f.call(flowRunner, "updateHRSettings", map[string]any{"hourly_holiday_pay": step.pay})
		}
		run := f.run(april)
		require.EqualValues(t, step.gross, f.slip(run["id"], hana)["gross_pay"], "holiday pay %q", step.pay)
		f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
	}
	f.refused(flowRunner, "updateHRSettings", map[string]any{"hourly_holiday_pay": "double"}, 422)
}

// A company whose first payroll is somebody's final pay: the leave it paid is
// kept when a later run pays that person hours approved late.
func TestLeavePaidByTheFirstFinalRunStaysPaidHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10, "employment_status": "terminated", "termination_date": "2026-05-20"})
	f.leave(hana, f.leaveType("Annual", true), "2026-05-05", "2026-05-05")
	final := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-20", "run_type": "final", "employee_ids": []string{hana}})
	require.EqualValues(t, 80, f.slip(final["id"], hana)["gross_pay"])
	f.approveRun(final["id"])
	f.approvedHours(hana, "2026-05-12", 8)
	june := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	require.EqualValues(t, 80, f.slip(june["id"], hana)["gross_pay"])
}
