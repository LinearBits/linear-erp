//go:build integration

package http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	payJune = map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"}
	payJuly = map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31", "pay_date": "2026-07-31"}
)

func (f *payrollFlow) cancelRun(run map[string]any) {
	f.t.Helper()
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
}

func (f *payrollFlow) reverseRun(run map[string]any, on string) {
	f.t.Helper()
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong", "reversal_date": on})
}

func (f *payrollFlow) paidEntries(employeeID, runID any) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM timesheet_entries WHERE employee_id = $1 AND paid_in_run_id = $2`, employeeID, runID)
}

// Salaried staff are paid their extra hours on top of the salary once the
// company turns it on: from its day, once, and again after the run is undone.
func TestSalariedOvertimeThroughPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	f.call(flowRunner, "updateHRSettings", map[string]any{
		"weekend_days": []string{"friday", "saturday"}, "overtime_enabled": true, "overtime_after_hours": 8, "overtime_multiplier": 1.5,
	})
	sami := f.employee("Sami", map[string]any{"salary": 3000})
	mona := f.employee("Mona", map[string]any{"salary": 3000, "overtime_pay": "none"})
	for _, emp := range []string{sami, mona} {
		f.approvedHours(emp, "2026-06-02", 12) // before it starts
		f.approvedHours(emp, "2026-06-09", 10)
		f.approvedHours(emp, "2026-06-12", 4) // a Friday
		f.approvedHours(emp, "2026-06-16", 8)
	}
	off := f.run(payJune)
	require.EqualValues(t, 3000, f.slip(off["id"], sami)["gross_pay"], "off until the company turns it on")
	require.Zero(t, f.paidEntries(sami, off["id"]))
	f.cancelRun(off)

	require.Contains(t, f.refused(flowRunner, "updateHRSettings", map[string]any{"overtime_salaried_from": "2026-06-08"}, http.StatusUnprocessableEntity), "how many hours")
	require.Empty(t, f.call(flowRunner, "getHRSettings", map[string]any{})["overtime_salaried_from"], "nothing is saved")
	saved := f.call(flowRunner, "updateHRSettings", map[string]any{"overtime_salaried_from": "2026-06-08", "overtime_month_hours": 200, "overtime_rest_day_multiplier": 2})
	require.Equal(t, "2026-06-08", saved["overtime_salaried_from"])

	run := f.run(payJune)
	slip := f.slip(run["id"], sami)
	// 3000 / 200 = 15 an hour: 2 h at 1.5 and 4 h of a Friday at 2.
	require.EqualValues(t, 3000, slip["base_salary"])
	require.EqualValues(t, 3000+45+120, slip["gross_pay"])
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payslip_lines WHERE payslip_id = $1 AND name IN ('Overtime (2 h at 1.5×)', 'Work on a day off (4 h at 2×)')`, slip["id"]))
	require.Equal(t, 3, f.paidEntries(sami, run["id"]), "the days from the 8th on")
	require.EqualValues(t, 3000, f.slip(run["id"], mona)["gross_pay"])
	require.Zero(t, f.paidEntries(mona, run["id"]))
	f.approveRun(run["id"])

	f.today("2026-07-31")
	f.approvedHours(sami, "2026-06-23", 9) // approved after June was paid
	july := f.run(payJuly)
	require.EqualValues(t, 3000+22.5, f.slip(july["id"], sami)["gross_pay"], "the late hour, and June's not again")
	f.cancelRun(july)
	require.Equal(t, 1, f.count(`SELECT count(*) FROM timesheet_entries WHERE employee_id = $1 AND work_date = '2026-06-23' AND paid_in_run_id IS NULL`, sami))

	f.reverseRun(run, "2026-06-30")
	require.Zero(t, f.paidEntries(sami, run["id"]))
	require.EqualValues(t, 3000+45+120+22.5, f.slip(f.run(payJune)["id"], sami)["gross_pay"])
}

// Hours over the week's limit are overtime, counting the days an earlier run
// paid; and a day off corrected after it was paid is priced as it was paid.
func TestWeeklyOvertimeAndCorrectionsHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	f.call(flowRunner, "updateHRSettings", map[string]any{
		"weekend_days": []string{"friday", "saturday"}, "overtime_enabled": true, "overtime_after_hours": 24, "overtime_multiplier": 1.5,
		"overtime_weekly_after_hours": 30, "overtime_rest_day_multiplier": 2,
	})
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	// The week of Sunday 28 June runs into July: 27 hours in June.
	for _, day := range []string{"2026-06-28", "2026-06-29", "2026-06-30"} {
		f.approvedHours(hana, day, 9)
	}
	friday := f.approvedHours(hana, "2026-06-26", 5)
	june := f.run(payJune)
	require.EqualValues(t, 270+100, f.slip(june["id"], hana)["gross_pay"])
	f.approveRun(june["id"])

	f.today("2026-07-31")
	f.approvedHours(hana, "2026-07-01", 9) // 3 of them are left in the week
	july := f.run(payJuly)
	require.EqualValues(t, 30+6*15, f.slip(july["id"], hana)["gross_pay"])
	f.cancelRun(july)

	fixed := f.call(flowRunner, "correctPaidHours", map[string]any{"timesheet_id": friday, "work_date": "2026-06-26", "hours": 7, "reason": "forgot two hours"})
	require.EqualValues(t, 40, fixed["amount"], "two hours of a day off at twice the rate")
}

func (f *payrollFlow) attended(employeeID, day, status string, in *time.Time) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO attendance (id, tenant_id, company_id, employee_id, work_date, status, clock_in) VALUES ($1, $2, $3, $4, $5::date, $6, $7)`,
		id, f.tenantID, f.companyID, employeeID, day, status, in)
	return id
}

// Absence and lateness cost a salary only once the company says so, a day once,
// and it is given back when attendance is corrected or leave is approved after
// all. Undoing a run undoes both.
func TestAbsenceAndLatenessThroughPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	f.exec(`UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, f.companyID)
	cairo, err := time.LoadLocation("Africa/Cairo")
	require.NoError(t, err)
	at := func(day string, h, m int) *time.Time {
		d, err := time.ParseInLocation(time.DateOnly, day, cairo)
		require.NoError(t, err)
		d = d.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
		return &d
	}
	f.call(flowRunner, "updateHRSettings", map[string]any{"weekend_days": []string{"friday", "saturday"}, "workday_start": "09:00", "late_grace_minutes": 10, "standard_daily_hours": 8})
	// 22 working days in June: 200 a day.
	sami := f.employee("Sami", map[string]any{"salary": 4400})
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	f.approvedHours(hana, "2026-06-10", 8)
	f.attended(hana, "2026-06-09", "absent", nil)
	f.attended(sami, "2026-06-01", "absent", nil) // before it starts
	f.attended(sami, "2026-06-09", "absent", nil)
	gone := f.attended(sami, "2026-06-10", "absent", nil)
	f.attended(sami, "2026-06-12", "absent", nil) // a Friday
	f.attended(sami, "2026-06-14", "late", at("2026-06-14", 10, 0))
	f.attended(sami, "2026-06-15", "late", at("2026-06-15", 12, 5))
	// The 15th started at noon for him.
	schedule := uuid.NewString()
	f.exec(`INSERT INTO schedules (id, tenant_id, company_id, name, start_date, end_date, timezone, status) VALUES ($1, $2, $3, 'June', '2026-06-14', '2026-06-20', 'Africa/Cairo', 'published')`, schedule, f.tenantID, f.companyID)
	f.exec(`INSERT INTO shifts (id, tenant_id, company_id, employee_id, schedule_id, shift_start, shift_end, status) VALUES ($1, $2, $3, $4, $5, $6, $7, 'published')`,
		uuid.NewString(), f.tenantID, f.companyID, sami, schedule, at("2026-06-15", 12, 0), at("2026-06-15", 20, 0))

	off := f.run(payJune)
	require.EqualValues(t, 4400, f.slip(off["id"], sami)["gross_pay"], "off until the company turns it on")
	f.cancelRun(off)

	f.refused(flowRunner, "updateHRSettings", map[string]any{"absence_deduction_from": "soon"}, http.StatusUnprocessableEntity)
	f.call(flowRunner, "updateHRSettings", map[string]any{"absence_deduction_from": "2026-06-07", "late_deduction_from": "2026-06-07"})
	run := f.run(payJune)
	slip := f.slip(run["id"], sami)
	require.EqualValues(t, 425, slip["unpaid_leave_deduction"], "two days, and an hour of eight")
	require.EqualValues(t, 3975, slip["gross_pay"])
	require.EqualValues(t, 80, f.slip(run["id"], hana)["gross_pay"], "hourly staff are paid by hours")
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payroll_leave_days WHERE payroll_run_id = $1 AND reason = 'absence' AND amount = 200 AND minutes IS NULL`, run["id"]))
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payroll_leave_days WHERE payroll_run_id = $1 AND reason = 'late' AND amount = 25 AND minutes = 60`, run["id"]))
	f.approveRun(run["id"])
	entries := f.journal("payroll-run:" + run["id"].(string))
	require.EqualValues(t, 3975+80, entries["6000"])

	// Sick leave approved after all for the 9th; on the 10th he came in late.
	// The settings are off by then: what was taken is still put right.
	f.today("2026-07-31")
	f.leave(sami, f.leaveType("Sick", true), "2026-06-09", "2026-06-09")
	f.exec(`UPDATE attendance SET status = 'late', clock_in = $2 WHERE id = $1`, gone, at("2026-06-10", 9, 30))
	july := f.run(payJuly)
	require.EqualValues(t, 4400+400-12.5, f.slip(july["id"], sami)["gross_pay"])
	f.cancelRun(july)
	f.call(flowRunner, "updateHRSettings", map[string]any{"absence_deduction_from": "", "late_deduction_from": ""})
	july = f.run(payJuly)
	require.EqualValues(t, 4800, f.slip(july["id"], sami)["gross_pay"])
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payroll_leave_days WHERE refunded_in_run_id = $1 AND status = 'refunded'`, july["id"]))
	f.approveRun(july["id"])
	f.reverseRun(july, "2026-07-31")
	require.Equal(t, 3, f.count(`SELECT count(*) FROM payroll_leave_days WHERE employee_id = $1 AND status = 'deducted'`, sami))
	f.requireTenantOnly("payroll_leave_days")
}
