package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type endEmploymentNowKey struct{}

// endingEmploymentNow marks a save that ends the employment at once, whatever
// the last working day says.
func endingEmploymentNow(ctx context.Context) context.Context {
	return context.WithValue(ctx, endEmploymentNowKey{}, true)
}

// deferLeaving lets somebody who resigned or was given notice work until their
// last day. A save that ends the employment with a last working day still ahead
// keeps the status they have and stores the one they leave with
// (leaving_status); their login, PIN and badge then work through that day, and
// EndDueEmployments ends the employment after it. Clearing the last day of
// somebody still working keeps them on.
//
// Whoever plans the end must be allowed to close the login that ends with it:
// the job that does so acts for nobody.
//
// It runs after the dates and statuses of the save are settled, and before the
// till credentials are dropped and the login is closed.
func (s *DefaultService) deferLeaving(ctx context.Context, id string, data map[string]any) error {
	delete(data, "leaving_status")
	status, namesStatus := data["employment_status"]
	_, namesDate := data["termination_date"]
	if !namesStatus && !namesDate {
		return nil
	}
	stored := map[string]any{"employment_status": "active"}
	if id != "" {
		row, err := s.employees.Get(ctx, id)
		if err != nil {
			return err
		}
		stored = row
	}
	current := conv.AsString(stored["employment_status"])
	if endsEmployment(current) {
		return nil
	}
	now, _ := ctx.Value(endEmploymentNowKey{}).(bool)
	lastDay, hasLastDay := mapDate(stored, "termination_date")
	if namesDate {
		lastDay, hasLastDay = mapDate(data, "termination_date")
	}
	storedDay, hadLastDay := mapDate(stored, "termination_date")
	if id != "" && !now && hasLastDay && (endsEmployment(status) || !hadLastDay || !lastDay.Equal(storedDay)) {
		err := pluginkit.UserWriteFromRegistry(s.deps.Registry).CheckEmployeeLoginStatus(ctx, id, "terminated")
		if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return err
		}
	}
	today := s.companyToday(ctx)
	if namesStatus && endsEmployment(status) {
		if now || !hasLastDay || !lastDay.After(today) {
			data["leaving_status"] = nil
			return nil
		}
		data["employment_status"], data["leaving_status"] = current, status
		return nil
	}
	leaving := conv.AsString(stored["leaving_status"])
	switch {
	case leaving == "":
	case !hasLastDay:
		data["leaving_status"] = nil
	case lastDay.Before(today):
		data["employment_status"], data["leaving_status"] = leaving, nil
	}
	return nil
}

// publishLastDayMoved tells the rest of the ERP that the last working day of
// an employee came forward, or that somebody still working was given one:
// scheduling takes them off the shifts after it. A save that ends the
// employment says so with its own event. merged is the record as it is about to
// be saved.
//
// This hook runs before the write. Only the transactional outbox can publish
// the correction without acting on a save that later rolls back.
func (s *DefaultService) publishLastDayMoved(ctx context.Context, id string, merged map[string]any) error {
	if s.deps.Outbox == nil {
		return nil
	}
	newDate, ok := mapDate(merged, "termination_date")
	if !ok {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	if conv.AsString(stored["employment_status"]) != conv.AsString(merged["employment_status"]) && endsEmployment(merged["employment_status"]) {
		return nil
	}
	oldDate, had := mapDate(stored, "termination_date")
	if had && !newDate.Before(oldDate) {
		return nil
	}
	return events.PublishDomainEvent(ctx, s.deps.EventBus, s.deps.Outbox, events.EmployeeTerminationDateChanged,
		conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), id, "Employee",
		map[string]any{"termination_date": newDate.Format(time.DateOnly)})
}

// CloseEmployeeAccess ends the employment of somebody who is leaving before
// their last working day: their login closes and their till PIN and badge go
// now. They are still paid through the last day.
func (s *DefaultService) CloseEmployeeAccess(ctx context.Context, req types.EmployeeRequest) (*types.EmployeeAccessClosed, error) {
	id := strings.TrimSpace(req.EmployeeID)
	if id == "" {
		return nil, apperr.Validation("employee_id is required")
	}
	var out *types.EmployeeAccessClosed
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := lockKey(txCtx, leaveRequestLockKey(id)); err != nil {
			return err
		}
		employee, err := s.employeeForCaller(txCtx, id, plugincaps.ActionEdit)
		if err != nil {
			return err
		}
		if endsEmployment(employee["employment_status"]) {
			return apperr.Conflict("this employment has already ended")
		}
		leaving := conv.AsString(employee["leaving_status"])
		if leaving == "" || entityplugin.IsBlank(employee["termination_date"]) {
			return apperr.Validation("set the last working day and mark the employee terminated or resigned first")
		}
		saved, err := s.employees.Update(endingEmploymentNow(txCtx), id, map[string]any{"employment_status": leaving})
		if err != nil {
			return err
		}
		out = &types.EmployeeAccessClosed{EmployeeID: id, EmploymentStatus: conv.AsString(saved["employment_status"])}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// refuseSettledDates keeps the hire date and the last working day while a
// final settlement worked out from them waits to be paid: moved, it would pay
// leave and years of service for the wrong time.
func (s *DefaultService) refuseSettledDates(ctx context.Context, id string, merged map[string]any) error {
	if s.deps.DB == nil {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	same := true
	for _, field := range []string{"hire_date", "termination_date"} {
		was, had := mapDate(stored, field)
		is, has := mapDate(merged, field)
		same = same && had == has && was.Equal(is)
	}
	if same {
		return nil
	}
	var waiting bool
	if err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM final_settlements f
			JOIN payroll_pay_items i ON i.tenant_id = f.tenant_id AND i.company_id = f.company_id
				AND i.source_type = 'final_settlement' AND i.source_id = f.id AND i.split_from_id IS NULL AND i.status = 'approved'
			WHERE f.tenant_id = $1::uuid AND f.company_id = $2 AND f.employee_id = $3 AND f.status = 'approved')`,
		conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), id).Scan(&waiting); err != nil {
		return err
	}
	if waiting {
		return apperr.Conflict("an approved final settlement was worked out from these dates; cancel it first, then change them")
	}
	return nil
}
