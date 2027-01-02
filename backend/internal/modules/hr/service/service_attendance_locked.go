package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Attendance whose timesheet is locked: pay goes by the timesheet, so a clock
// time changed after it was sent or approved is saved but not paid. The record
// says so (attendance.timesheet_locked_id) until the timesheet takes it.

// stampTimesheetLock sets timesheet_locked_id on an attendance write: the
// submitted or approved timesheet of the day when it does not have the hours
// the record will hold, else nothing. stored is nil for a new record.
func (s *DefaultService) stampTimesheetLock(ctx context.Context, stored, patch map[string]any) error {
	merged := maps.Clone(stored)
	if merged == nil {
		merged = map[string]any{}
	}
	maps.Copy(merged, patch)
	patch["timesheet_locked_id"] = nil
	att, err := attendanceFromRow(merged)
	if err != nil || strings.TrimSpace(att.EmployeeID) == "" || att.WorkDate.IsZero() {
		// The write's own checks refuse it and say why.
		//nolint:nilerr // intentional fallback/not-found return
		return nil
	}
	sheet, err := s.attendanceSheetOf(ctx, *att)
	if err != nil {
		return err
	}
	if sheet.locked() && !sameHours(sheet.paidHours(), attendanceHours(*att)) {
		patch["timesheet_locked_id"] = mapString(sheet.covering, "id")
	}
	return nil
}

func sameHours(a, b float64) bool { return math.Abs(a-b) < 0.005 }

// releaseAttendanceEntry takes a record's hours off its timesheet before the
// record is deleted or moved to another day.
func (s *DefaultService) releaseAttendanceEntry(ctx context.Context, att types.Attendance, verb string) error {
	att.ClockIn, att.ClockOut = nil, nil
	if att.ID == "" || strings.TrimSpace(att.EmployeeID) == "" || att.WorkDate.IsZero() {
		return nil
	}
	sheet, err := s.attendanceSheetOf(ctx, att)
	if err != nil {
		return err
	}
	if sheet.locked() && sheet.paidHours() > 0 {
		return apperr.Conflict(fmt.Sprintf(
			"this record cannot be %s: its hours are on the %s timesheet %q. Send back or reopen the timesheet first. If payroll has paid it, mark the day absent and correct the paid hours",
			verb, strings.ToLower(mapString(sheet.covering, "status")), mapString(sheet.covering, "name")))
	}
	return s.syncAttendanceTimesheet(ctx, att)
}

// SyncTimesheetAttendance brings a timesheet that takes entries again up to
// date with the employee's attendance in its period.
func (s *DefaultService) SyncTimesheetAttendance(ctx context.Context, timesheetID string) error {
	sheet, err := s.deps.CRUD.Get(ctx, "Timesheet", timesheetID)
	if err != nil {
		return err
	}
	from, to, ok := timesheetWindow(sheet)
	if !ok || !editableTimesheet(sheet) {
		return nil
	}
	rows, err := s.attendanceBetween(ctx, map[string]any{"employee_id": mapString(sheet, "employee_id")}, from, to)
	if err != nil {
		return err
	}
	for _, row := range rows {
		att, err := attendanceFromRow(row)
		if err != nil {
			return err
		}
		if err := s.syncAttendanceTimesheet(ctx, *att); err != nil {
			return err
		}
		if att.TimesheetLockedID == "" {
			continue
		}
		if err := updateRecord(ctx, s.deps.CRUD, "Attendance", row, map[string]any{"timesheet_locked_id": nil}); err != nil {
			return err
		}
	}
	return nil
}

// attendanceBetween lists the company's live attendance rows of [from, to].
func (s *DefaultService) attendanceBetween(ctx context.Context, filter map[string]any, from, to time.Time) ([]map[string]any, error) {
	query := map[string]any{"work_date": map[string]any{"$gte": from.Format(dateLayout), "$lte": to.Format(dateLayout)}}
	maps.Copy(query, filter)
	rows, err := s.companyRows(ctx, "Attendance", query)
	if err != nil {
		return nil, err
	}
	live := rows[:0]
	for _, row := range rows {
		if !mapBool(row, "archived") {
			live = append(live, row)
		}
	}
	return live, nil
}

// companyRows lists every row of the caller's company matching filter.
func (s *DefaultService) companyRows(ctx context.Context, entity string, filter map[string]any) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	query := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__full_row": true, "__skip_total": true}
	maps.Copy(query, filter)
	var out []map[string]any
	const batch = pagination.InternalScanBatch
	for offset := int32(0); ; offset += batch {
		rows, _, err := s.deps.CRUD.List(ctx, entity, query, batch, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < batch {
			return out, nil
		}
	}
}

// maxLockedDaysRange bounds how far one getAttendanceNotOnTimesheet looks.
const maxLockedDaysRange = 100

// GetAttendanceNotOnTimesheet lists the days whose attendance changed after
// their timesheet was sent or approved and whose hours still differ, counting
// the pay items that corrected them since.
func (s *DefaultService) GetAttendanceNotOnTimesheet(ctx context.Context, req types.AttendanceNotOnTimesheetRequest) (*types.AttendanceNotOnTimesheetResponse, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		return nil, apperr.Forbidden("the hours to pay are for whoever may open timesheets or payroll")
	}
	// It tells what a colleague's timesheet and corrected hours say.
	quiet, auth := plugincaps.WithSilentPermissionCheck(ctx), s.authorizationPort()
	if auth.CheckPermission(quiet, "timesheet", plugincaps.ActionView) != nil && auth.CheckPermission(quiet, "payrollrun", plugincaps.ActionView) != nil {
		return nil, apperr.Forbidden("the hours to pay are for whoever may open timesheets or payroll")
	}
	from, errFrom := time.Parse(dateLayout, strings.TrimSpace(req.From))
	to, errTo := time.Parse(dateLayout, strings.TrimSpace(req.To))
	if errFrom != nil || errTo != nil || to.Before(from) || to.Sub(from) > maxLockedDaysRange*24*time.Hour {
		return nil, apperr.Validation(fmt.Sprintf("from and to are dates (YYYY-MM-DD) at most %d days apart", maxLockedDaysRange))
	}
	out := &types.AttendanceNotOnTimesheetResponse{Items: []types.AttendanceNotOnTimesheet{}}
	locked, err := s.attendanceBetween(ctx, map[string]any{"timesheet_locked_id": map[string]any{"$gt": ""}}, from, to)
	if err != nil {
		return nil, err
	}
	days := map[string]*types.AttendanceNotOnTimesheet{}
	employees, sheets := map[string]bool{}, map[string]bool{}
	for _, row := range locked {
		sheetID, employeeID := mapString(row, "timesheet_locked_id"), mapString(row, "employee_id")
		day, ok := mapDate(row, "work_date")
		key := dayKey(employeeID, day)
		if !ok || sheetID == "" || days[key] != nil {
			continue
		}
		days[key] = &types.AttendanceNotOnTimesheet{
			AttendanceID: mapString(row, "id"), EmployeeID: employeeID, WorkDate: day.Format(dateLayout), TimesheetID: sheetID,
		}
		employees[employeeID], sheets[sheetID] = true, true
	}
	if len(days) == 0 {
		return out, nil
	}
	if err := s.fillLockedDays(ctx, days, idList(employees), idList(sheets), from, to); err != nil {
		return nil, err
	}
	for _, item := range days {
		if item.TimesheetStatus != "" && !sameHours(item.AttendanceHours, item.TimesheetHours+item.CorrectedHours) {
			out.Items = append(out.Items, *item)
		}
	}
	sort.Slice(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.WorkDate != b.WorkDate {
			return a.WorkDate < b.WorkDate
		}
		return a.EmployeeName < b.EmployeeName
	})
	return out, nil
}

// fillLockedDays completes the days: who, the attendance hours of the whole
// day, and what its timesheet and pay corrections count.
func (s *DefaultService) fillLockedDays(ctx context.Context, days map[string]*types.AttendanceNotOnTimesheet, employeeIDs, sheetIDs []any, from, to time.Time) error {
	people, err := s.companyRows(ctx, "Employee", map[string]any{"id": map[string]any{"$in": employeeIDs}, "include_archived": true})
	if err != nil {
		return err
	}
	person := map[string]map[string]any{}
	for _, row := range people {
		person[mapString(row, "id")] = row
	}
	attendance, err := s.attendanceBetween(ctx, map[string]any{"employee_id": map[string]any{"$in": employeeIDs}}, from, to)
	if err != nil {
		return err
	}
	for _, row := range attendance {
		att, err := attendanceFromRow(row)
		if err != nil {
			return err
		}
		if item := days[dayKey(att.EmployeeID, att.WorkDate)]; item != nil {
			item.AttendanceHours = roundHours(item.AttendanceHours + attendanceHours(*att))
		}
	}
	sheetFilter := s.authorizationPort().ApplyDataScopeToFilters(ctx, "Timesheet", map[string]any{"id": map[string]any{"$in": sheetIDs}})
	timesheets, err := s.companyRows(ctx, "Timesheet", sheetFilter)
	if err != nil {
		return err
	}
	auth := s.authorizationPort()
	sheet := map[string]map[string]any{}
	for _, row := range timesheets {
		if !editableTimesheet(row) && auth.PassesDataScope(ctx, "Timesheet", row) {
			sheet[mapString(row, "id")] = row
		}
	}
	entries, err := s.companyRows(ctx, "TimesheetEntry", map[string]any{"timesheet_id": map[string]any{"$in": sheetIDs}})
	if err != nil {
		return err
	}
	paid := map[string]bool{}
	manual, clocked := map[string]float64{}, map[string]float64{}
	typed := map[string]bool{}
	for _, row := range entries {
		if mapString(row, "paid_in_run_id") != "" {
			paid[mapString(row, "timesheet_id")] = true
		}
		day, ok := mapDate(row, "work_date")
		if !ok || strings.EqualFold(mapString(row, "status"), "voided") || mapBool(row, "voided") || mapBool(row, "archived") {
			continue
		}
		key, hours := dayKey(mapString(row, "employee_id"), day), conv.ToFloat64(row["hours"])
		if isAttendanceEntry(row) {
			clocked[key] += hours
			continue
		}
		typed[key] = true
		manual[key] += hours
	}
	corrections, err := s.companyRows(ctx, "PayrollPayItem", map[string]any{
		"source_type": "timesheet", "source_id": map[string]any{"$in": sheetIDs}, "status": map[string]any{"$ne": "cancelled"},
	})
	if err != nil {
		return err
	}
	for _, row := range corrections {
		if day, ok := mapDate(row, "correction_date"); ok {
			if item := days[dayKey(mapString(row, "employee_id"), day)]; item != nil {
				item.CorrectedHours = roundHours(item.CorrectedHours + conv.ToFloat64(row["correction_hours"]))
			}
		}
	}
	for key, item := range days {
		employee, ts := person[item.EmployeeID], sheet[item.TimesheetID]
		item.EmployeeName = mapString(employee, "full_name")
		item.Hourly = strings.EqualFold(mapString(employee, "salary_type"), "hourly")
		item.TimesheetName = mapString(ts, "name")
		item.TimesheetStatus = strings.ToLower(mapString(ts, "status"))
		item.Paid = paid[item.TimesheetID]
		if item.TimesheetHours = roundHours(clocked[key]); typed[key] {
			// A typed entry replaces the day's clocked ones.
			item.TimesheetHours = roundHours(manual[key])
		}
	}
	return nil
}

func dayKey(employeeID string, day time.Time) string {
	return employeeID + "|" + day.Format(dateLayout)
}

func roundHours(h float64) float64 { return math.Round(h*100) / 100 }

func idList(ids map[string]bool) []any {
	out := make([]any, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	return out
}
