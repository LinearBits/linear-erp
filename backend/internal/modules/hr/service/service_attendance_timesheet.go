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
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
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

// attendanceSheet is the timesheet side of an attendance record: the entry its
// hours are on, the timesheet covering its day (with a submitted or approved
// one first) and the pay period around it.
type attendanceSheet struct {
	tenantID, companyID  string
	day                  time.Time
	entry, covering      map[string]any
	sheets               []map[string]any
	periodFrom, periodTo time.Time
}

func (a attendanceSheet) scoped(f map[string]any) map[string]any {
	if a.tenantID != "" {
		f["tenant_id"] = a.tenantID
	}
	if a.companyID != "" {
		f["company_id"] = a.companyID
	}
	return f
}

// locked reports that the day is on a timesheet under review or approved.
func (a attendanceSheet) locked() bool {
	return a.covering != nil && !editableTimesheet(a.covering)
}

// paidHours are the hours the record's entry counts.
func (a attendanceSheet) paidHours() float64 {
	if a.entry == nil || strings.EqualFold(mapString(a.entry, "status"), "voided") {
		return 0
	}
	return conv.ToFloat64(a.entry["hours"])
}

func editableTimesheet(ts map[string]any) bool {
	return editableTimesheetStatuses[strings.ToLower(strings.TrimSpace(mapString(ts, "status")))]
}

// attendanceHours are the hours an attendance record adds to a timesheet.
func attendanceHours(att types.Attendance) float64 {
	if !attendanceShiftPays(att) {
		return 0
	}
	return math.Round(att.ClockOut.Sub(*att.ClockIn).Hours()*100) / 100
}

// attendanceSheetOf finds where an attendance record's hours belong and locks
// it: a draft timesheet cannot be submitted before the caller's transaction
// ends. It must run inside the attendance write's transaction.
func (s *DefaultService) attendanceSheetOf(ctx context.Context, att types.Attendance) (attendanceSheet, error) {
	crudPort := s.deps.CRUD
	scope := tenant.FromContext(ctx)
	out := attendanceSheet{tenantID: att.TenantID, companyID: att.CompanyID, day: leaveDate(att.WorkDate)}
	if out.tenantID == "" {
		out.tenantID = scope.TenantID
	}
	if out.companyID == "" {
		out.companyID = scope.CompanyID
	}
	if err := lockKey(ctx, "timesheet:"+att.EmployeeID); err != nil {
		return out, err
	}

	if att.ID != "" {
		entries, _, err := crudPort.List(ctx, "TimesheetEntry", out.scoped(map[string]any{
			"employee_id":   att.EmployeeID,
			"work_date":     out.day.Format(dateLayout),
			"source":        entrySourceAttendance,
			"attendance_id": att.ID,
			"__full_row":    true, "__skip_total": true,
		}), 1, 0)
		if err != nil {
			return out, fmt.Errorf("find attendance timesheet entry: %w", err)
		}
		if len(entries) != 0 && isAttendanceEntry(entries[0]) && mapString(entries[0], "attendance_id") == att.ID {
			out.entry = entries[0]
		}
	}

	payPeriod, err := s.companyPayPeriod(ctx, out.companyID)
	if err != nil {
		return out, err
	}
	out.periodFrom, out.periodTo = payPeriod.periodFor(out.day)
	out.sheets, err = s.employeeTimesheets(ctx, crudPort, out.scoped, att.EmployeeID, out.periodFrom, out.periodTo)
	if err != nil {
		return out, err
	}
	// Any submitted or approved timesheet covering the day locks it, even when
	// an overlapping draft also covers it.
	for _, ts := range out.sheets {
		from, to, ok := timesheetWindow(ts)
		if !ok || out.day.Before(from) || out.day.After(to) {
			continue
		}
		if out.covering == nil || !editableTimesheet(ts) {
			out.covering = ts
		}
	}
	// Submit, approve and reopen lock the timesheet row: re-read it under that
	// lock so an entry cannot land in a timesheet submitted meanwhile, and one
	// reopened meanwhile takes it.
	if out.covering != nil {
		if out.covering, err = entityplugin.LockRow(ctx, crudPort, "Timesheet", mapString(out.covering, "id")); err != nil {
			return out, fmt.Errorf("lock covering timesheet: %w", err)
		}
	}
	return out, nil
}

// syncAttendanceTimesheet mirrors a closed attendance record (clock-in and
// clock-out) into the employee's timesheet so hourly pay sees the hours: it
// upserts one entry for this attendance in the draft timesheet covering that
// day, creating a draft for the day's pay period (the company's pay_frequency,
// else the calendar month) when none exists. A day inside a submitted or
// approved timesheet is left alone; the record then names that timesheet
// (stampTimesheetLock). Re-running it is a no-op, and an attendance that is no
// longer closed voids its entry. It must run inside the attendance write's
// transaction.
func (s *DefaultService) syncAttendanceTimesheet(ctx context.Context, att types.Attendance) error {
	if att.ID == "" || strings.TrimSpace(att.EmployeeID) == "" || att.WorkDate.IsZero() {
		return nil
	}
	crudPort := s.deps.CRUD
	sheet, err := s.attendanceSheetOf(ctx, att)
	if err != nil {
		return err
	}
	dayStr := sheet.day.Format(dateLayout)
	if sheet.locked() {
		logging.InfraEvent(ctx, slog.LevelInfo, "hr.attendance.timesheet_locked",
			slog.String("employee_id", att.EmployeeID),
			slog.String("work_date", dayStr),
			slog.String("timesheet_id", mapString(sheet.covering, "id")),
		)
		return nil
	}

	entry := sheet.entry
	closed := attendanceShiftPays(att)
	if !closed {
		if entry != nil && strings.ToLower(mapString(entry, "status")) != "voided" {
			_, err := crudPort.Update(ctx, "TimesheetEntry", mapString(entry, "id"), map[string]any{"status": "voided", "hours": 0})
			return err
		}
		return nil
	}
	hours := attendanceHours(att)

	var timesheetID string
	if sheet.covering != nil {
		timesheetID = mapString(sheet.covering, "id")
	} else {
		from, to := draftTimesheetPeriod(sheet.day, sheet.periodFrom, sheet.periodTo, sheet.sheets)
		timesheetID = uuid.New().String()
		owner, err := s.attendanceTimesheetOwner(ctx, att.EmployeeID)
		if err != nil {
			return err
		}
		if err := createRecord(rulehooks.Settled(ctx), crudPort, "Timesheet", sheet.scoped(map[string]any{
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
	_, err = crudPort.Create(ctx, "TimesheetEntry", sheet.scoped(fields))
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
// row that is being deleted, so its hours stop counting toward hourly pay. A
// record whose hours are on a submitted or approved timesheet stays: nothing
// else would say why the timesheet pays them.
func (s *DefaultService) releaseAttendanceTimesheetByID(ctx context.Context, id string) error {
	att, err := s.attendanceForSync(ctx, id)
	if err != nil || att == nil {
		return err
	}
	return s.releaseAttendanceEntry(ctx, *att, "deleted")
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
	return s.releaseAttendanceEntry(ctx, *att, "moved")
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
	return attendanceFromRow(row)
}

func attendanceFromRow(row map[string]any) (*types.Attendance, error) {
	att := types.Attendance{EmployeeID: mapString(row, "employee_id"), Status: mapString(row, "status"), TimesheetLockedID: mapString(row, "timesheet_locked_id")}
	att.ID, att.TenantID, att.CompanyID = mapString(row, "id"), mapString(row, "tenant_id"), mapString(row, "company_id")
	att.WorkDate, _ = mapDate(row, "work_date")
	var err error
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
