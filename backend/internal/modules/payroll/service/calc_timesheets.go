package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// timesheetHours are the approved hours a run pays each hourly employee and
// the entries they come from, which the run claims (paid_in_run_id).
type timesheetHours struct {
	hours map[string]float64
	// overtime is the part of hours over the company's overtime threshold
	// in a day (empty when overtime is off).
	overtime map[string]float64
	entries  map[string][]payrollHoursEntry // employee → paid entries
	// byDay are the hours of the employees whose pay changed on a date.
	byDay map[string]map[time.Time]dayHours
}

type dayHours struct{ hours, overtime float64 }

type payrollHoursEntry struct {
	id, employeeID, timesheetID string
	day                         time.Time
	hours                       float64
	attendance                  bool
}

func readPayrollHoursEntry(row map[string]any) (payrollHoursEntry, bool) {
	day, hasDay := mapDate(row, "work_date")
	hours, hasHours := mapFloatOK(row, "hours")
	return payrollHoursEntry{
		id: mapString(row, "id"), employeeID: mapString(row, "employee_id"), timesheetID: mapString(row, "timesheet_id"),
		day: day, hours: hours, attendance: isAttendanceEntry(row),
	}, hasDay && hasHours && hours >= 0 && !math.IsInf(hours, 0)
}

// approvedTimesheetHours sums, per hourly employee, the entries of their
// approved timesheets that no run has paid yet, dated up to the end of the
// pay period: hours approved after their own period's run are paid by the
// next one. On a day with a manual entry, the attendance-created entry does
// not count (it is claimed all the same, so it is never paid later).
// overtimeAfter > 0 splits off, per employee and day, the hours over it.
func approvedTimesheetHours(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	period payrollPeriod,
	employees []map[string]any,
	overtimeAfter float64,
) (timesheetHours, error) {
	out := timesheetHours{hours: map[string]float64{}, overtime: map[string]float64{}, entries: map[string][]payrollHoursEntry{}, byDay: map[string]map[time.Time]dayHours{}}
	hourly := map[string]map[string]any{}
	for _, emp := range employees {
		if everHourly(emp) {
			hourly[mapString(emp, "id")] = emp
		}
	}
	if len(hourly) == 0 {
		return out, nil
	}
	scoped := func(f map[string]any) map[string]any {
		f["company_id"] = companyID
		if tenantID != "" {
			f["tenant_id"] = tenantID
		}
		f["__skip_total"] = true
		return f
	}
	batch := int32(pagination.InternalScanBatch)

	var sheetIDs []any
	sheetFilter := scoped(map[string]any{
		"status":       "approved",
		"period_start": map[string]any{"$lte": period.end.Format("2006-01-02")},
	})
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "Timesheet", sheetFilter, batch, offset)
		if err != nil {
			return out, err
		}
		for _, ts := range page {
			if _, eligible := hourly[mapString(ts, "employee_id")]; eligible && strings.EqualFold(strings.TrimSpace(mapString(ts, "status")), "approved") {
				sheetIDs = append(sheetIDs, mapString(ts, "id"))
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	if len(sheetIDs) == 0 {
		return out, nil
	}

	type dayKey struct {
		emp string
		day time.Time
	}
	manualDays := map[dayKey]bool{}
	manualHours := map[dayKey]float64{}
	attendanceHours := map[dayKey]float64{}
	const chunk = 200
	for start := 0; start < len(sheetIDs); start += chunk {
		ids := sheetIDs[start:min(start+chunk, len(sheetIDs))]
		entryFilter := scoped(map[string]any{
			"timesheet_id": map[string]any{"$in": ids},
			"work_date":    map[string]any{"$lte": period.end.Format("2006-01-02")},
		})
		for offset := int32(0); ; offset += batch {
			page, _, err := crudPort.List(ctx, "TimesheetEntry", entryFilter, batch, offset)
			if err != nil {
				return out, err
			}
			for _, entry := range page {
				emp := mapString(entry, "employee_id")
				employee, eligible := hourly[emp]
				if !eligible || mapString(entry, "paid_in_run_id") != "" || !timesheetEntryCounts(entry) {
					continue
				}
				paidEntry, ok := readPayrollHoursEntry(entry)
				if !ok {
					return out, fmt.Errorf("timesheet entry %s has an invalid work date or hours", paidEntry.id)
				}
				if left, ok := mapDate(employee, "termination_date"); ok && paidEntry.day.After(left) {
					continue
				}
				// A salary already pays the day.
				if !isHourly(payOn(employee, paidEntry.day)) {
					continue
				}
				out.entries[emp] = append(out.entries[emp], paidEntry)
				key := dayKey{emp, paidEntry.day}
				if paidEntry.attendance {
					attendanceHours[key] += paidEntry.hours
					continue
				}
				// A manual 0-hour entry still supersedes the day's attendance.
				manualDays[key] = true
				manualHours[key] += paidEntry.hours
			}
			if len(page) < int(batch) {
				break
			}
		}
	}
	addDay := func(key dayKey, h float64) {
		day := dayHours{hours: h}
		if overtimeAfter > 0 && h > overtimeAfter {
			day.overtime = h - overtimeAfter
			out.overtime[key.emp] += day.overtime
		}
		out.hours[key.emp] += h
		if _, dated := hourly[key.emp][paySegmentsKey]; dated {
			if out.byDay[key.emp] == nil {
				out.byDay[key.emp] = map[time.Time]dayHours{}
			}
			out.byDay[key.emp][key.day] = day
		}
	}
	for key, h := range manualHours {
		addDay(key, h)
	}
	for key, h := range attendanceHours {
		if !manualDays[key] {
			addDay(key, h)
		}
	}
	return out, nil
}

// claimTimesheetEntries records runID as the run that pays the entries, in
// the run's payslip transaction. An entry another run claimed in the
// meantime fails the calculation (it would be paid twice).
func claimTimesheetEntries(ctx context.Context, crudPort plugincaps.CRUDPort, runID string, entries []payrollHoursEntry) error {
	const chunk = 200
	if err := lockApprovedTimesheets(ctx, crudPort, entries); err != nil {
		return err
	}
	for start := 0; start < len(entries); start += chunk {
		part := entries[start:min(start+chunk, len(entries))]
		in := make([]any, len(part))
		expected := make(map[string]payrollHoursEntry, len(part))
		for i, entry := range part {
			in[i] = entry.id
			expected[entry.id] = entry
		}
		rows, _, err := crudPort.ListForUpdate(ctx, "TimesheetEntry", map[string]any{"id": map[string]any{"$in": in}, "__skip_total": true}, int32(len(part)), 0)
		if err != nil {
			return err
		}
		if len(rows) != len(part) {
			return apperr.Conflict("timesheet entries of this run changed meanwhile; run payroll again")
		}
		for _, row := range rows {
			current, valid := readPayrollHoursEntry(row)
			if !valid || !timesheetEntryCounts(row) || current != expected[current.id] {
				return apperr.Conflict("timesheet entries of this run changed meanwhile; run payroll again")
			}
			if other := mapString(row, "paid_in_run_id"); other != "" && other != runID {
				return apperr.Conflict("timesheet hours of this run were paid by another run meanwhile; cancel this run and run payroll again")
			}
			if _, err := crudPort.Update(ctx, "TimesheetEntry", current.id, map[string]any{"paid_in_run_id": runID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// lockApprovedTimesheets locks the timesheets the entries come from: one that
// was reopened since the hours were read is not paid from. Reopening locks the
// timesheet before its entries too, so the two cannot deadlock.
func lockApprovedTimesheets(ctx context.Context, crudPort plugincaps.CRUDPort, entries []payrollHoursEntry) error {
	seen := map[string]bool{}
	var ids []any
	for _, entry := range entries {
		if !seen[entry.timesheetID] {
			seen[entry.timesheetID] = true
			ids = append(ids, entry.timesheetID)
		}
	}
	const chunk = 200
	for start := 0; start < len(ids); start += chunk {
		part := ids[start:min(start+chunk, len(ids))]
		rows, _, err := crudPort.ListForUpdate(ctx, "Timesheet", map[string]any{"id": map[string]any{"$in": part}, "__skip_total": true}, int32(len(part)), 0)
		if err != nil {
			return err
		}
		approved := 0
		for _, row := range rows {
			if strings.EqualFold(strings.TrimSpace(mapString(row, "status")), "approved") {
				approved++
			}
		}
		if approved != len(part) {
			return apperr.Conflict("a timesheet of this run was reopened meanwhile; run payroll again")
		}
	}
	return nil
}

// isAttendanceEntry reports whether HR's attendance sync wrote the entry
// (timesheet_entries.source "attendance").
func isAttendanceEntry(entry map[string]any) bool {
	return strings.EqualFold(mapString(entry, "source"), "attendance")
}

func timesheetEntryCounts(entry map[string]any) bool {
	if mapBool(entry, "voided") || mapBool(entry, "archived") {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(mapString(entry, "status")), "voided")
}
