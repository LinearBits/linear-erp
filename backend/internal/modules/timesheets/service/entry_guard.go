package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// lockedTimesheetStatuses are under review or paid from: their entries are
// what the reviewer saw.
var lockedTimesheetStatuses = map[string]bool{"submitted": true, "approved": true}

// Entry sources: HR attendance sync writes "attendance" entries; everything
// written through the generic API is "manual".
const (
	sourceManual     = "manual"
	sourceAttendance = "attendance"
)

// TimesheetEntryConfig wires the generic TimesheetEntry writes (manual
// entries). An entry belongs to a timesheet of the company (the database
// gives it the timesheet's employee and keeps it inside the period); a
// manual entry for a day supersedes the attendance-created one in hourly pay;
// the attendance entry itself changes only through its attendance record;
// and no entry of a submitted or approved timesheet is created, changed or
// deleted.
func (s *Service) TimesheetEntryConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = NormalizeTimesheetEntryCreate
		cfg.NormalizeUpdate = crud.UpdateHookFromHook(NormalizeTimesheetEntryUpdate)
		cfg.BeforeCreate = s.guardEntryCreate
		cfg.BeforeUpdate = s.guardEntryUpdate
		cfg.BeforeDelete = s.guardEntryDelete
	}
}

func isAttendanceEntry(entry map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(conv.AsString(entry["source"])), sourceAttendance)
}

func (s *Service) guardEntryCreate(ctx context.Context, data map[string]any) error {
	data["source"] = sourceManual
	ts, err := s.entryTimesheet(ctx, data)
	if err != nil {
		return err
	}
	data["employee_id"] = conv.AsString(ts["employee_id"])
	return s.guardManualTime(ctx, "", data)
}

func (s *Service) guardEntryUpdate(ctx context.Context, id string, merged map[string]any) error {
	stored, err := s.storedEntry(ctx, id)
	if err != nil {
		return err
	}
	if isAttendanceEntry(stored) {
		return apperr.Conflict("an attendance entry changes through its attendance record; add a manual entry for the day instead")
	}
	if _, err := s.entryTimesheet(ctx, stored); err != nil {
		return err
	}
	merged["source"] = sourceManual
	ts, err := s.entryTimesheet(ctx, merged)
	if err != nil {
		return err
	}
	merged["employee_id"] = conv.AsString(ts["employee_id"])
	// A patch may carry one of hours, clock_in and clock_out: when one of them
	// changes, the three are checked together on the merged entry.
	if entryTimesChanged(stored, merged) {
		if err := checkEntryClocks(merged); err != nil {
			return err
		}
	}
	return s.guardManualTime(ctx, id, merged)
}

func entryTimesChanged(stored, merged map[string]any) bool {
	if conv.ToFloat64(stored["hours"]) != conv.ToFloat64(merged["hours"]) {
		return true
	}
	for _, field := range []string{"clock_in", "clock_out"} {
		zone := entryZone(stored[field], merged[field])
		before, hadBefore, errBefore := entryInstant(stored[field], zone)
		after, hasAfter, errAfter := entryInstant(merged[field], zone)
		if errBefore != nil || errAfter != nil || hadBefore != hasAfter || !before.Equal(after) {
			return true
		}
	}
	return false
}

func (s *Service) guardEntryDelete(ctx context.Context, id string) error {
	stored, err := s.storedEntry(ctx, id)
	if err != nil {
		return err
	}
	if isAttendanceEntry(stored) {
		return apperr.Conflict("an attendance entry changes through its attendance record")
	}
	_, err = s.entryTimesheet(ctx, stored)
	return err
}

func (s *Service) storedEntry(ctx context.Context, id string) (map[string]any, error) {
	row, err := s.deps.CRUD.Get(ctx, "TimesheetEntry", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFoundMsg("timesheet entry not found")
	}
	return row, nil
}

// entryTimesheet is the timesheet an entry belongs to: it must be one of the
// caller's company, and open for changes (not submitted or approved).
func (s *Service) entryTimesheet(ctx context.Context, entry map[string]any) (map[string]any, error) {
	id := strings.TrimSpace(conv.AsString(entry["timesheet_id"]))
	if id == "" {
		return nil, apperr.Validation("timesheet_id is required: an entry belongs to a timesheet")
	}
	// Locked for the write: submit and approve lock the same row, so an entry
	// cannot slip into a timesheet between its review and its approval.
	ts, err := entityplugin.LockRow(ctx, s.deps.CRUD, "Timesheet", id)
	if err != nil && apperr.ToCode(err) != apperr.CodeNotFound {
		return nil, err
	}
	if ts == nil || conv.AsString(ts["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return nil, apperr.Validation("timesheet_id is not a timesheet of this company")
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(ts["status"]))); lockedTimesheetStatuses[status] || status == "archived" || conv.ToBool(ts["archived"]) || conv.ToBool(ts["voided"]) {
		label := status
		if label == "" || label == "draft" || label == "rejected" {
			label = "archived or voided"
		}
		return nil, apperr.Conflict("the " + label + " timesheet " + conv.AsString(ts["name"]) + " cannot be changed")
	}
	return ts, nil
}

func (s *Service) guardManualTime(ctx context.Context, id string, entry map[string]any) error {
	if strings.EqualFold(strings.TrimSpace(conv.AsString(entry["status"])), "voided") {
		return nil
	}
	employeeID := strings.TrimSpace(conv.AsString(entry["employee_id"]))
	day, ok := entryDate(entry["work_date"])
	if employeeID == "" || !ok {
		return nil
	}
	scope := tenant.FromContext(ctx)
	filters := map[string]any{
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"employee_id":  employeeID,
		"source":       sourceManual,
		"status":       "active",
		"__skip_total": true,
	}
	liveSheets := map[string]bool{}
	isLiveSheet := func(sheetID string) (bool, error) {
		sheetID = strings.TrimSpace(sheetID)
		if sheetID == "" {
			return true, nil
		}
		if live, ok := liveSheets[sheetID]; ok {
			return live, nil
		}
		ts, err := s.deps.CRUD.Get(ctx, "Timesheet", sheetID)
		if err != nil {
			if apperr.ToCode(err) == apperr.CodeNotFound {
				liveSheets[sheetID] = false
				return false, nil
			}
			return false, err
		}
		st := strings.ToLower(strings.TrimSpace(conv.AsString(ts["status"])))
		live := ts != nil && st != "archived" && !conv.ToBool(ts["archived"]) && !conv.ToBool(ts["voided"])
		liveSheets[sheetID] = live
		return live, nil
	}
	counts := func(row map[string]any) (bool, error) {
		if conv.AsString(row["id"]) == id || conv.AsString(row["employee_id"]) != employeeID ||
			isAttendanceEntry(row) || entityplugin.StatusOf(row) == "voided" || conv.ToBool(row["voided"]) || conv.ToBool(row["archived"]) {
			return false, nil
		}
		return isLiveSheet(conv.AsString(row["timesheet_id"]))
	}
	dayKey := day.Format(time.DateOnly)
	filters["work_date"] = dayKey
	total := money.ToMinor(conv.ToFloat64(entry["hours"]), 2)
	err := s.scanEntries(ctx, filters, func(row map[string]any) error {
		rowDay, hasDay := entryDate(row["work_date"])
		if !hasDay || !rowDay.Equal(day) {
			return nil
		}
		okCount, err := counts(row)
		if err != nil {
			return err
		}
		if okCount {
			total += money.ToMinor(conv.ToFloat64(row["hours"]), 2)
		}
		if total > money.ToMinor(maxDayHours, 2) {
			return apperr.Validation("the employee's entries for " + dayKey + " would total more than 24 hours")
		}
		return nil
	})
	if err != nil {
		return err
	}
	zone := entryZone(entry["clock_in"], entry["clock_out"])
	from, hasStart, _ := entryInstant(entry["clock_in"], zone)
	to, hasEnd, _ := entryInstant(entry["clock_out"], zone)
	if !hasStart || !hasEnd {
		return nil
	}
	delete(filters, "work_date")
	filters["clock_in"] = map[string]any{"$lt": to.Format(time.RFC3339Nano)}
	filters["clock_out"] = map[string]any{"$gt": from.Format(time.RFC3339Nano)}
	return s.scanEntries(ctx, filters, func(row map[string]any) error {
		okCount, err := counts(row)
		if err != nil || !okCount {
			return err
		}
		zone := entryZone(row["clock_in"], row["clock_out"])
		start, hasStart, _ := entryInstant(row["clock_in"], zone)
		end, hasEnd, _ := entryInstant(row["clock_out"], zone)
		if hasStart && hasEnd && from.Before(end) && to.After(start) {
			return apperr.Conflict("this entry overlaps another clocked timesheet entry")
		}
		return nil
	})
}

func (s *Service) scanEntries(ctx context.Context, filters map[string]any, visit func(map[string]any) error) error {
	const batch = pagination.InternalScanBatch
	for offset := int32(0); ; offset += batch {
		rows, _, err := s.deps.CRUD.List(ctx, "TimesheetEntry", filters, batch, offset)
		if err != nil {
			return fmt.Errorf("check manual timesheet entries: %w", err)
		}
		for _, row := range rows {
			if err := visit(row); err != nil {
				return err
			}
		}
		if len(rows) < batch {
			return nil
		}
	}
}

func entryDate(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
	case *time.Time:
		if t == nil {
			return time.Time{}, false
		}
		return entryDate(*t)
	case string:
		raw := strings.TrimSpace(t)
		if len(raw) >= 10 {
			if d, err := time.Parse("2006-01-02", raw[:10]); err == nil {
				return d, true
			}
		}
	}
	return time.Time{}, false
}
