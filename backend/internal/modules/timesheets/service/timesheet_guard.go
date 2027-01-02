package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// lifecycleFields change through submit/approve/reject/reopen; everything else on a
// submitted or approved timesheet is what the reviewer saw and is frozen.
var lifecycleFields = map[string]bool{
	"status": true, "submitted_at": true, "rejection_reason": true, "reopened_at": true, "reopened_by_id": true, "reopen_reason": true, "updated_at": true, "updated_by_id": true,
}

// TimesheetConfig wires the generic Timesheet writes: a timesheet belongs to
// one employee of the company and covers a period that does not overlap the
// employee's other timesheets; submitted and approved timesheets are frozen
// except for their lifecycle actions and cannot be deleted.
func (s *Service) TimesheetConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = NormalizeTimesheetCreate
		cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
			if err := NormalizeTimesheetUpdate(ctx, data); err != nil {
				return err
			}
			_, err := entityplugin.LockRow(ctx, s.deps.CRUD, "Timesheet", id)
			return err
		}
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			return s.checkTimesheet(ctx, "", data)
		}
		cfg.BeforeUpdate = s.guardTimesheetUpdate
		cfg.BeforeDelete = s.guardTimesheetDelete
		cfg.AfterLifecycle = guardTimesheetArchive
	}
}

func guardTimesheetArchive(_ context.Context, _ string, action string, row map[string]any) error {
	if status := entityplugin.StatusOf(row); action == crud.LifecycleArchive && lockedTimesheetStatuses[status] {
		return apperr.Conflict("a " + status + " timesheet cannot be archived")
	}
	return nil
}

// ProjectConfig refuses a project that ends before it starts: on create, and
// on update against the stored row merged with the patch (which may move one
// side only).
func (s *Service) ProjectConfig() entityplugin.EntityConfigMutator {
	period := func(_ context.Context, data map[string]any) error {
		return entityplugin.NormalizeDatePeriod(data, "start_date", "end_date")
	}
	return func(cfg *crud.EntityConfig) {
		cfg.BeforeCreate = period
		cfg.BeforeUpdate = crud.UpdateHookFromHook(period)
	}
}

func (s *Service) guardTimesheetUpdate(ctx context.Context, id string, merged map[string]any) error {
	stored, err := s.storedTimesheet(ctx, id)
	if err != nil {
		return err
	}
	storedStatus := strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	if storedStatus == "archived" || conv.ToBool(stored["archived"]) || conv.ToBool(stored["voided"]) {
		return apperr.Conflict("an archived or voided timesheet cannot be edited")
	}
	newStatus := strings.ToLower(strings.TrimSpace(conv.AsString(merged["status"])))
	if newStatus != "" && newStatus != storedStatus && !crud.IsLifecyclePersist(ctx) {
		return apperr.Validation("use the timesheet workflow actions to change status")
	}
	if lockedTimesheetStatuses[storedStatus] {
		for k, v := range merged {
			if lifecycleFields[k] {
				continue
			}
			old, ok := stored[k]
			if !ok {
				if v != nil {
					return apperr.Conflict(lockedTimesheetMessage(conv.AsString(stored["status"])))
				}
				continue
			}
			if !sameTimesheetValue(k, old, v) {
				return apperr.Conflict(lockedTimesheetMessage(conv.AsString(stored["status"])))
			}
		}
		return nil
	}
	// The patch may move one side of the period only: the order is checked on
	// the merged row.
	if err := entityplugin.NormalizeDatePeriod(merged, "period_start", "period_end"); err != nil {
		return err
	}
	if err := s.checkTimesheet(ctx, id, merged); err != nil {
		return err
	}
	return s.refuseStrandedEntries(ctx, id, stored, merged)
}

// refuseStrandedEntries refuses moving a timesheet that has entries to
// another employee, or shrinking its period past one of its entries. The
// database checks an entry against its timesheet only when the entry is
// written, and payroll pays an approved timesheet's entries by their own day:
// an entry left outside the period could be paid again from the timesheet
// that covers its day.
func (s *Service) refuseStrandedEntries(ctx context.Context, id string, stored, merged map[string]any) error {
	employeeMoved := strings.TrimSpace(conv.AsString(merged["employee_id"])) != strings.TrimSpace(conv.AsString(stored["employee_id"]))
	storedFrom, _ := entryDate(stored["period_start"])
	storedTo, _ := entryDate(stored["period_end"])
	from, _ := entryDate(merged["period_start"])
	to, _ := entryDate(merged["period_end"])
	if !employeeMoved && from.Equal(storedFrom) && to.Equal(storedTo) {
		return nil
	}
	const batch = pagination.InternalScanBatch
	filters := map[string]any{"timesheet_id": id, "__skip_total": true}
	for offset := int32(0); ; offset += batch {
		rows, err := s.deps.CRUD.ListData(ctx, "TimesheetEntry", filters, batch, offset)
		if err != nil {
			return fmt.Errorf("check timesheet entries: %w", err)
		}
		for _, entry := range rows {
			if conv.AsString(entry["timesheet_id"]) != id {
				continue
			}
			if employeeMoved {
				return apperr.Conflict("this timesheet has entries for its employee; delete them, or start a new timesheet for the other employee")
			}
			if day, ok := entryDate(entry["work_date"]); ok && (day.Before(from) || day.After(to)) {
				return apperr.Conflict("the timesheet has an entry on " + day.Format(time.DateOnly) + ", outside the new period; move or delete it first")
			}
		}
		if len(rows) < int(batch) {
			return nil
		}
	}
}

func (s *Service) guardTimesheetDelete(ctx context.Context, id string) error {
	stored, err := entityplugin.LockRow(ctx, s.deps.CRUD, "Timesheet", id)
	if err != nil {
		return err
	}
	if lockedTimesheetStatuses[strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))] {
		return apperr.Conflict("a " + conv.AsString(stored["status"]) + " timesheet cannot be deleted")
	}
	return nil
}

func (s *Service) storedTimesheet(ctx context.Context, id string) (map[string]any, error) {
	row, err := s.deps.CRUD.Get(ctx, "Timesheet", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFoundMsg("timesheet not found")
	}
	return row, nil
}

// checkTimesheet requires the employee (of the caller's company) and the
// period, and refuses a period overlapping another live timesheet of the
// same employee.
func (s *Service) checkTimesheet(ctx context.Context, id string, data map[string]any) error {
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if employeeID == "" {
		return apperr.Validation("employee_id is required")
	}
	if err := s.requireCompanyEmployee(ctx, employeeID); err != nil {
		return err
	}
	from, okFrom := entryDate(data["period_start"])
	to, okTo := entryDate(data["period_end"])
	if !okFrom || !okTo {
		return apperr.Validation("period_start and period_end are required")
	}
	scope := tenant.FromContext(ctx)
	filter := map[string]any{
		"employee_id":  employeeID,
		"company_id":   scope.CompanyID,
		"period_start": map[string]any{"$lte": to.Format("2006-01-02")},
		"period_end":   map[string]any{"$gte": from.Format("2006-01-02")},
		"status":       map[string]any{"$ne": "archived"},
		"__skip_total": true,
	}
	const batch = pagination.InternalScanBatch
	for offset := int32(0); ; offset += batch {
		rows, _, err := s.deps.CRUD.List(ctx, "Timesheet", filter, batch, offset)
		if err != nil {
			return fmt.Errorf("check overlapping timesheets: %w", err)
		}
		for _, ts := range rows {
			if conv.AsString(ts["id"]) == id || conv.AsString(ts["employee_id"]) != employeeID {
				continue
			}
			// Same rule as timesheets_employee_no_overlap.
			if st := strings.ToLower(strings.TrimSpace(conv.AsString(ts["status"]))); st == "archived" || conv.ToBool(ts["archived"]) || conv.ToBool(ts["voided"]) {
				continue
			}
			tsFrom, ok1 := entryDate(ts["period_start"])
			tsTo, ok2 := entryDate(ts["period_end"])
			if ok1 && ok2 && !tsTo.Before(from) && !tsFrom.After(to) {
				return apperr.Conflict("the employee already has a timesheet covering part of this period: " + conv.AsString(ts["name"]))
			}
		}
		if len(rows) < int(batch) {
			break
		}
	}
	return nil
}

func sameTimesheetValue(key string, old, next any) bool {
	if strings.HasPrefix(key, "period_") || key == "submitted_at" {
		if d1, ok1 := entryDate(old); ok1 {
			if d2, ok2 := entryDate(next); ok2 && d1.Equal(d2) {
				return true
			}
		}
	}
	return fmt.Sprint(old) == fmt.Sprint(next)
}

// requireCompanyEmployee fails unless employeeID is an employee of the
// caller's company.
func (s *Service) requireCompanyEmployee(ctx context.Context, employeeID string) error {
	emp, err := s.deps.CRUD.Get(ctx, "Employee", employeeID)
	if err != nil || emp == nil || conv.AsString(emp["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return apperr.Validation("employee_id is not an employee of this company")
	}
	return nil
}

// lockedTimesheetMessage says why a timesheet cannot be edited and what reopens it:
// a submitted one is sent back by its reviewer; an approved one is final.
func lockedTimesheetMessage(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), "submitted") {
		return "a submitted timesheet cannot be edited; the reviewer can reject it to send it back for changes"
	}
	return "an " + strings.ToLower(strings.TrimSpace(status)) + " timesheet cannot be edited"
}
