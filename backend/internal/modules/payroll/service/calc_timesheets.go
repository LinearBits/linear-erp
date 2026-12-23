package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// timesheetHours are the approved hours a run pays by and the entries they
// come from, which the run claims (paid_in_run_id).
type timesheetHours struct {
	worked  map[string][]workedHours       // employee → hours by day and kind
	entries map[string][]payrollHoursEntry // employee → entries to claim
}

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

// approvedTimesheetHours reads, per employee, the entries of their approved
// timesheets that no run has paid yet, dated up to the end of the pay period:
// hours approved after their own period's run are paid by the next one. On a
// day with a manual entry, the attendance-created entry does not count (it is
// claimed all the same, so it is never paid later). A salary already pays the
// normal hours of a day, so salaried days are read only once the company pays
// salaried staff overtime. calendar reads the days off from a day on.
func approvedTimesheetHours(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
	period payrollPeriod,
	employees []map[string]any,
	settings hrsettings.Settings,
	calendar func(from, to time.Time) (workCalendar, error),
) (timesheetHours, error) {
	out := timesheetHours{worked: map[string][]workedHours{}, entries: map[string][]payrollHoursEntry{}}
	rules := overtimeRules{settings: settings}
	salaried := settings.OvertimeEnabled && settings.SalariedOvertime(period.end)
	staff := map[string]map[string]any{}
	for _, emp := range employees {
		if everHourly(emp) || (salaried && overtimeEligible(emp)) {
			staff[mapString(emp, "id")] = emp
		}
	}
	if len(staff) == 0 {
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
	limits := map[string]overtimeLimit{}
	sheetFilter := scoped(map[string]any{
		"status":       "approved",
		"period_start": map[string]any{"$lte": period.end.Format("2006-01-02")},
	})
	if settings.OvertimeTimesheetRule {
		sheetFilter["__full_row"] = true
	}
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "Timesheet", sheetFilter, batch, offset)
		if err != nil {
			return out, err
		}
		for _, ts := range page {
			if _, eligible := staff[mapString(ts, "employee_id")]; eligible && strings.EqualFold(strings.TrimSpace(mapString(ts, "status")), "approved") {
				sheetIDs = append(sheetIDs, mapString(ts, "id"))
				limits[mapString(ts, "id")] = rules.limitOf(ts)
			}
		}
		if len(page) < int(batch) {
			break
		}
	}

	unpaid, paid := map[string]*sheetDays{}, map[string]*sheetDays{}
	first := period.end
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
			for _, row := range page {
				emp := mapString(row, "employee_id")
				employee, eligible := staff[emp]
				if !eligible || !timesheetEntryCounts(row) {
					continue
				}
				entry, ok := readPayrollHoursEntry(row)
				if !ok {
					return out, fmt.Errorf("timesheet entry %s has an invalid work date or hours", entry.id)
				}
				if left, ok := mapDate(employee, "termination_date"); ok && entry.day.After(left) {
					continue
				}
				// A salary already pays the day, but for its overtime.
				if !isHourly(payOn(employee, entry.day)) && (!salaried || !overtimeEligible(employee) || !settings.SalariedOvertime(entry.day)) {
					continue
				}
				days := unpaid
				if mapString(row, "paid_in_run_id") != "" {
					days = paid
				} else {
					out.entries[emp] = append(out.entries[emp], entry)
					if entry.day.Before(first) {
						first = entry.day
					}
				}
				if days[emp] == nil {
					days[emp] = newSheetDays()
				}
				days[emp].add(entry, limits[entry.timesheetID])
			}
			if len(page) < int(batch) {
				break
			}
		}
	}
	if len(unpaid) == 0 {
		return out, nil
	}
	if rules.needsCalendar() {
		var err error
		// The week of the first day too: its paid days fill it.
		if rules.calendar, err = calendar(first.AddDate(0, 0, -6), period.end); err != nil {
			return out, err
		}
	}
	normal := rules
	normal.settings.OvertimeEnabled = false
	for emp, days := range unpaid {
		rules := rules
		if !overtimeEligible(staff[emp]) {
			rules = normal
		}
		out.worked[emp] = rules.classify(days.total(), paid[emp].total())
	}
	return out, nil
}

// sheetDays adds up the timesheet entries of an employee by day.
type sheetDays struct {
	manual, clocked map[time.Time]daySheet
}

func newSheetDays() *sheetDays {
	return &sheetDays{manual: map[time.Time]daySheet{}, clocked: map[time.Time]daySheet{}}
}

func (d *sheetDays) add(entry payrollHoursEntry, limit overtimeLimit) {
	days := d.manual
	if entry.attendance {
		days = d.clocked
	}
	day, seen := days[entry.day]
	if !seen {
		day = daySheet{limit: limit}
	}
	day.hours += entry.hours
	days[entry.day] = day
}

// total is the hours of each day: the manual entries where there are any (a
// manual 0-hour entry still supersedes the day's attendance), else the clocked
// ones.
func (d *sheetDays) total() map[time.Time]daySheet {
	if d == nil {
		return nil
	}
	out := maps.Clone(d.clocked)
	maps.Copy(out, d.manual)
	return out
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
