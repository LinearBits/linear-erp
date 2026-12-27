package service

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The fields of an employee that change on a date, by kind of change.
var changeFields = map[string][]string{
	types.EmployeeChangePay: {"salary", "salary_type", "hourly_rate"},
	types.EmployeeChangeJob: {"job_title", "department_id", "manager_id", "employment_type"},
}

type applyingChangeKey struct{}

func employeeChangesLockKey(employeeID string) string { return "employee_changes:" + employeeID }

// ChangeEmployeePay changes an employee's pay from a day on. A day that has
// come takes effect at once, a later one when it comes (ApplyDueChanges).
// Payroll pays each day of a period at the pay of that day.
func (s *DefaultService) ChangeEmployeePay(ctx context.Context, req types.ChangeEmployeePayRequest) (*types.EmployeeChange, error) {
	if strings.TrimSpace(req.Reason) == "" {
		return nil, apperr.Validation("say why the pay changes")
	}
	changes := map[string]any{}
	for field, value := range map[string]*float64{"salary": req.Salary, "hourly_rate": req.HourlyRate} {
		if value == nil {
			continue
		}
		if math.IsNaN(*value) || math.IsInf(*value, 0) || *value <= 0 {
			return nil, apperr.Validation(field + " must be above 0")
		}
		changes[field] = *value
	}
	if req.SalaryType != nil {
		changes["salary_type"] = *req.SalaryType
	}
	return s.scheduleChange(ctx, types.EmployeeChangePay, req.EmployeeID, req.EffectiveFrom, req.Reason, changes)
}

// ChangeEmployeeJob moves an employee to another title, department, manager or
// employment type from a day on.
func (s *DefaultService) ChangeEmployeeJob(ctx context.Context, req types.ChangeEmployeeJobRequest) (*types.EmployeeChange, error) {
	changes := map[string]any{}
	for field, value := range map[string]*string{
		"job_title": req.JobTitle, "department_id": req.DepartmentID, "manager_id": req.ManagerID, "employment_type": req.EmploymentType,
	} {
		if value != nil {
			changes[field] = nullIfEmpty(strings.TrimSpace(*value))
		}
	}
	return s.scheduleChange(ctx, types.EmployeeChangeJob, req.EmployeeID, req.EffectiveFrom, req.Reason, changes)
}

func (s *DefaultService) scheduleChange(ctx context.Context, kind, employeeID, effectiveFrom, reason string, changes map[string]any) (*types.EmployeeChange, error) {
	employeeID = strings.TrimSpace(employeeID)
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(effectiveFrom))
	switch {
	case employeeID == "":
		return nil, apperr.Validation("employee_id is required")
	case err != nil:
		return nil, apperr.Validation("effective_from must be a YYYY-MM-DD date")
	case len(changes) == 0:
		return nil, apperr.Validation("choose what changes")
	}
	scope := tenant.FromContext(ctx)
	change := types.EmployeeChange{
		ID: uuid.NewString(), EmployeeID: employeeID, Kind: kind, Source: types.EmployeeChangeDated,
		EffectiveFrom: day.Format(time.DateOnly), Changes: changes, Reason: strings.TrimSpace(reason), Status: types.EmployeeChangeScheduled,
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.lockEmployeeChanges(txCtx, employeeID); err != nil {
			return err
		}
		employee, err := s.employeeForCaller(txCtx, employeeID, plugincaps.ActionEdit)
		if err != nil {
			return err
		}
		if kind == types.EmployeeChangePay {
			if err := identity.GuardOwnPay(txCtx, s.changesDB(txCtx), employee); err != nil {
				return err
			}
		}
		if err := s.checkChangeDay(txCtx, employee, kind, day); err != nil {
			return err
		}
		if err := s.checkChangeValues(txCtx, employee, change); err != nil {
			return err
		}
		if err := s.insertChange(txCtx, scope, change); err != nil {
			return err
		}
		if day.After(s.companyToday(txCtx)) {
			return nil
		}
		if err := s.refuseBeforeEarlierChange(txCtx, change); err != nil {
			return err
		}
		change.Previous, err = s.applyChange(txCtx, employee, change)
		change.Status = types.EmployeeChangeApplied
		return err
	})
	if err != nil {
		return nil, err
	}
	s.auditChange(ctx, "schedule_change", change)
	return &change, nil
}

// checkChangeDay refuses a day outside the employment, one before a change that
// already took effect (the pay between the two would be unknown), and one that
// has a change already.
func (s *DefaultService) checkChangeDay(ctx context.Context, employee map[string]any, kind string, day time.Time) error {
	if hired, ok := mapDate(employee, "hire_date"); ok && day.Before(hired) {
		return apperr.Validation("the change starts before the employee was hired")
	}
	if left, ok := mapDate(employee, "termination_date"); ok && day.After(left) {
		return apperr.Validation("the change starts after the employee's last working day")
	}
	if endsEmployment(employee["employment_status"]) {
		return apperr.Conflict("this employment has ended")
	}
	made, err := s.employeeChanges(ctx, conv.AsString(employee["id"]))
	if err != nil {
		return err
	}
	for _, c := range made {
		if c.Kind != kind || c.Source != types.EmployeeChangeDated || c.Status == types.EmployeeChangeCancelled {
			continue
		}
		switch at := c.EffectiveFrom; {
		case at == day.Format(time.DateOnly) && c.Status == types.EmployeeChangeScheduled:
			return apperr.Conflict("a change for " + at + " is already planned; cancel it first")
		case at >= day.Format(time.DateOnly) && c.Status == types.EmployeeChangeApplied:
			return apperr.Conflict("a change from " + at + " already took effect; choose a later day, or correct the figure on the employee's record")
		}
	}
	return nil
}

// refuseBeforeEarlierChange keeps changes of a kind taking effect in the order
// of their days: one still held up would otherwise put its older values back
// once it goes through, and the pay by date is worked out from that order.
func (s *DefaultService) refuseBeforeEarlierChange(ctx context.Context, change types.EmployeeChange) error {
	made, err := s.employeeChanges(ctx, change.EmployeeID)
	if err != nil {
		return err
	}
	for _, c := range slices.Backward(made) {
		if c.Kind == change.Kind && c.Status == types.EmployeeChangeScheduled && c.EffectiveFrom < change.EffectiveFrom {
			return apperr.Conflict("the change planned for " + c.EffectiveFrom + " has not taken effect yet; cancel it, or put right what holds it up")
		}
	}
	return nil
}

// checkChangeValues checks the values as a save of the employee would, on top of
// the changes planned before this one.
func (s *DefaultService) checkChangeValues(ctx context.Context, employee map[string]any, change types.EmployeeChange) error {
	merged := map[string]any{}
	for _, field := range changeFields[change.Kind] {
		merged[field] = employee[field]
	}
	made, err := s.employeeChanges(ctx, conv.AsString(employee["id"]))
	if err != nil {
		return err
	}
	slices.Reverse(made)
	for _, c := range made {
		if c.Kind == change.Kind && c.Status == types.EmployeeChangeScheduled && c.EffectiveFrom < change.EffectiveFrom {
			maps.Copy(merged, c.Changes)
		}
	}
	if len(changedFields(change.Kind, merged, change.Changes)) == 0 {
		return apperr.Validation("nothing changes: these are the values in force on that day")
	}
	if err := normalizeEmployee(change.Changes, false); err != nil {
		return err
	}
	if change.Kind == types.EmployeeChangeJob {
		id := conv.AsString(employee["id"])
		if err := s.guardEmployeeManager(ctx, id, change.Changes); err != nil {
			return err
		}
		if err := s.refuseArchivedManager(ctx, id, change.Changes); err != nil {
			return err
		}
		return s.checkChangeDepartment(ctx, change.Changes)
	}
	maps.Copy(merged, change.Changes)
	if strings.EqualFold(conv.AsString(merged["salary_type"]), salaryTypeHourly) {
		if rate, ok := conv.AsFloat64(merged["hourly_rate"]); !ok || rate <= 0 {
			return apperr.Validation("Hourly employees need an hourly rate above 0.")
		}
		return nil
	}
	if salary, ok := conv.AsFloat64(merged["salary"]); !ok || salary <= 0 {
		return apperr.Validation("salaried employees need a salary above 0")
	}
	return nil
}

func (s *DefaultService) checkChangeDepartment(ctx context.Context, changes map[string]any) error {
	id := conv.AsString(changes["department_id"])
	if id == "" {
		return nil
	}
	row, err := s.departments.Get(ctx, id)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if row == nil || conv.AsString(row["company_id"]) != tenant.FromContext(ctx).CompanyID {
		return apperr.Validation("the department was not found")
	}
	return nil
}

// applyChange writes a change onto the employee's record and marks it applied.
// It returns the values it replaced.
func (s *DefaultService) applyChange(ctx context.Context, employee map[string]any, change types.EmployeeChange) (map[string]any, error) {
	previous := map[string]any{}
	for field := range change.Changes {
		previous[field] = changeValue(field, employee[field])
	}
	applying := context.WithValue(ctx, applyingChangeKey{}, true)
	if _, err := s.employees.Update(applying, change.EmployeeID, maps.Clone(change.Changes)); err != nil {
		return nil, err
	}
	return previous, s.markChangeApplied(ctx, change.ID, previous)
}

// refuseOwnPayEdit refuses a save that changes what the caller is paid. An edit
// form sends the stored pay back, which changes nothing.
func (s *DefaultService) refuseOwnPayEdit(ctx context.Context, id string, data map[string]any) error {
	pay := append([]string{"overtime_pay"}, changeFields[types.EmployeeChangePay]...)
	if applying, _ := ctx.Value(applyingChangeKey{}).(bool); applying || !slices.ContainsFunc(pay, func(f string) bool { return hasKey(data, f) }) {
		return nil
	}
	stored, err := s.employees.Get(ctx, id)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(pay, func(f string) bool { return hasKey(data, f) && changeValue(f, data[f]) != changeValue(f, stored[f]) }) {
		return nil
	}
	return identity.GuardOwnPay(ctx, s.changesDB(ctx), stored)
}

// recordFieldEdits keeps the pay and job values an ordinary save of the
// employee replaces. They are corrections: the new value counts from the same
// day as the one it replaces, as it did before changes had dates.
func (s *DefaultService) recordFieldEdits(ctx context.Context, id string, data map[string]any) error {
	if applying, _ := ctx.Value(applyingChangeKey{}).(bool); applying || s.deps.DB == nil {
		return nil
	}
	var stored map[string]any
	for _, kind := range []string{types.EmployeeChangePay, types.EmployeeChangeJob} {
		if !slices.ContainsFunc(changeFields[kind], func(f string) bool { return hasKey(data, f) }) {
			continue
		}
		if stored == nil {
			row, err := s.employees.Get(ctx, id)
			if err != nil {
				return err
			}
			stored = row
		}
		changed := changedFields(kind, stored, data)
		if len(changed) == 0 {
			continue
		}
		edit := types.EmployeeChange{
			ID: uuid.NewString(), EmployeeID: id, Kind: kind, Source: types.EmployeeChangeEdit,
			EffectiveFrom: s.companyToday(ctx).Format(time.DateOnly), Status: types.EmployeeChangeApplied,
			Changes: map[string]any{}, Previous: map[string]any{},
		}
		for _, field := range changed {
			edit.Changes[field], edit.Previous[field] = changeValue(field, data[field]), changeValue(field, stored[field])
		}
		scope := tenant.FromContext(ctx)
		scope.TenantID, scope.CompanyID = conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"])
		if err := s.insertChange(ctx, scope, edit); err != nil {
			return err
		}
	}
	return nil
}

// dropChangesOfLeaver withdraws the changes planned for after the last working
// day of an employment this save ends: they would otherwise wait for a rehire.
func (s *DefaultService) dropChangesOfLeaver(ctx context.Context, id string, data map[string]any) error {
	if s.deps.DB == nil || !endsEmployment(data["employment_status"]) {
		return nil
	}
	lastDay, ok := mapDate(data, "termination_date")
	if !ok {
		stored, err := s.employees.Get(ctx, id)
		if err != nil {
			return err
		}
		if lastDay, ok = mapDate(stored, "termination_date"); !ok {
			return nil
		}
	}
	return s.cancelChanges(ctx, id, "", lastDay.Format(time.DateOnly), "the employee left before this day")
}

// changedFields are the fields of a kind that data names with another value
// than stored has.
func changedFields(kind string, stored, data map[string]any) []string {
	var out []string
	for _, field := range changeFields[kind] {
		if v, ok := data[field]; ok && changeValue(field, v) != changeValue(field, stored[field]) {
			out = append(out, field)
		}
	}
	return out
}

// changeValue is a field as a change keeps it: pay figures as numbers, text
// trimmed, nothing as nil.
func changeValue(field string, v any) any {
	if field == "salary" || field == "hourly_rate" {
		if n, ok := conv.AsFloat64(v); ok {
			return math.Round(n*1e4) / 1e4
		}
		return nil
	}
	if text := strings.TrimSpace(conv.AsString(v)); text != "" {
		return text
	}
	return nil
}

// CancelEmployeeChange withdraws a change that has not taken effect. Whoever may
// make one of its kind may withdraw it.
func (s *DefaultService) CancelEmployeeChange(ctx context.Context, req types.CancelEmployeeChangeRequest) (*types.EmployeeChange, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	change, err := s.changeByID(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if named := strings.TrimSpace(req.EmployeeID); named != "" && named != change.EmployeeID {
		return nil, apperr.NotFound("EmployeeChange", id)
	}
	resource := "employee"
	if change.Kind == types.EmployeeChangePay {
		resource = "employeecompensation"
	}
	if err := s.authorizationPort().CheckPermission(ctx, resource, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	employee, err := s.employeeForCaller(ctx, change.EmployeeID, plugincaps.ActionEdit)
	if err != nil {
		return nil, err
	}
	if change.Kind == types.EmployeeChangePay {
		if err := identity.GuardOwnPay(ctx, s.changesDB(ctx), employee); err != nil {
			return nil, err
		}
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.lockEmployeeChanges(txCtx, change.EmployeeID); err != nil {
			return err
		}
		if change, err = s.changeByID(txCtx, id, true); err != nil {
			return err
		}
		switch change.Status {
		case types.EmployeeChangeCancelled:
			return nil
		case types.EmployeeChangeApplied:
			return apperr.Conflict("this change already took effect; make a new one instead")
		}
		change.Status = types.EmployeeChangeCancelled
		return s.cancelChanges(txCtx, change.EmployeeID, id, "", "")
	})
	if err != nil {
		return nil, err
	}
	s.auditChange(ctx, "cancel_change", *change)
	return change, nil
}

// GetEmployeeChanges lists the pay and job changes of an employee. Pay needs
// compensation rights, or to be the caller's own.
func (s *DefaultService) GetEmployeeChanges(ctx context.Context, req types.EmployeeRequest) (*types.EmployeeChangesResponse, error) {
	employee, err := s.employeeForCaller(ctx, strings.TrimSpace(req.EmployeeID), plugincaps.ActionView)
	if err != nil {
		return nil, err
	}
	id := conv.AsString(employee["id"])
	ownPay := identity.GuardOwnPay(ctx, s.changesDB(ctx), employee)
	if ownPay != nil && !errors.Is(ownPay, identity.ErrOwnPay) {
		return nil, ownPay
	}
	out := &types.EmployeeChangesResponse{
		Changes:   []types.EmployeeChange{},
		OwnPay:    ownPay != nil,
		PayHidden: !identity.IsCallersEmployee(ctx, employee) && s.authorizationPort().CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "employeecompensation", plugincaps.ActionView) != nil,
	}
	made, err := s.employeeChanges(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, c := range made {
		if c.Kind != types.EmployeeChangePay || !out.PayHidden {
			out.Changes = append(out.Changes, c)
		}
	}
	out.Names, err = s.changeNames(ctx, out.Changes)
	return out, err
}

// auditChange names the fields that change and not their values: the audit log
// is read by people who may not see pay.
func (s *DefaultService) auditChange(ctx context.Context, action string, c types.EmployeeChange) {
	if s.deps.Audit == nil {
		return
	}
	s.deps.Audit.Write(ctx, "Employee", c.EmployeeID, action, map[string]any{
		"change_id": c.ID, "kind": c.Kind, "effective_from": c.EffectiveFrom, "status": c.Status,
		"fields": slices.Sorted(maps.Keys(c.Changes)), "reason": c.Reason,
	})
}
