package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// fillHireDate dates a new employee that names no hire date: they start
// today, the company's day. Leave accrual and payroll proration read it. A
// record created as a leaver keeps no guessed start before its end.
func (s *DefaultService) fillHireDate(ctx context.Context, data map[string]any) {
	if endsEmployment(data["employment_status"]) {
		return
	}
	if strings.TrimSpace(conv.AsString(data["hire_date"])) == "" {
		data["hire_date"] = s.companyToday(ctx).Format(time.DateOnly)
	}
}

func endsEmployment(status any) bool {
	switch conv.AsString(status) {
	case "terminated", "resigned":
		return true
	}
	return false
}

// fillTerminationDate dates a leaver that names no termination date — a
// record created as one (id ""), or a move to terminated or resigned when the
// stored record has none either: employment ends today, the company's day.
// Payroll prorates and stops pay on that date.
func (s *DefaultService) fillTerminationDate(ctx context.Context, id string, data map[string]any) error {
	status, updatesStatus := data["employment_status"]
	date, updatesDate := data["termination_date"]
	if !entityplugin.IsBlank(date) || (!updatesStatus && !updatesDate) {
		return nil
	}
	if updatesStatus && !endsEmployment(status) {
		return nil
	}
	if id != "" {
		stored, err := s.employees.Get(ctx, id)
		if err != nil {
			return err
		}
		if !updatesStatus && !endsEmployment(stored["employment_status"]) {
			return nil
		}
		if !entityplugin.IsBlank(stored["termination_date"]) {
			delete(data, "termination_date")
			return nil
		}
	} else if !endsEmployment(status) {
		return nil
	}
	data["termination_date"] = s.companyToday(ctx).Format(time.DateOnly)
	return nil
}

func (s *DefaultService) recordEarlierTerminationDate(ctx context.Context, id string, employee map[string]any) error {
	// This hook runs before the write. Only the transactional outbox can
	// publish the correction without acting on a save that later rolls back.
	if s.deps.Outbox == nil || !endsEmployment(employee["employment_status"]) {
		return nil
	}
	newDate, ok := mapDate(employee, "termination_date")
	if !ok {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	if conv.AsString(stored["employment_status"]) != conv.AsString(employee["employment_status"]) {
		return nil
	}
	oldDate, ok := mapDate(stored, "termination_date")
	if !ok || !newDate.Before(oldDate) {
		return nil
	}
	return events.PublishDomainEvent(ctx, s.deps.EventBus, s.deps.Outbox, events.EmployeeTerminationDateChanged,
		conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), id, "Employee",
		map[string]any{"termination_date": newDate.Format(time.DateOnly)})
}

// restartRehiredEmployment reopens the employment of a leaver moved back to a
// working status (a rehire): the old termination date goes, or payroll would
// stop paying on it again, and a new hire date starts today, the company's
// day, so the gap is not paid. A date the save names itself is kept; an edit
// form sends the stored dates back, which names nothing.
func (s *DefaultService) restartRehiredEmployment(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["employment_status"]
	if !ok || id == "" {
		return nil
	}
	status, valid := entitypolicy.NormalizeEmploymentStatus(conv.AsString(raw))
	if !valid || endsEmployment(status) {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	if !endsEmployment(strings.ToLower(strings.TrimSpace(conv.AsString(stored["employment_status"])))) {
		return nil
	}
	sameDate := func(field string) bool {
		v, named := data[field]
		if !named || entityplugin.IsBlank(v) {
			return true
		}
		sent, okSent := mapDate(data, field)
		kept, okKept := mapDate(stored, field)
		return okSent && okKept && sent.Equal(kept)
	}
	if sameDate("termination_date") {
		data["termination_date"] = nil
	}
	if sameDate("hire_date") {
		data["hire_date"] = s.companyToday(ctx).Format(time.DateOnly)
	}
	return nil
}

// dropLeaverTillCredentials clears the till PIN and badge of a record a save
// makes a leaver (terminated or resigned), in that save's own write: a leaver,
// with or without a login, keeps nothing to sign in at a till, approve there
// or badge in with, and a rehire is given new ones. A save naming no status
// changes nothing.
func dropLeaverTillCredentials(data map[string]any) {
	raw, ok := data["employment_status"]
	if !ok {
		return
	}
	status, valid := entitypolicy.NormalizeEmploymentStatus(conv.AsString(raw))
	if !valid || !endsEmployment(status) {
		return
	}
	data["pos_pin_hash"] = nil
	data["pos_pin_fingerprint"] = nil
	data["badge_id"] = nil
}

// syncLoginOnStatusMove carries an employment status move onto the user
// account linked to the employee, in the save's transaction: whichever path
// moved the status (the Employees page, the API, a workflow step), a
// terminated, resigned, inactive or on-leave employee cannot sign in, and a
// refusal there (a login that outranks the caller) refuses the save.
func (s *DefaultService) syncLoginOnStatusMove(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["employment_status"]
	if !ok {
		return nil
	}
	status, valid := entitypolicy.NormalizeEmploymentStatus(conv.AsString(raw))
	if !valid {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(conv.AsString(stored["employment_status"])), status) {
		return nil
	}
	err = pluginkit.UserWriteFromRegistry(s.deps.Registry).SyncEmployeeLoginStatus(ctx, id, status)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		// No accounts module, so no login to close.
		return nil
	}
	return err
}
