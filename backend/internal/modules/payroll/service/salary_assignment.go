package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Salary component scopes: "all" applies to every employee; "selected" only
// to the employees assigned to it (EmployeeSalaryComponent rows).
var salaryComponentScopes = map[string]bool{"all": true, "selected": true}

func normalizeSalaryComponentScope(data map[string]any, create bool) error {
	raw, ok := data["applies_to"]
	if ok {
		if _, valid := raw.(string); !valid && raw != nil {
			return apperr.Validation(`applies_to must be "all" or "selected"`)
		}
		if !create && (raw == nil || strings.TrimSpace(conv.AsString(raw)) == "") {
			return apperr.Validation(`applies_to must be "all" or "selected"`)
		}
	}
	if !ok || raw == nil || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create || ok {
			data["applies_to"] = "all"
		}
		return nil
	}
	scope := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if !salaryComponentScopes[scope] {
		return apperr.Validation(`applies_to must be "all" or "selected"`)
	}
	data["applies_to"] = scope
	return nil
}

// SalaryAssignmentConfig wires EmployeeSalaryComponent: an employee of this
// company assigned to a salary component of this company, optionally with
// the employee's own amount (fixed components) or rate (percentage
// components). Who and which component are fixed once assigned.
func (s *Service) SalaryAssignmentConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			return s.checkSalaryAssignment(ctx, data)
		}
		cfg.BeforeUpdate = func(ctx context.Context, id string, merged map[string]any) error {
			stored, err := s.deps.CRUD.Get(ctx, "EmployeeSalaryComponent", id)
			if err != nil {
				return err
			}
			if stored == nil {
				return apperr.NotFound("EmployeeSalaryComponent", id)
			}
			for _, key := range []string{"salary_component_id", "employee_id"} {
				if conv.AsString(merged[key]) != conv.AsString(stored[key]) {
					return apperr.Validation(key + " cannot change; remove the assignment and add a new one")
				}
			}
			return s.checkSalaryAssignment(ctx, merged)
		}
	}
}

// SalaryComponentConfig wires SalaryComponent: its field normalizers, and a
// delete refused while employees are still assigned to the component (the
// assignments would be left pointing at a deleted component).
func (s *Service) SalaryComponentConfig() entityplugin.EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		cfg.NormalizeCreate = NormalizeSalaryComponentCreate
		cfg.NormalizeUpdate = crud.UpdateHookFromHook(NormalizeSalaryComponentUpdate)
		cfg.BeforeDelete = s.refuseAssignedComponentDelete
	}
}

func (s *Service) refuseAssignedComponentDelete(ctx context.Context, id string) error {
	rows, total, err := s.deps.CRUD.List(ctx, "EmployeeSalaryComponent", map[string]any{"salary_component_id": id}, 1, 0)
	if err != nil {
		return err
	}
	if n := max(total, int64(len(rows))); n > 0 {
		return apperr.Conflict(fmt.Sprintf("this salary component is assigned to %d employee(s); remove those salary assignments first, or set it inactive", n))
	}
	return nil
}

func (s *Service) checkSalaryAssignment(ctx context.Context, data map[string]any) error {
	companyID := tenant.FromContext(ctx).CompanyID
	port := s.deps.CRUD
	componentID := strings.TrimSpace(conv.AsString(data["salary_component_id"]))
	employeeID := strings.TrimSpace(conv.AsString(data["employee_id"]))
	if componentID == "" || employeeID == "" {
		return apperr.Validation("salary_component_id and employee_id are required")
	}
	component, err := port.Get(ctx, "SalaryComponent", componentID)
	if err != nil {
		return err
	}
	if component == nil || conv.AsString(component["company_id"]) != companyID {
		return apperr.Validation("salary component " + componentID + " was not found in this company")
	}
	employee, err := port.Get(ctx, "Employee", employeeID)
	if err != nil {
		return err
	}
	if employee == nil || conv.AsString(employee["company_id"]) != companyID {
		return apperr.Validation("employee " + employeeID + " was not found in this company")
	}
	data["salary_component_id"], data["employee_id"] = componentID, employeeID
	percentage := strings.EqualFold(conv.AsString(component["calculation_type"]), "percentage")
	for _, field := range []string{"amount", "rate"} {
		raw, ok := data[field]
		if !ok {
			continue
		}
		if str, isStr := raw.(string); raw == nil || (isStr && strings.TrimSpace(str) == "") {
			data[field] = nil
			continue
		}
		v, isNum := conv.AsFloat64(raw)
		if !isNum || v < 0 || (field == "rate" && v > 100) {
			return apperr.Validation(field + " must be a non-negative number (a rate is a percentage 0-100)")
		}
		if (field == "rate") != percentage {
			if percentage {
				return apperr.Validation("This component is a percentage of base salary: enter an override rate, not an amount.")
			}
			return apperr.Validation("This component is a fixed amount: enter an override amount, not a rate.")
		}
		data[field] = v
	}
	return nil
}
