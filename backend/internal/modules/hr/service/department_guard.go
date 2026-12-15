package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// departmentServerFields are columns a save does not set: is_system is not a
// form's to grant.
var departmentServerFields = []struct{ field, message string }{
	{"is_system", "a department save cannot set is_system"},
}

// normalizeDepartment keeps a department save on the name, the manager, and
// the budget the form stores. A department is active through is_active, not a
// payroll status. A create that names a server field is refused; an edit form
// sends the whole stored record back, so an update drops them instead.
func normalizeDepartment(data map[string]any, create bool) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a department has no payroll status; use is_active")
	}
	for _, f := range departmentServerFields {
		if _, ok := data[f.field]; !ok {
			continue
		}
		if create {
			return apperr.Validation(f.message)
		}
		delete(data, f.field)
	}
	if create || hasKey(data, "name") {
		name := strings.TrimSpace(conv.AsString(data["name"]))
		if name == "" {
			return apperr.Validation("a department needs a name")
		}
		data["name"] = name
	}
	if create {
		if _, ok := data["is_active"]; !ok {
			data["is_active"] = true
		}
	}
	if raw, ok := data["is_active"]; ok {
		active, isBool := raw.(bool)
		if !isBool {
			return apperr.Validation("is_active must be true or false")
		}
		data["is_active"] = active
	}
	if raw, ok := data["budget"]; ok {
		if entityplugin.IsBlank(raw) {
			data["budget"] = nil
		} else if err := entityplugin.NormalizeNonNegativeFloat(data, "budget"); err != nil {
			return err
		}
	}
	return nil
}

// refuseReportingCycle refuses a parent link (a department's parent, an
// employee's manager) that points at the record itself or at a record below
// it: walking up from parentID must never reach id. An unknown parent is left
// to the foreign key.
func refuseReportingCycle(
	ctx context.Context,
	get func(context.Context, string) (map[string]any, error),
	id, parentID, parentField, message string,
) error {
	id, parentID = strings.TrimSpace(id), strings.TrimSpace(parentID)
	if parentID == "" {
		return nil
	}
	seen := map[string]bool{}
	for cur := parentID; cur != "" && !seen[cur]; {
		if cur == id {
			return apperr.Validation(message)
		}
		seen[cur] = true
		rec, err := get(ctx, cur)
		if err != nil {
			if apperr.IsNotFound(err) {
				return nil
			}
			return err
		}
		cur = strings.TrimSpace(conv.AsString(rec[parentField]))
	}
	return nil
}

func (s *DefaultService) guardDepartmentParent(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["parent_department_id"]
	if !ok {
		return nil
	}
	return refuseReportingCycle(ctx, s.departments.Get, id, conv.AsString(raw), "parent_department_id",
		"a department cannot sit under itself or under one of its own sub-departments")
}

func (s *DefaultService) guardEmployeeManager(ctx context.Context, id string, data map[string]any) error {
	raw, ok := data["manager_id"]
	if !ok {
		return nil
	}
	return refuseReportingCycle(ctx, s.employees.Get, id, conv.AsString(raw), "manager_id",
		"an employee cannot report to themselves or to someone who reports to them")
}

// refuseDeletingStaffedDepartment explains why a department that still has
// employees (archived ones included) or sub-departments cannot be deleted,
// instead of the database's bare "still in use".
func (s *DefaultService) refuseDeletingStaffedDepartment(ctx context.Context, id string) error {
	staff, err := s.deps.CRUD.ListData(ctx, "Employee", map[string]any{"department_id": id, "include_archived": true, "__skip_total": true}, 1, 0)
	if err != nil {
		return err
	}
	if len(staff) > 0 {
		return apperr.Conflict("This department still has employees, archived ones included. Move them to another department first.")
	}
	children, err := s.deps.CRUD.ListData(ctx, "Department", map[string]any{"parent_department_id": id, "__skip_total": true}, 1, 0)
	if err != nil {
		return err
	}
	if len(children) > 0 {
		return apperr.Conflict("This department has sub-departments. Move or delete them first.")
	}
	return nil
}
