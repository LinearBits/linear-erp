package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Timesheet statuses whose entries attendance may still write; submitted and
// approved sheets are under review or paid from and are never changed.
var editableTimesheetStatuses = map[string]bool{"draft": true, "rejected": true}

// attendanceTimesheetCreator is created_by_id of a timesheet attendance sync
// opened for an employee with no user.
const attendanceTimesheetCreator = "system:attendance"

// attendanceTimesheetOwner is who a timesheet attendance sync opens is
// entered by: the employee's own user, never whoever recorded the attendance.
// Otherwise the HR member who keyed in a day could never approve the
// employee's timesheet (approval refuses whoever entered it).
func (s *DefaultService) attendanceTimesheetOwner(ctx context.Context, employeeID string) (string, error) {
	emp, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil {
		return "", fmt.Errorf("load timesheet employee: %w", err)
	}
	if user := strings.TrimSpace(mapString(emp, "user_id")); user != "" {
		return user, nil
	}
	return attendanceTimesheetCreator, nil
}

// entrySourceAttendance marks the timesheet entries attendance sync owns
// (timesheet_entries.source).
const entrySourceAttendance = "attendance"

// syncAttendanceTimesheet mirrors a closed attendance record (clock-in and
// clock-out) into the employee's timesheet so hourly pay sees the hours: it
// upserts one entry for this attendance in the draft timesheet covering that
// day, creating a draft for the day's pay period (the company's pay_frequency,
// else the calendar month) when none exists. A day inside a
// submitted or approved timesheet is left alone. Re-running it is a no-op, and
// an attendance that is no longer closed voids its entry. It must run inside
// the attendance write's transaction.
func (s *DefaultService) syncAttendanceTimesheet(ctx context.Context, att types.Attendance) error {
	if att.ID == "" || strings.TrimSpace(att.EmployeeID) == "" || att.WorkDate.IsZero() {
		return nil
	}
	crudPort := s.deps.CRUD
	scope := tenant.FromContext(ctx)
	tenantID, companyID := att.TenantID, att.CompanyID
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	if companyID == "" {
		companyID = scope.CompanyID
	}
	scoped := func(f map[string]any) map[string]any {
		if tenantID != "" {
			f["tenant_id"] = tenantID
		}
		if companyID != "" {
			f["company_id"] = companyID
		}
		return f
	}
	day := leaveDate(att.WorkDate)
	dayStr := day.Format("2006-01-02")

	if err := lockKey(ctx, "timesheet:"+att.EmployeeID); err != nil {
		return err
	}

	entries, _, err := crudPort.List(ctx, "TimesheetEntry", scoped(map[string]any{
		"employee_id":   att.EmployeeID,
		"work_date":     dayStr,
		"source":        entrySourceAttendance,
		"attendance_id": att.ID,
		"__full_row":    true, "__skip_total": true,
	}), 1, 0)
	if err != nil {
		return fmt.Errorf("find attendance timesheet entry: %w", err)
	}
	var entry map[string]any
	if len(entries) != 0 && isAttendanceEntry(entries[0]) && mapString(entries[0], "attendance_id") == att.ID {
		entry = entries[0]
	}

	payPeriod, err := s.companyPayPeriod(ctx, companyID)
	if err != nil {
		return err
	}
	periodFrom, periodTo := payPeriod.periodFor(day)
	sheets, err := s.employeeTimesheets(ctx, crudPort, scoped, att.EmployeeID, periodFrom, periodTo)
	if err != nil {
		return err
	}
	// Any submitted or approved timesheet covering the day locks it, even when
	// an overlapping draft also covers it.
	var covering map[string]any
	for _, ts := range sheets {
		from, to, ok := timesheetWindow(ts)
		if !ok || day.Before(from) || day.After(to) {
			continue
		}
		if covering == nil || !editableTimesheetStatuses[strings.ToLower(strings.TrimSpace(mapString(ts, "status")))] {
			covering = ts
		}
	}
	// Submit and approve lock the timesheet row: re-read the draft under that
	// lock so an entry cannot land in a timesheet submitted meanwhile.
	if covering != nil && editableTimesheetStatuses[strings.ToLower(strings.TrimSpace(mapString(covering, "status")))] {
		if covering, err = entityplugin.LockRow(ctx, crudPort, "Timesheet", mapString(covering, "id")); err != nil {
			return fmt.Errorf("lock covering timesheet: %w", err)
		}
	}
	if covering != nil && !editableTimesheetStatuses[strings.ToLower(strings.TrimSpace(mapString(covering, "status")))] {
		logging.InfraEvent(ctx, slog.LevelInfo, "hr.attendance.timesheet_locked",
			slog.String("employee_id", att.EmployeeID),
			slog.String("work_date", dayStr),
			slog.String("timesheet_id", mapString(covering, "id")),
		)
		return nil
	}

	closed := attendanceShiftPays(att)
	if !closed {
		if entry != nil && strings.ToLower(mapString(entry, "status")) != "voided" {
			_, err := crudPort.Update(ctx, "TimesheetEntry", mapString(entry, "id"), map[string]any{"status": "voided", "hours": 0})
			return err
		}
		return nil
	}
	hours := math.Round(att.ClockOut.Sub(*att.ClockIn).Hours()*100) / 100

	var timesheetID string
	if covering != nil {
		timesheetID = mapString(covering, "id")
	} else {
		from, to := draftTimesheetPeriod(day, periodFrom, periodTo, sheets)
		timesheetID = uuid.New().String()
		owner, err := s.attendanceTimesheetOwner(ctx, att.EmployeeID)
		if err != nil {
			return err
		}
		if _, err := crudPort.Create(ctx, "Timesheet", scoped(map[string]any{
			"id":            timesheetID,
			"name":          "Timesheet " + from.Format("2006-01-02") + " – " + to.Format("2006-01-02"),
			"employee_id":   att.EmployeeID,
			"period_start":  from.Format("2006-01-02"),
			"period_end":    to.Format("2006-01-02"),
			"status":        "draft",
			"created_by_id": owner,
		})); err != nil {
			return fmt.Errorf("create draft timesheet: %w", err)
		}
	}

	fields := map[string]any{
		"timesheet_id":  timesheetID,
		"source":        entrySourceAttendance,
		"attendance_id": att.ID,
		"description":   "Clocked attendance",
		"work_date":     dayStr,
		"clock_in":      att.ClockIn.UTC(),
		"clock_out":     att.ClockOut.UTC(),
		"hours":         hours,
		"status":        "active",
	}
	if entry != nil {
		_, err := crudPort.Update(ctx, "TimesheetEntry", mapString(entry, "id"), fields)
		return err
	}
	fields["id"] = uuid.New().String()
	fields["employee_id"] = att.EmployeeID
	fields["name"] = "Attendance " + dayStr
	_, err = crudPort.Create(ctx, "TimesheetEntry", scoped(fields))
	return err
}

// syncAttendanceTimesheetByID re-reads an attendance row written through the
// generic CRUD path and syncs it.
func (s *DefaultService) syncAttendanceTimesheetByID(ctx context.Context, id string) error {
	att, err := s.attendanceForSync(ctx, id)
	if err != nil || att == nil {
		return err
	}
	return s.syncAttendanceTimesheet(ctx, *att)
}

// releaseAttendanceTimesheetByID voids the timesheet entry of an attendance
// row that is being deleted, so its hours stop counting toward hourly pay
// (a submitted or approved timesheet is still left alone).
func (s *DefaultService) releaseAttendanceTimesheetByID(ctx context.Context, id string) error {
	att, err := s.attendanceForSync(ctx, id)
	if err != nil || att == nil {
		return err
	}
	att.ClockIn, att.ClockOut = nil, nil
	return s.syncAttendanceTimesheet(ctx, *att)
}

// releaseMovedAttendanceTimesheet voids the entry an attendance row wrote for
// its old employee/day when an update moves it to another employee or day;
// the after-update sync then writes the new day's entry.
func (s *DefaultService) releaseMovedAttendanceTimesheet(ctx context.Context, id string, next map[string]any) error {
	att, err := s.attendanceForSync(ctx, id)
	if err != nil || att == nil {
		return err
	}
	nextDay, ok := mapDate(next, "work_date")
	if !ok {
		nextDay = att.WorkDate
	}
	nextEmployee := strings.TrimSpace(mapString(next, "employee_id"))
	if nextEmployee == "" {
		nextEmployee = att.EmployeeID
	}
	if nextEmployee == att.EmployeeID && leaveDate(nextDay).Equal(leaveDate(att.WorkDate)) {
		return nil
	}
	att.ClockIn, att.ClockOut = nil, nil
	return s.syncAttendanceTimesheet(ctx, *att)
}

func (s *DefaultService) attendanceForSync(ctx context.Context, id string) (*types.Attendance, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	crudPort := s.deps.CRUD
	row, err := crudPort.Get(ctx, "Attendance", id)
	if err != nil || row == nil {
		return nil, err
	}
	att := types.Attendance{EmployeeID: mapString(row, "employee_id"), Status: mapString(row, "status")}
	att.ID, att.TenantID, att.CompanyID = mapString(row, "id"), mapString(row, "tenant_id"), mapString(row, "company_id")
	att.WorkDate, _ = mapDate(row, "work_date")
	if att.ClockIn, err = mapTimestamp(row, "clock_in"); err != nil {
		return nil, err
	}
	if att.ClockOut, err = mapTimestamp(row, "clock_out"); err != nil {
		return nil, err
	}
	return &att, nil
}

// mapTimestamp reads an optional timestamp stored as time.Time or text.
func mapTimestamp(m map[string]any, key string) (*time.Time, error) {
	switch v := m[key].(type) {
	case time.Time:
		if v.IsZero() {
			return nil, nil
		}
		return &v, nil
	case *time.Time:
		return v, nil
	case string:
		raw := strings.TrimSpace(v)
		if raw == "" {
			return nil, nil
		}
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05.999999Z07"} {
			if t, err := time.Parse(layout, raw); err == nil {
				return &t, nil
			}
		}
		return nil, fmt.Errorf("attendance %s is not a timestamp: %q", key, raw)
	}
	return nil, nil
}

// employeeTimesheets lists the employee's live timesheets overlapping [from, to].
func (s *DefaultService) employeeTimesheets(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	scoped func(map[string]any) map[string]any,
	employeeID string,
	from, to time.Time,
) ([]map[string]any, error) {
	filter := scoped(map[string]any{
		"employee_id":  employeeID,
		"period_start": map[string]any{"$lte": to.Format("2006-01-02")},
		"period_end":   map[string]any{"$gte": from.Format("2006-01-02")},
	})
	var out []map[string]any
	const page int32 = 100
	for offset := int32(0); ; offset += page {
		rows, _, err := crudPort.List(ctx, "Timesheet", filter, page, offset)
		if err != nil {
			return nil, fmt.Errorf("list employee timesheets: %w", err)
		}
		for _, ts := range rows {
			if mapString(ts, "employee_id") != employeeID || mapBool(ts, "voided") || mapBool(ts, "archived") {
				continue
			}
			if st := strings.ToLower(strings.TrimSpace(mapString(ts, "status"))); st == "archived" || st == "voided" {
				continue
			}
			out = append(out, ts)
		}
		if len(rows) < int(page) {
			return out, nil
		}
	}
}

func timesheetWindow(ts map[string]any) (time.Time, time.Time, bool) {
	from, okFrom := mapDate(ts, "period_start")
	to, okTo := mapDate(ts, "period_end")
	return from, to, okFrom && okTo && !to.Before(from)
}

func monthStart(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func monthEnd(day time.Time) time.Time { return monthStart(day).AddDate(0, 1, -1) }

// draftTimesheetPeriod is the day's pay period [from, to], shortened so it
// does not overlap the employee's other timesheets in that period.
func draftTimesheetPeriod(day, from, to time.Time, sheets []map[string]any) (time.Time, time.Time) {
	for _, ts := range sheets {
		sFrom, sTo, ok := timesheetWindow(ts)
		if !ok {
			continue
		}
		if sTo.Before(day) && !sTo.Before(from) {
			from = sTo.AddDate(0, 0, 1)
		}
		if sFrom.After(day) && !sFrom.After(to) {
			to = sFrom.AddDate(0, 0, -1)
		}
	}
	return from, to
}
