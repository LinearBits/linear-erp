package service

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) recordAttendance(ctx context.Context, req types.RecordAttendance) (*types.AttendanceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.recordAttendance")
	defer span.End()

	if strings.TrimSpace(req.EmployeeID) == "" {
		return nil, apperr.Validation("employee_id is required")
	}
	if req.WorkDate.IsZero() {
		return nil, apperr.Validation("work_date is required")
	}
	day := leaveDate(req.WorkDate)
	fields := map[string]any{
		"clock_in":  req.ClockIn,
		"clock_out": req.ClockOut,
		"status":    req.Status,
		"notes":     req.Notes,
	}
	side := "clock_in"
	if req.ClockOut != nil {
		side = "clock_out"
	}
	fields[side+"_source"], fields[side+"_register_id"] = req.Source, conv.NullIfEmpty(req.RegisterID)
	var row map[string]any
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := lockAttendance(txCtx, req.EmployeeID); err != nil {
			return err
		}
		shifts, err := s.attendanceOnDay(txCtx, req.EmployeeID, day)
		if err != nil {
			return err
		}
		for _, existing := range shifts {
			if existing.ClockIn == nil || (req.ClockIn != nil && req.ClockIn.Equal(*existing.ClockIn)) {
				row, err = s.attendance.Update(crud.WithModuleWrite(txCtx), existing.ID, fields)
				return err
			}
		}
		fields["employee_id"], fields["work_date"] = req.EmployeeID, day.Format(dateLayout)
		row, err = s.attendance.Create(txCtx, fields)
		return err
	})
	if err != nil {
		return nil, err
	}
	saved, err := conv.ToStructResult[types.Attendance](row)
	if err != nil {
		return nil, err
	}
	return types.MapAttendance(&saved), nil
}

func (s *DefaultService) lockAttendanceUpdate(ctx context.Context, id string, patch map[string]any) error {
	stored, err := s.attendanceForSync(ctx, id)
	if err != nil {
		return err
	}
	if stored == nil {
		return apperr.NotFound("Attendance", id)
	}
	ids := []string{stored.EmployeeID}
	if target := strings.TrimSpace(conv.AsString(patch["employee_id"])); target != "" && target != stored.EmployeeID {
		ids = append(ids, target)
	}
	sort.Strings(ids)
	for _, employeeID := range ids {
		if err := lockAttendance(ctx, employeeID); err != nil {
			return err
		}
	}
	current, err := s.attendanceForSync(ctx, id)
	if err != nil {
		return err
	}
	if current == nil {
		return apperr.NotFound("Attendance", id)
	}
	if current.EmployeeID != stored.EmployeeID {
		return apperr.Conflict("the attendance employee changed; reopen the record and retry")
	}
	markManualClock(patch, current)
	row, err := s.deps.CRUD.Get(ctx, "Attendance", id)
	if err != nil {
		return err
	}
	return s.stampTimesheetLock(ctx, row, patch)
}

// markManualClock marks the clock times a write sets by hand, so a corrected
// time never reads as one taken at a till. The clock itself says its source.
func markManualClock(data map[string]any, stored *types.Attendance) {
	if stored == nil {
		stored = &types.Attendance{}
	}
	for side, was := range map[string]*time.Time{"clock_in": stored.ClockIn, "clock_out": stored.ClockOut} {
		if _, sent := data[side]; !sent {
			continue
		}
		if _, clocked := data[side+"_source"]; clocked {
			continue
		}
		// A time that does not parse is refused by the write hook that follows.
		at, err := mapTimestamp(data, side)
		if err == nil && (at == nil && was == nil || at != nil && was != nil && at.Equal(*was)) {
			continue
		}
		data[side+"_register_id"] = nil
		data[side+"_source"] = types.ClockSourceManual
		if err == nil && at == nil {
			data[side+"_source"] = nil
		}
	}
}

func (s *DefaultService) checkAttendanceSpan(ctx context.Context, id string, doc map[string]any) error {
	start, _ := mapTimestamp(doc, "clock_in")
	day, _ := mapDate(doc, "work_date")
	if !day.IsZero() {
		shifts, err := s.attendanceOnDay(ctx, conv.AsString(doc["employee_id"]), day)
		if err != nil {
			return err
		}
		for _, other := range shifts {
			if other.ID != id && (start == nil || other.ClockIn == nil) {
				return apperr.Conflict("a whole-day attendance record cannot share a work date with another attendance record")
			}
		}
	}
	if start == nil {
		return nil
	}
	end, _ := mapTimestamp(doc, "clock_out")
	scope := tenant.FromContext(ctx)
	if id != "" {
		stored, err := s.attendanceForSync(ctx, id)
		if err != nil {
			return err
		}
		if stored != nil && stored.ClockIn != nil && start.Equal(*stored.ClockIn) && day.Equal(stored.WorkDate) {
			day = time.Time{}
		}
	}
	loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
	if !day.IsZero() && !companyday.Date(*start, loc).Equal(day) {
		return apperr.Validation("clock in must fall on the work date in the company timezone")
	}
	until := start.Add(maxShiftLength)
	if end != nil {
		until = *end
	}
	filters := map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": conv.AsString(doc["employee_id"]),
		"clock_in": map[string]any{
			"$gt": start.Add(-maxShiftLength).Format(time.RFC3339Nano),
			"$lt": until.Format(time.RFC3339Nano),
		},
		"__full_row": true, "__skip_total": true,
	}
	const batch = pagination.InternalScanBatch
	for offset := int32(0); ; offset += batch {
		rows, _, err := s.deps.CRUD.List(ctx, "Attendance", filters, batch, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) == id || conv.ToBool(row["archived"]) {
				continue
			}
			otherStart, err := mapTimestamp(row, "clock_in")
			if err != nil {
				return err
			}
			if otherStart == nil || !otherStart.Before(until) {
				continue
			}
			otherEnd, err := mapTimestamp(row, "clock_out")
			if err != nil {
				return err
			}
			otherUntil := otherStart.Add(maxShiftLength)
			if otherEnd != nil {
				otherUntil = *otherEnd
			}
			if otherUntil.After(*start) {
				return apperr.Conflict("the attendance overlaps another clocked attendance record")
			}
		}
		if len(rows) < batch {
			return nil
		}
	}
}

func (s *DefaultService) validateEmployeeInScope(ctx context.Context, employeeID string) error {
	_, err := s.employeeInScope(ctx, employeeID)
	return err
}

// employeeInScope loads an employee of the caller's tenant and company.
func (s *DefaultService) employeeInScope(ctx context.Context, employeeID string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	emp, err := s.Employees().Get(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if emp == nil ||
		strings.TrimSpace(conv.AsString(emp["tenant_id"])) != scope.TenantID ||
		strings.TrimSpace(conv.AsString(emp["company_id"])) != scope.CompanyID ||
		scope.CompanyID == "" {
		return nil, apperr.NotFound("Employee", employeeID)
	}
	return emp, nil
}

// employeeForCaller is employeeInScope for a caller who acts on the staff file
// itself: a role held to its own records reaches no colleague's.
func (s *DefaultService) employeeForCaller(ctx context.Context, employeeID, action string) (map[string]any, error) {
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if !s.authorizationPort().PassesDataScope(plugincaps.WithRecordAction(ctx, action), "Employee", employee) {
		return nil, apperr.NotFound("Employee", employeeID)
	}
	return employee, nil
}

// maxShiftLength bounds a single attendance record; anything longer is a
// missed clock-out, not a shift.
const maxShiftLength = 24 * time.Hour

// validateAttendanceTimes rejects clock-outs at or before clock-in and clock
// times that are not on (or overnight from) the work date.
func validateAttendanceTimes(workDate time.Time, clockIn, clockOut *time.Time) error {
	if clockOut != nil && clockIn == nil {
		return apperr.Validation("Clock in is required before clock out.")
	}
	if clockIn != nil && clockOut != nil {
		if !clockOut.After(*clockIn) {
			return apperr.Validation("Clock out must be after clock in.")
		}
		if clockOut.Sub(*clockIn) > maxShiftLength {
			return apperr.Validation("An attendance record cannot be longer than 24 hours.")
		}
	}
	if workDate.IsZero() {
		return nil
	}
	day := time.Date(workDate.Year(), workDate.Month(), workDate.Day(), 0, 0, 0, 0, time.UTC)
	// Allow a day of slack either side for time zones and overnight shifts.
	from, to := day.Add(-24*time.Hour), day.Add(48*time.Hour)
	for _, t := range []*time.Time{clockIn, clockOut} {
		if t != nil && (t.Before(from) || t.After(to)) {
			return apperr.Validation("Clock times must fall on the work date.")
		}
	}
	return nil
}

// attendanceStatuses are the statuses HR records a day with.
var attendanceStatuses = map[string]bool{"present": true, "absent": true, "late": true, "half_day": true, "on_leave": true}

// normalizeAttendanceStatus defaults a blank status to present and rejects
// unknown ones.
func normalizeAttendanceStatus(raw string) (string, error) {
	status := strings.ToLower(strings.TrimSpace(raw))
	if status == "" {
		return "present", nil
	}
	if !attendanceStatuses[status] {
		return "", apperr.Validation("status must be one of present, absent, late, half_day or on_leave")
	}
	return status, nil
}

// attendanceWriteHook guards generic Attendance creates/updates (the merged
// document on update): the employee belongs to the caller's company, the
// status is known and the clock times are consistent.
func (s *DefaultService) attendanceWriteHook(ctx context.Context, data map[string]any) error {
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employeeID == "" {
		return apperr.Validation("employee_id is required")
	}
	if err := s.validateEmployeeInScope(ctx, employeeID); err != nil {
		return err
	}
	status, err := normalizeAttendanceStatus(conv.AsString(data["status"]))
	if err != nil {
		return err
	}
	data["status"] = status
	if _, ok := data["hours"]; ok {
		return apperr.Validation("attendance hours come from the clock times")
	}
	return attendanceTimesHook(ctx, data)
}

// attendanceShiftPays is a closed clock span that should count toward hourly
// pay. Absent and on-leave days do not invent hours.
func attendanceShiftPays(att types.Attendance) bool {
	if att.ClockIn == nil || att.ClockOut == nil || !att.ClockOut.After(*att.ClockIn) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(att.Status)) {
	case "absent", "on_leave":
		return false
	default:
		return true
	}
}

// attendanceTimesHook applies validateAttendanceTimes to an attendance
// document.
func attendanceTimesHook(_ context.Context, data map[string]any) error {
	parse := func(key string) (*time.Time, error) {
		switch v := data[key].(type) {
		case nil:
			return nil, nil
		case time.Time:
			if v.IsZero() {
				return nil, nil
			}
			return &v, nil
		case *time.Time:
			if v != nil && v.IsZero() {
				return nil, nil
			}
			return v, nil
		case string:
			raw := strings.TrimSpace(v)
			if raw == "" {
				// A cleared form field is no time; "" is not a timestamp.
				data[key] = nil
				return nil, nil
			}
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05Z07:00", "2006-01-02"} {
				if t, err := time.Parse(layout, raw); err == nil {
					return &t, nil
				}
			}
			return nil, apperr.Validation(key + " must be a timestamp")
		default:
			return nil, apperr.Validation(key + " must be a timestamp")
		}
	}
	clockIn, err := parse("clock_in")
	if err != nil {
		return err
	}
	clockOut, err := parse("clock_out")
	if err != nil {
		return err
	}
	workDate, err := parse("work_date")
	if err != nil {
		return err
	}
	var wd time.Time
	if workDate != nil {
		wd = *workDate
	}
	if err := validateAttendanceTimes(wd, clockIn, clockOut); err != nil {
		return err
	}
	if clockIn != nil {
		data["clock_in"] = clockIn.UTC()
	}
	if clockOut != nil {
		data["clock_out"] = clockOut.UTC()
	}
	return nil
}
