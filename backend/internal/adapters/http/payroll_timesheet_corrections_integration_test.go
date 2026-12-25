//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// staff adds an hourly employee with a login and returns the employee and user.
func (f *payrollFlow) staff(name string, rate float64) (employeeID, userID string) {
	f.t.Helper()
	userID = uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status) VALUES ($1, $2, $3, 'x', $4, 'active')`,
		userID, f.tenantID, userID+"@example.test", name)
	return f.employee(name, map[string]any{"user_id": userID, "salary_type": "hourly", "hourly_rate": rate}), userID
}

// clocked clocks a user in and out on a day and returns the attendance.
func (f *payrollFlow) clocked(user, day string, from, to int) map[string]any {
	f.t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	require.NoError(f.t, err)
	was := f.clock.Fixed
	defer func() { f.clock.Fixed = was }()
	f.clock.Fixed = at.Add(time.Duration(from) * time.Hour)
	f.call(user, "clockAttendance", map[string]any{"action": "in"})
	f.clock.Fixed = at.Add(time.Duration(to) * time.Hour)
	return f.call(user, "clockAttendance", map[string]any{"action": "out"})
}

// save changes a record through the entity API and returns the status and row.
func (f *payrollFlow) save(method, path string, data map[string]any) (int, map[string]any) {
	f.t.Helper()
	rec := f.serve(f.entities, f.tenantID, f.companyID, flowRunner, method, "/"+path, data)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if inner, ok := out["data"].(map[string]any); ok {
		out = inner
	}
	return rec.Code, out
}

func (f *payrollFlow) notOnTimesheet() []any {
	f.t.Helper()
	items, ok := f.call(flowRunner, "getAttendanceNotOnTimesheet", map[string]any{"from": "2026-06-01", "to": "2026-07-31"})["items"].([]any)
	require.True(f.t, ok)
	return items
}

// Attendance changed after its timesheet was sent says which timesheet does
// not have it. Sending the timesheet back or reopening it takes the hours; one
// payroll already pays from stays as it is.
func TestReopenTimesheetTakesLateAttendanceHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana, hanaUser := f.staff("Hana", 10)
	shift := f.clocked(hanaUser, "2026-06-08", 8, 16)
	require.Nil(t, shift["timesheet_locked_id"])
	attendance := shift["id"].(string)
	sheet := f.row(`SELECT * FROM timesheets WHERE employee_id = $1`, hana)["id"].(string)
	hours := func() float64 {
		return f.row(`SELECT COALESCE(sum(hours), 0) AS hours FROM timesheet_entries WHERE timesheet_id = $1 AND status = 'active'`, sheet)["hours"].(float64)
	}
	require.EqualValues(t, 8, hours())
	f.call(hanaUser, "submitTimesheet", map[string]any{"id": sheet})

	// Sent, then the clock-out is corrected: saved, named, listed, not paid.
	code, saved := f.save(http.MethodPut, "Attendance/"+attendance, map[string]any{"clock_out": "2026-06-08T17:00:00Z"})
	require.Equal(t, http.StatusOK, code, saved)
	require.Equal(t, sheet, saved["timesheet_locked_id"])
	require.EqualValues(t, 8, hours())
	items := f.notOnTimesheet()
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.EqualValues(t, 9, item["attendance_hours"])
	require.EqualValues(t, 8, item["timesheet_hours"])
	require.Equal(t, "submitted", item["timesheet_status"])
	require.Equal(t, "Hana", item["employee_name"])
	require.Equal(t, false, item["paid"])

	// Sent back, the timesheet takes it.
	f.call(flowApprover, "rejectTimesheet", map[string]any{"id": sheet, "reason": "clock-out was wrong"})
	require.EqualValues(t, 9, hours())
	require.Empty(t, f.notOnTimesheet())
	require.Nil(t, f.row(`SELECT * FROM attendance WHERE id = $1`, attendance)["timesheet_locked_id"])
	f.call(hanaUser, "submitTimesheet", map[string]any{"id": sheet})
	f.call(flowApprover, "approveTimesheet", map[string]any{"id": sheet})

	// Clocking on a day of an approved timesheet still works, and says so.
	late := f.clocked(hanaUser, "2026-06-09", 9, 12)
	require.Equal(t, sheet, late["timesheet_locked_id"])
	require.Len(t, f.notOnTimesheet(), 1)
	// Hours on a locked timesheet cannot move to another day.
	code, _ = f.save(http.MethodPut, "Attendance/"+attendance, map[string]any{"work_date": "2026-07-08", "clock_in": "2026-07-08T08:00:00Z", "clock_out": "2026-07-08T17:00:00Z"})
	require.Equal(t, http.StatusConflict, code)
	// The mark is found by the system, not typed.
	code, _ = f.save(http.MethodPut, "Attendance/"+attendance, map[string]any{"timesheet_locked_id": sheet})
	require.NotEqual(t, http.StatusOK, code)

	reopen := map[string]any{"id": sheet, "reason": "9 June is missing"}
	f.refused(flowApprover, "reopenTimesheet", map[string]any{"id": sheet, "reason": " "}, http.StatusUnprocessableEntity)
	f.refused(hanaUser, "reopenTimesheet", reopen, http.StatusForbidden)
	other := uuid.NewString()
	rec := f.serve(f.fns, other, other, flowApprover, http.MethodPost, "/reopenTimesheet", reopen)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	// Payroll pays from it: it stays approved until that run is cancelled.
	june := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"}
	run := f.run(june)
	require.EqualValues(t, 90, f.slip(run["id"], hana)["gross_pay"])
	require.Contains(t, f.refused(flowApprover, "reopenTimesheet", reopen, http.StatusConflict), "payroll run already pays")
	require.Equal(t, true, f.notOnTimesheet()[0].(map[string]any)["paid"])
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})

	out := f.call(flowApprover, "reopenTimesheet", reopen)
	require.Equal(t, "draft", out["status"])
	stored := f.row(`SELECT * FROM timesheets WHERE id = $1`, sheet)
	require.Equal(t, "9 June is missing", stored["reopen_reason"])
	require.Equal(t, flowApprover, stored["reopened_by_id"])
	require.NotNil(t, stored["reopened_at"])
	require.EqualValues(t, 12, hours())
	require.Empty(t, f.notOnTimesheet())
	f.refused(flowApprover, "reopenTimesheet", reopen, http.StatusUnprocessableEntity)

	f.call(hanaUser, "submitTimesheet", map[string]any{"id": sheet})
	f.call(flowApprover, "approveTimesheet", map[string]any{"id": sheet})
	require.EqualValues(t, 120, f.slip(f.run(june)["id"], hana)["gross_pay"])
}

// Reopening a timesheet and running payroll at the same moment cannot both
// win: the run never pays from a timesheet that is a draft again.
func TestReopenTimesheetRacesPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana, _ := f.staff("Hana", 10)
	sheet := f.approvedHours(hana, "2026-06-08", 8)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		f.serve(f.fns, f.tenantID, f.companyID, flowApprover, http.MethodPost, "/reopenTimesheet", map[string]any{"id": sheet, "reason": "wrong day"})
	}()
	go func() {
		defer wg.Done()
		f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/processPayroll", map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	}()
	wg.Wait()
	require.Zero(t, f.count(`SELECT count(*) FROM timesheet_entries e JOIN timesheets t ON t.id = e.timesheet_id
		WHERE t.id = $1 AND t.status = 'draft' AND e.paid_in_run_id IS NOT NULL`, sheet))
}

// Hours wrong on a timesheet payroll has paid are settled by a pay item: the
// difference, once, with the next run, and given back when that run is undone.
func TestCorrectPaidHoursHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana, hanaUser := f.staff("Hana", 10)
	f.call(flowRunner, "updateHRSettings", map[string]any{"overtime_enabled": true, "overtime_after_hours": 8, "overtime_multiplier": 1.5})
	attendance := f.clocked(hanaUser, "2026-06-08", 8, 15)["id"].(string)
	sheet := f.row(`SELECT * FROM timesheets WHERE employee_id = $1`, hana)["id"].(string)
	fix := map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08", "hours": 10, "reason": "forgot to clock out"}
	f.call(hanaUser, "submitTimesheet", map[string]any{"id": sheet})
	f.call(flowApprover, "approveTimesheet", map[string]any{"id": sheet})
	require.Contains(t, f.refused(flowRunner, "correctPaidHours", fix, http.StatusConflict), "reopen it")

	june := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	require.EqualValues(t, 70, f.slip(june["id"], hana)["gross_pay"])
	f.approveRun(june["id"])
	code, saved := f.save(http.MethodPut, "Attendance/"+attendance, map[string]any{"clock_out": "2026-06-08T18:00:00Z"})
	require.Equal(t, http.StatusOK, code, saved)
	require.Len(t, f.notOnTimesheet(), 1)

	day := map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08"}
	paid := f.call(flowRunner, "getPaidHours", day)
	require.EqualValues(t, 7, paid["hours"])
	require.EqualValues(t, 10, paid["hourly_rate"])
	require.Equal(t, "Hana", paid["employee_name"])

	for _, bad := range []map[string]any{{"hours": 25}, {"hours": -1}, {"reason": ""}, {"work_date": "2026-08-01"}} {
		req := map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08", "hours": 10, "reason": "x"}
		for k, v := range bad {
			req[k] = v
		}
		f.refused(flowRunner, "correctPaidHours", req, http.StatusUnprocessableEntity)
	}
	other := uuid.NewString()
	rec := f.serve(f.fns, other, other, flowRunner, http.MethodPost, "/correctPaidHours", fix)
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

	// Two people correct the day at once: one pay item.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/correctPaidHours", fix).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	item := f.row(`SELECT * FROM payroll_pay_items WHERE source_type = 'timesheet' AND source_id = $1`, sheet)
	require.Equal(t, "draft", item["status"])
	require.Equal(t, "earning", item["kind"])
	require.EqualValues(t, 40, item["amount"], "one hour at 10 and two at 15")
	require.EqualValues(t, 3, item["correction_hours"])
	require.EqualValues(t, 10, f.call(flowRunner, "getPaidHours", day)["hours"])
	require.Empty(t, f.notOnTimesheet(), "corrected")

	// Hana's own correction is not hers to approve, nor its author's.
	f.refused(hanaUser, "approvePayrollPayItems", map[string]any{"id": item["id"]}, http.StatusForbidden)
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": item["id"]})
	july := map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31", "pay_date": "2026-07-31"}
	run := f.run(july)
	require.EqualValues(t, 40, f.slip(run["id"], hana)["gross_pay"])
	f.approveRun(run["id"])

	// Fewer hours than paid come off, down to what the day really was.
	fix["hours"], fix["reason"] = 6, "left early"
	down := f.call(flowRunner, "correctPaidHours", fix)
	require.Equal(t, "deduction", down["kind"])
	require.EqualValues(t, 50, down["amount"], "from 10 hours with overtime to 6")
	require.EqualValues(t, 10, down["hours_before"])

	// Undoing the run gives the correction back to the next one.
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong month", "reversal_date": "2026-07-31"})
	again := f.row(`SELECT * FROM payroll_pay_items WHERE id = $1`, item["id"])
	require.Equal(t, "approved", again["status"])
	require.EqualValues(t, 40, f.slip(f.run(july)["id"], hana)["gross_pay"])
	require.EqualValues(t, 70, f.slip(june["id"], hana)["gross_pay"], "an issued payslip does not change")

	// Nobody but hourly staff is paid by the hour.
	sami := f.employee("Sami", map[string]any{"salary": 3000})
	f.refused(flowRunner, "correctPaidHours", map[string]any{"timesheet_id": f.approvedHours(sami, "2026-06-08", 8), "work_date": "2026-06-08", "hours": 9, "reason": "x"}, http.StatusUnprocessableEntity)
}

// A paid day that turns out to have been leave: the hours are corrected to
// none and the leave is approved. The hours come off and the leave is paid.
func TestCorrectedDayCanBePaidAsLeaveHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	sheet := f.approvedHours(hana, "2026-06-08", 8)
	june := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	require.EqualValues(t, 80, f.slip(june["id"], hana)["net_pay"])
	f.approveRun(june["id"])

	item := f.call(flowRunner, "correctPaidHours", map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08", "hours": 0, "reason": "she was on leave"})
	f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": item["pay_item_id"]})
	f.leave(hana, f.leaveType("Annual", true), "2026-06-08", "2026-06-08")
	f.approvedHours(hana, "2026-07-01", 8)
	july := f.run(map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31", "pay_date": "2026-07-31"})
	slip := f.slip(july["id"], hana)
	require.EqualValues(t, 160, slip["gross_pay"], "a day worked and a day of leave")
	require.EqualValues(t, 80, slip["net_pay"], "less the day that was paid as worked")
}

// Hours are taken back at the rate they were paid at, whatever the employee
// earns by then.
func TestPaidHoursAreCorrectedAtTheRateTheyWerePaidHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary_type": "hourly", "hourly_rate": 10})
	sheet := f.approvedHours(hana, "2026-06-08", 8)
	june := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	require.EqualValues(t, 80, f.slip(june["id"], hana)["net_pay"])
	f.approveRun(june["id"])
	f.exec(`UPDATE employees SET hourly_rate = 15 WHERE id = $1`, hana)

	require.EqualValues(t, 10, f.call(flowRunner, "getPaidHours", map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08"})["hourly_rate"])
	item := f.call(flowRunner, "correctPaidHours", map[string]any{"timesheet_id": sheet, "work_date": "2026-06-08", "hours": 0, "reason": "she was not in"})
	require.EqualValues(t, 80, item["amount"])
}
