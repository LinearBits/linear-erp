package service

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HireApplicantRequest is the hireApplicant payload: the application id and
// the hire date (YYYY-MM-DD, default today).
type HireApplicantRequest struct {
	ID       string `json:"id"`
	HireDate string `json:"hire_date,omitempty"`
}

// HireApplicantResult returns the hired application and its employee.
type HireApplicantResult struct {
	Application map[string]any `json:"application"`
	Employee    map[string]any `json:"employee"`
}

// RegisterFunctions wires the recruitment lifecycle functions.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	// Hiring also creates an Employee; the employee:create check runs inside.
	functions.RegisterTyped(registry, types.FunctionHireApplicant, svc.HireApplicant,
		functions.WithPermission("jobapplication", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "jobApplication", Verb: "hire"}))
}

// HireApplicant moves an application in offer to hired and creates its
// Employee through the HR employee service, both in one transaction with the
// application row locked; a candidate who is already a current employee of the
// company (by work email) is hired as that employee. Hiring an already hired
// application returns the employee created the first time.
func (s *Service) HireApplicant(ctx context.Context, req HireApplicantRequest) (*HireApplicantResult, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	now := s.deps.Now(ctx)
	var hireDate time.Time
	if raw := strings.TrimSpace(req.HireDate); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, apperr.Validation("hire_date must be a valid date (YYYY-MM-DD)")
		}
		hireDate = parsed
	}
	auth := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := auth.CheckPermission(ctx, "employee", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	employees := crud.Get("Employee")
	if employees == nil {
		return nil, apperr.ServiceUnavailable("employee service unavailable")
	}
	port := s.crudPort()

	var result *HireApplicantResult
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		scope := tenant.FromContext(txCtx)
		filters := map[string]any{"id": id}
		if scope.TenantID != "" {
			filters["tenant_id"] = scope.TenantID
		}
		if scope.CompanyID != "" {
			filters["company_id"] = scope.CompanyID
		}
		filters = auth.ApplyDataScopeToFilters(txCtx, types.EntityJobApplication, filters)
		rows, _, err := port.ListForUpdate(txCtx, types.EntityJobApplication, filters, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound(types.EntityJobApplication, id)
		}
		application := rows[0]
		if !auth.PassesDataScope(txCtx, types.EntityJobApplication, application) {
			return apperr.NotFound(types.EntityJobApplication, id)
		}
		switch status := strings.ToLower(conv.AsString(application["status"])); status {
		case types.ApplicationHired:
			employee, err := employees.Get(txCtx, conv.AsString(application["employee_id"]))
			if err != nil {
				return err
			}
			result = &HireApplicantResult{Application: application, Employee: employee}
			return nil
		case types.ApplicationOffer:
		default:
			return apperr.Validation("only an application at the offer stage can be hired (current: " + status + ")")
		}

		posting, err := s.openPostingForUpdate(txCtx, application)
		if err != nil {
			return err
		}
		// A candidate already on the staff (an internal move) is hired as
		// that employee: the work email names one person in the company.
		employee, err := s.employeeWithEmail(txCtx, conv.AsString(application["candidate_email"]))
		if err != nil {
			return err
		}
		if employee == nil {
			employee, err = employees.Create(txCtx, employeeFromApplication(application, posting, hireDate))
			if err != nil {
				return err
			}
		}
		employeeID := strings.TrimSpace(conv.AsString(employee["id"]))
		if employeeID == "" {
			return apperr.Internal("employee service returned no id", nil)
		}
		hired := map[string]any{
			"status":      types.ApplicationHired,
			"employee_id": employeeID,
			"hired_at":    now,
		}
		before := maps.Clone(application)
		updated, err := port.Update(txCtx, types.EntityJobApplication, id, hired)
		if err != nil {
			return err
		}
		// The hire is written past the JobApplication service: publish the
		// move to hired as the record change (entity.status_changed).
		if updated == nil {
			updated = hired
		}
		if err := crud.PublishStatusChange(txCtx, types.EntityJobApplication, id, before, updated); err != nil {
			return err
		}
		result = &HireApplicantResult{Application: updated, Employee: employee}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The employee row may be a full record (an internal move or an earlier
	// hire): pay, bank and government ids stay behind employee compensation rights.
	result.Employee = auth.StripReadRestrictedFields(ctx, "Employee", result.Employee)
	return result, nil
}

func employeeFromApplication(application, posting map[string]any, hireDate time.Time) map[string]any {
	fullName := strings.TrimSpace(conv.AsString(application["candidate_name"]))
	first, last := stringutil.SplitName(fullName)
	employee := map[string]any{
		"full_name":         fullName,
		"first_name":        first,
		"last_name":         last,
		"email":             strings.TrimSpace(conv.AsString(application["candidate_email"])),
		"employment_status": "active",
	}
	if !hireDate.IsZero() {
		employee["hire_date"] = hireDate.Format(time.DateOnly)
	}
	if title := strings.TrimSpace(conv.AsString(posting["name"])); title != "" {
		employee["job_title"] = title
	}
	if et := strings.TrimSpace(conv.AsString(posting["employment_type"])); et != "" {
		employee["employment_type"] = et
	}
	return employee
}

// employeeWithEmail is the company's current employee with the candidate's
// email, nil when there is none. A former employee (ended employment or
// archived) is refused: their record is restored and reactivated first.
func (s *Service) employeeWithEmail(ctx context.Context, email string) (map[string]any, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.crudPort().List(ctx, "Employee", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "email": map[string]any{"$ieq": email},
		"include_archived": true, "__full_row": true, "__skip_total": true,
	}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	employee := rows[0]
	name := strings.TrimSpace(conv.AsString(employee["full_name"]))
	status := strings.ToLower(strings.TrimSpace(conv.AsString(employee["employment_status"])))
	if conv.ToBool(employee["archived"]) || status == "terminated" || status == "resigned" || status == "inactive" || status == "deleted" {
		return nil, apperr.Conflict("the candidate's email belongs to former employee " + name + "; restore and reactivate their record, then hire")
	}
	return employee, nil
}
