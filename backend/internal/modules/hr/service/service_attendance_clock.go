package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ownEmployeeID is the caller's employee record in the current company,
// resolved from the signed-in user (never from the request).
func (s *DefaultService) ownEmployeeID(ctx context.Context) (string, error) {
	row, err := s.ownEmployee(ctx)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "", apperr.Validation("your user is not linked to an employee record in this company")
	}
	return conv.AsString(row["id"]), nil
}

// clockDay is the attendance work date of a clock at now: the company's
// calendar date (its timezone, UTC when it has none), never the server's or
// the device's, so a 01:00 Cairo clock-in is dated that Cairo day.
func (s *DefaultService) clockDay(ctx context.Context, now time.Time) (time.Time, *time.Location) {
	loc := companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	return companyday.Date(now, loc), loc
}

// clockInStatus is late when the company sets a working-day start and the
// clock-in is after it plus the grace minutes, else present.
func (s *DefaultService) clockInStatus(ctx context.Context, day time.Time, loc *time.Location, at time.Time) (string, error) {
	settings, err := s.hrSettings(ctx, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return "", err
	}
	if limit, on := settings.LateAfter(day, loc); on && at.After(limit) {
		return "late", nil
	}
	return "present", nil
}

func (s *DefaultService) attendanceOnDay(ctx context.Context, employeeID string, day time.Time) ([]types.Attendance, error) {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
		"work_date": day.Format(dateLayout), "__full_row": true, "__skip_total": true,
	}
	var shifts []types.Attendance
	const batch = pagination.InternalScanBatch
	for offset := int32(0); ; offset += batch {
		rows, _, err := s.attendance.ListTyped(ctx, filters, batch, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !row.Archived && row.DeletedAt == nil && row.EmployeeID == employeeID && leaveDate(row.WorkDate).Equal(day) {
				shifts = append(shifts, row)
			}
		}
		if len(rows) < batch {
			return shifts, nil
		}
	}
}

// dayAttendance prefers an open shift, then the most recent completed shift.
func (s *DefaultService) dayAttendance(ctx context.Context, employeeID string, day time.Time) (*types.Attendance, error) {
	shifts, err := s.attendanceOnDay(ctx, employeeID, day)
	if err != nil {
		return nil, err
	}
	var current *types.Attendance
	for i := range shifts {
		row := &shifts[i]
		if isOpenAttendance(row) {
			return row, nil
		}
		if current == nil || (row.ClockIn != nil && (current.ClockIn == nil || row.ClockIn.After(*current.ClockIn))) {
			current = row
		}
	}
	return current, nil
}

func isOpenAttendance(a *types.Attendance) bool {
	return a != nil && a.ClockIn != nil && a.ClockOut == nil
}

func openAttendanceAt(a *types.Attendance, now time.Time) bool {
	return isOpenAttendance(a) && !a.ClockIn.After(now) && now.Sub(*a.ClockIn) <= maxShiftLength
}

// ClockAttendance clocks the signed-in user's employee in ("in") or out ("out").
func (s *DefaultService) ClockAttendance(ctx context.Context, req types.ClockAttendanceRequest) (*types.AttendanceResponse, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	return s.clock(ctx, employeeID, req.Action, types.ClockSourceWeb, "")
}

// ClockAtTill implements plugincaps.HRTillClockPort.
func (s *DefaultService) ClockAtTill(ctx context.Context, req plugincaps.TillClock) (plugincaps.TillClocked, error) {
	if strings.TrimSpace(req.RegisterID) == "" {
		return plugincaps.TillClocked{}, apperr.Validation("register_id is required")
	}
	if err := s.validateEmployeeInScope(ctx, req.EmployeeID); err != nil {
		return plugincaps.TillClocked{}, err
	}
	saved, err := s.clock(ctx, req.EmployeeID, req.Action, types.ClockSourceTill, req.RegisterID)
	if err != nil {
		return plugincaps.TillClocked{}, err
	}
	clocked := plugincaps.TillClocked{ClockOut: saved.ClockOut}
	if saved.ClockIn != nil {
		clocked.ClockIn = *saved.ClockIn
	}
	return clocked, nil
}

// clock records the employee's clock at the server's time. Clock-out closes
// the open shift, including an overnight shift.
func (s *DefaultService) clock(ctx context.Context, employeeID, action, source, registerID string) (*types.AttendanceResponse, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action != "in" && action != "out" {
		return nil, apperr.Validation(`action must be "in" or "out"`)
	}
	now := s.deps.Now(ctx).UTC().Truncate(time.Second)
	day, loc := s.clockDay(ctx, now)
	var out *types.AttendanceResponse
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// A double tap must not clock in twice or move the clock-in time.
		if err := lockAttendance(txCtx, employeeID); err != nil {
			return err
		}
		current, err := s.dayAttendance(txCtx, employeeID, day)
		if err != nil {
			return err
		}
		if action == "in" {
			if isOpenAttendance(current) {
				return apperr.Conflict("You are already clocked in.")
			}
			if current != nil && current.ClockOut != nil && current.ClockOut.After(now) {
				return apperr.Conflict("Clock-in must follow the last recorded clock-out.")
			}
			// An overnight shift still open from yesterday is clocked out, not
			// in again: a second open record would leave yesterday's unpaid.
			// Past the longest shift it is a missed clock-out, left for HR.
			previous, err := s.dayAttendance(txCtx, employeeID, day.AddDate(0, 0, -1))
			if err != nil {
				return err
			}
			if openAttendanceAt(previous, now) {
				return apperr.Conflict("You are still clocked in from your last shift. Clock out first.")
			}
			status := "present"
			if current == nil || current.ClockIn == nil {
				if status, err = s.clockInStatus(txCtx, day, loc, now); err != nil {
					return err
				}
			}
			out, err = s.recordAttendance(txCtx, types.RecordAttendance{
				EmployeeID: employeeID, WorkDate: day, ClockIn: &now, Status: status, Source: source, RegisterID: registerID,
			})
			return err
		}
		if !openAttendanceAt(current, now) {
			previous, err := s.dayAttendance(txCtx, employeeID, day.AddDate(0, 0, -1))
			if err != nil {
				return err
			}
			if !openAttendanceAt(previous, now) {
				if isOpenAttendance(previous) {
					return apperr.Validation("Your last shift is missing its clock out. Ask HR to correct it.")
				}
				return apperr.Validation("You are not clocked in.")
			}
			current = previous
		}
		out, err = s.recordAttendance(txCtx, types.RecordAttendance{
			EmployeeID: employeeID, WorkDate: current.WorkDate, ClockIn: current.ClockIn, ClockOut: &now,
			Status: firstNonBlank(current.Status, "present"), Notes: current.Notes, Source: source, RegisterID: registerID,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GetMyAttendance returns the signed-in user's attendance for the day, or an
// open record from the previous day (an overnight shift still running).
func (s *DefaultService) GetMyAttendance(ctx context.Context, req types.MyAttendanceRequest) (*types.MyAttendanceResponse, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	now := s.deps.Now(ctx)
	day, _ := s.clockDay(ctx, now)
	current, err := s.dayAttendance(ctx, employeeID, day)
	if err != nil {
		return nil, err
	}
	if !openAttendanceAt(current, now) {
		if previous, err := s.dayAttendance(ctx, employeeID, day.AddDate(0, 0, -1)); err != nil {
			return nil, err
		} else if openAttendanceAt(previous, now) {
			current = previous
		}
	}
	if current == nil {
		return &types.MyAttendanceResponse{}, nil
	}
	return &types.MyAttendanceResponse{Attendance: types.MapAttendance(current), ClockedIn: openAttendanceAt(current, now)}, nil
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
