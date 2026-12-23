package service

import (
	"context"
	"net/mail"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Salary types: salary is a monthly amount, a yearly amount ("annual"), or
// unused with hourly_rate paid per approved timesheet hour ("hourly").
const (
	salaryTypeMonthly = "monthly"
	salaryTypeAnnual  = "annual"
	salaryTypeHourly  = "hourly"
)

var salaryTypes = map[string]bool{salaryTypeMonthly: true, salaryTypeAnnual: true, salaryTypeHourly: true}

// employmentTypes match the job posting's employment_type (recruitment), which
// a hire copies onto the employee.
var employmentTypes = map[string]bool{"full_time": true, "part_time": true, "contract": true, "intern": true}

// guardCompensationWrite refuses setting pay, bank or government-id fields
// without employeecompensation:edit: seeing a colleague's record, or editing
// its other fields, does not extend to their pay.
func (s *DefaultService) guardCompensationWrite(ctx context.Context, data map[string]any, update bool) error {
	for _, f := range entitypolicy.EmployeeCompensationFields {
		if v, ok := data[f]; ok && (update || !entityplugin.IsBlank(v)) {
			if err := s.authorizationPort().CheckPermission(ctx, "employeecompensation", plugincaps.ActionEdit); err != nil {
				return apperr.Forbidden("setting an employee's pay, bank or government-id details requires employee compensation rights")
			}
			return nil
		}
	}
	return nil
}

// guardPOSRoleWrite treats a new pos_role as a role assignment: it is the
// employee's rank at the till (cashier, supervisor, admin), so a caller grants
// only roles below its own, as when assigning a system role. An edit form
// sends the stored role back, which is no assignment; an empty role (no till
// access) is always allowed.
func (s *DefaultService) guardPOSRoleWrite(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["pos_role"]
	if !ok {
		return nil
	}
	role := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if role == "" {
		return nil
	}
	if id != "" {
		stored, err := s.employees.Get(ctx, id)
		if err != nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(stored["pos_role"])), role) {
			return nil
		}
	}
	granter, err := s.employeeWriterRole(ctx, id)
	if err != nil {
		return err
	}
	if !rolelevel.CanAssign(tenant.PolicyRole(granter), role) {
		return apperr.Forbidden("you cannot assign the POS role " + role)
	}
	return nil
}

// employeeWriterRole is the role the caller saves the employee under. With
// several roles it is the strongest that may save employees: another role's
// rank does not carry over.
func (s *DefaultService) employeeWriterRole(ctx context.Context, id string) (string, error) {
	scope := tenant.FromContext(ctx)
	if len(scope.Grants()) < 2 {
		return scope.Role, nil
	}
	action := plugincaps.ActionEdit
	if id == "" {
		action = plugincaps.ActionCreate
	}
	limits, err := s.authorizationPort().CheckPermissionWithLimits(ctx, "employee", action)
	if err != nil {
		return "", err
	}
	return limits.RolesOr(scope.Role)[0], nil
}

func employeeBeforeCreate(ctx context.Context, data map[string]any) error {
	if err := rejectEmployeeSystemWrite(data, false); err != nil {
		return err
	}
	if strings.TrimSpace(conv.AsString(data["employment_status"])) == "" {
		data["employment_status"] = "active"
	}
	if strings.TrimSpace(conv.AsString(data["salary_type"])) == "" {
		data["salary_type"] = salaryTypeMonthly
	}
	if strings.TrimSpace(conv.AsString(data["employment_type"])) == "" {
		data["employment_type"] = "full_time"
	}
	return normalizeEmployee(data, true)
}

func employeeBeforeUpdate(_ context.Context, _ string, data map[string]any) error {
	if err := rejectEmployeeSystemWrite(data, true); err != nil {
		return err
	}
	return normalizeEmployee(data, false)
}

// rejectEmployeeSystemWrite keeps a directory save on the person and the job.
// Employment is employment_status. System, tenant-admin, and system-user flags
// are not granted by an employee form: a create that names them is refused.
// An edit form sends the whole stored record back, flags included, so an
// update drops them instead and can never change them.
func rejectEmployeeSystemWrite(data map[string]any, update bool) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("an employee has no status; use employment_status")
	}
	for _, field := range []string{"is_system", "is_system_user", "is_tenant_admin"} {
		if _, ok := data[field]; !ok {
			continue
		}
		if !update {
			return apperr.Validation("an employee save cannot grant system or tenant-admin rights")
		}
		delete(data, field)
	}
	return nil
}

// normalizeEmployee validates the payroll-relevant employee fields present in
// data (a full record on create, a patch on update).
func normalizeEmployee(data map[string]any, create bool) error {
	delete(data, personaldata.ErasedColumn)
	// The work email is unique per company (idx_employees_company_email_unique)
	// and links a user account to the employee: compared trimmed and lower-case.
	if raw, ok := data["email"]; ok && raw != nil {
		email := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if email != "" {
			if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
				return apperr.Validation("email must be a valid email address")
			}
		}
		data["email"] = email
	}
	if raw, ok := data["employment_status"]; ok {
		status, ok := entitypolicy.NormalizeEmploymentStatus(conv.AsString(raw))
		if !ok {
			return apperr.Validation("employment_status must be one of " + entitypolicy.EmploymentStatusList())
		}
		data["employment_status"] = status
	}
	if raw, ok := data["employment_type"]; ok && raw != nil {
		employmentType := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		switch {
		case employmentType == "":
			data["employment_type"] = nil
		case !employmentTypes[employmentType]:
			return apperr.Validation("employment_type must be one of full_time, part_time, contract, intern")
		default:
			data["employment_type"] = employmentType
		}
	}
	// A record created with a user account stores no salary_type (payroll
	// reads that as monthly); an update that sends the null back leaves it.
	if raw, ok := data["salary_type"]; ok && (create || raw != nil) {
		salaryType := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if !salaryTypes[salaryType] {
			return apperr.Validation("salary_type must be monthly, annual or hourly")
		}
		data["salary_type"] = salaryType
	}
	if raw, ok := data["overtime_pay"]; ok {
		switch pay := strings.ToLower(strings.TrimSpace(conv.AsString(raw))); pay {
		case "":
			data["overtime_pay"] = nil
		case "none":
			data["overtime_pay"] = pay
		default:
			return apperr.Validation("overtime_pay must be none, or blank for the company's overtime rules")
		}
	}
	for _, field := range []string{"salary", "hourly_rate"} {
		raw, ok := data[field]
		if !ok {
			continue
		}
		if str, isStr := raw.(string); raw == nil || (isStr && strings.TrimSpace(str) == "") {
			data[field] = nil
			continue
		}
		v, isNum := conv.AsFloat64(raw)
		if !isNum || v < 0 {
			return apperr.Validation(field + " must be a non-negative number")
		}
		data[field] = v
	}
	_, patchesRate := data["hourly_rate"]
	if strings.EqualFold(conv.AsString(data["salary_type"]), salaryTypeHourly) && (create || patchesRate) {
		if rate, ok := conv.AsFloat64(data["hourly_rate"]); !ok || rate <= 0 {
			return apperr.Validation("Hourly employees need an hourly rate above 0.")
		}
	}
	// Calendar dates (DATE columns): a timestamp from a client keeps its date
	// part; anything unparseable is refused rather than guessed.
	for _, field := range []string{"hire_date", "termination_date", "probation_end_date", "date_of_birth"} {
		raw, ok := data[field]
		if !ok {
			continue
		}
		if str, isStr := raw.(string); raw == nil || (isStr && strings.TrimSpace(str) == "") {
			data[field] = nil
			continue
		}
		d, ok := mapDate(data, field)
		if !ok {
			return apperr.Validation(field + " must be a YYYY-MM-DD date")
		}
		data[field] = d.Format("2006-01-02")
	}
	hired, hasHire := mapDate(data, "hire_date")
	left, hasLeft := mapDate(data, "termination_date")
	if hasHire && hasLeft && left.Before(hired) {
		return apperr.Validation("The termination date must not be before the hire date.")
	}
	return nil
}

// employeeArchivable refuses archiving an employee who still works for the
// company: archiving takes them off pickers and out of new payroll runs, so
// their employment must be ended (terminated or resigned) first.
func employeeArchivable(row map[string]any) error {
	switch strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_status"]))) {
	case "terminated", "resigned":
		return nil
	}
	return apperr.Conflict("Only a terminated or resigned employee can be archived. End their employment first.")
}

// archivedEmployeeStaysLeaver refuses resuming the employment of an archived
// employee (merged is the record as it would be saved): archived staff are off
// lists and pickers, so they are restored before they work again.
func archivedEmployeeStaysLeaver(merged map[string]any) error {
	if !conv.ToBool(merged["archived"]) || employeeArchivable(merged) == nil {
		return nil
	}
	return apperr.Conflict("an archived employee's employment cannot be resumed; restore the employee first")
}

// refuseArchivedManager refuses naming an archived employee, or one who has
// left (terminated or resigned), as a manager:
// a former employee manages no one. The stored manager sent back by an
// edit form is not a new assignment.
func (s *DefaultService) refuseArchivedManager(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["manager_id"]
	if !ok {
		return nil
	}
	managerID := strings.TrimSpace(conv.AsString(raw))
	if managerID == "" {
		return nil
	}
	if id != "" {
		stored, err := s.employees.Get(ctx, id)
		if err != nil {
			return err
		}
		if strings.TrimSpace(conv.AsString(stored["manager_id"])) == managerID {
			return nil
		}
	}
	manager, err := s.employees.Get(ctx, managerID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("the manager was not found")
		}
		return err
	}
	if manager != nil && conv.ToBool(manager["archived"]) {
		return apperr.Validation(strings.TrimSpace(conv.AsString(manager["full_name"])) + " is archived and cannot be a manager")
	}
	if manager != nil && endsEmployment(manager["employment_status"]) {
		return apperr.Validation(strings.TrimSpace(conv.AsString(manager["full_name"])) + " has left the company and cannot be a manager")
	}
	return nil
}
