package service

import (
	"context"
	"strings"

	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Generic CRUD rules (the only other writers are the lifecycle functions):
//   - A schedule is created as a draft. Only drafts are deleted (their shifts
//     go with them); a published schedule is cancelled instead. A cancelled
//     schedule is read-only.
//   - A shift takes its schedule's status. Shifts of a draft or published
//     schedule may be added and edited; edits to a published shift are live
//     for the employee at once. A published shift is cancelled (cancelShift),
//     never deleted. A shift never moves to another schedule.
//   - One employee never holds two overlapping live shifts: the database
//     rejects it (shifts_employee_no_overlap), including concurrent writes.
//   - A company's own scheduling.roster_policy binds: a shift that breaks one of
//     its limits is not saved, nor is a schedule holding one published.

// ConfigureSchedule installs the schedule hooks on its generic CRUD config.
func (s *Service) ConfigureSchedule(cfg *crud.EntityConfig) {
	cfg.NormalizeCreate = s.NormalizeScheduleCreate
	cfg.NormalizeUpdate = crud.UpdateHookFromHook(NormalizeScheduleUpdate)
	cfg.BeforeUpdate = s.BeforeScheduleUpdate
	cfg.BeforeDelete = s.BeforeScheduleDelete
}

// ConfigureShift installs the shift hooks on its generic CRUD config.
func (s *Service) ConfigureShift(cfg *crud.EntityConfig) {
	cfg.NormalizeCreate = NormalizeShiftCreate
	cfg.NormalizeUpdate = crud.UpdateHookFromHook(NormalizeShiftUpdate)
	cfg.BeforeCreate = s.BeforeShiftCreate
	cfg.BeforeUpdate = s.BeforeShiftUpdate
	cfg.BeforeDelete = s.BeforeShiftDelete
}

// NormalizeScheduleCreate validates a new schedule; it always starts as a draft.
func (s *Service) NormalizeScheduleCreate(ctx context.Context, data map[string]any) error {
	if err := normalizeScheduleFields(data, false); err != nil {
		return err
	}
	if _, set := data["timezone"]; !set {
		port, err := s.port(ctx)
		if err != nil {
			return err
		}
		tz, err := companyTimezone(ctx, port)
		if err != nil {
			return err
		}
		data["timezone"] = tz
	}
	if _, err := periodOf(data); err != nil {
		return err
	}
	data["status"] = schedulingtypes.StatusDraft
	delete(data, "published_at")
	return nil
}

// NormalizeScheduleUpdate canonicalizes the fields present in a schedule patch.
func NormalizeScheduleUpdate(_ context.Context, data map[string]any) error {
	return normalizeScheduleFields(data, true)
}

// BeforeScheduleUpdate checks a schedule edit against the stored, locked row.
func (s *Service) BeforeScheduleUpdate(ctx context.Context, id string, doc map[string]any) error {
	port, err := s.port(ctx)
	if err != nil {
		return err
	}
	stored, err := lockSchedule(ctx, port, id)
	if err != nil {
		return err
	}
	status := statusOf(stored)
	if status == schedulingtypes.StatusCancelled {
		return apperr.Conflict("a cancelled schedule cannot be edited")
	}
	if statusOf(doc) != status {
		return apperr.Validation("a schedule's status changes only through publishSchedule or cancelSchedule")
	}
	doc["published_at"] = stored["published_at"]
	period, err := periodOf(doc)
	if err != nil {
		return err
	}
	if !periodChanged(stored, doc) {
		return nil
	}
	shifts, err := scheduleShifts(ctx, port, id)
	if err != nil {
		return err
	}
	for _, shift := range shifts {
		start, _, err := shiftWindow(shift)
		if err != nil {
			return err
		}
		if !period.contains(start) {
			return apperr.Validation("the schedule has a shift on " + start.In(period.loc).Format(entityplugin.DateOnlyLayout) +
				", outside the new dates; move or remove it first")
		}
	}
	return nil
}

func periodChanged(stored, doc map[string]any) bool {
	for _, field := range []string{"start_date", "end_date", "timezone"} {
		if strings.TrimSpace(conv.AsString(stored[field])) != strings.TrimSpace(conv.AsString(doc[field])) {
			return true
		}
	}
	return false
}

// BeforeScheduleDelete allows deleting drafts only.
func (s *Service) BeforeScheduleDelete(ctx context.Context, id string) error {
	port, err := s.port(ctx)
	if err != nil {
		return err
	}
	stored, err := lockSchedule(ctx, port, id)
	if err != nil {
		return err
	}
	if statusOf(stored) != schedulingtypes.StatusDraft {
		return apperr.Conflict("only a draft schedule can be deleted; cancel a published schedule instead")
	}
	return nil
}

// NormalizeShiftCreate canonicalizes a new shift's fields.
func NormalizeShiftCreate(_ context.Context, data map[string]any) error {
	if err := normalizeShiftFields(data, false); err != nil {
		return err
	}
	// Set from the schedule in BeforeShiftCreate.
	data["status"] = schedulingtypes.StatusDraft
	return nil
}

// NormalizeShiftUpdate canonicalizes the fields present in a shift patch.
func NormalizeShiftUpdate(_ context.Context, data map[string]any) error {
	return normalizeShiftFields(data, true)
}

// BeforeShiftCreate validates a new shift against its locked schedule and the
// company's own roster rule, and gives it the schedule's status.
func (s *Service) BeforeShiftCreate(ctx context.Context, doc map[string]any) error {
	port, err := s.port(ctx)
	if err != nil {
		return err
	}
	schedule, err := lockSchedule(ctx, port, conv.AsString(doc["schedule_id"]))
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("schedule not found in this company")
		}
		return err
	}
	status := statusOf(schedule)
	if status == schedulingtypes.StatusCancelled {
		return apperr.Conflict("shifts cannot be added to a cancelled schedule")
	}
	if err := checkShiftInSchedule(doc, schedule); err != nil {
		return err
	}
	if err := requireSchedulableEmployee(ctx, port, doc); err != nil {
		return err
	}
	shift, err := workShiftOf(doc)
	if err != nil {
		return err
	}
	shift.ID = coverShiftID
	if err := requireRosterPolicyForShift(ctx, port, schedule, shift); err != nil {
		return err
	}
	doc["status"] = status
	return nil
}

// BeforeShiftUpdate validates a shift edit against the stored shift, its
// locked schedule and, when who works or when changed, the company's own
// roster rule.
func (s *Service) BeforeShiftUpdate(ctx context.Context, id string, doc map[string]any) error {
	port, err := s.port(ctx)
	if err != nil {
		return err
	}
	stored, schedule, err := lockShiftSchedule(ctx, port, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(conv.AsString(doc["schedule_id"])) != strings.TrimSpace(conv.AsString(stored["schedule_id"])) {
		return apperr.Validation("a shift cannot move to another schedule")
	}
	status := statusOf(stored)
	if status == schedulingtypes.StatusCancelled {
		return apperr.Conflict("a cancelled shift cannot be edited")
	}
	if statusOf(doc) != status {
		return apperr.Validation("a shift's status changes only through publishSchedule or cancelShift")
	}
	if err := checkShiftInSchedule(doc, schedule); err != nil {
		return err
	}
	if err := requireSchedulableEmployee(ctx, port, doc); err != nil {
		return err
	}
	shift, err := workShiftOf(doc)
	if err != nil {
		return err
	}
	shift.ID = id
	// A note or a location on a shift from before the rule must stay editable.
	if before, err := workShiftOf(stored); err == nil && sameWork(before, shift) {
		return nil
	}
	return requireRosterPolicyForShift(ctx, port, schedule, shift)
}

// sameWork reports whether two versions of a shift have the same employee
// working the same time in the same role.
func sameWork(a, b WorkShift) bool {
	return a.EmployeeID == b.EmployeeID && a.Start.Equal(b.Start) && a.End.Equal(b.End) && a.Role == b.Role
}

// BeforeShiftDelete allows deleting draft shifts only.
func (s *Service) BeforeShiftDelete(ctx context.Context, id string) error {
	port, err := s.port(ctx)
	if err != nil {
		return err
	}
	stored, _, err := lockShiftSchedule(ctx, port, id)
	if err != nil {
		return err
	}
	if statusOf(stored) != schedulingtypes.StatusDraft {
		return apperr.Conflict("only a draft shift can be deleted; cancel a published shift instead")
	}
	return nil
}
