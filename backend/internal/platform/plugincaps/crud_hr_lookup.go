package plugincaps

import (
	"context"
	"fmt"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// EmployeeDisplayName is an employee row's name: its full name, else first
// and last name.
func EmployeeDisplayName(emp map[string]any) string {
	text := func(k string) string {
		if v, ok := emp[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	if name := text("full_name"); name != "" {
		return name
	}
	return strings.TrimSpace(text("first_name") + " " + text("last_name"))
}

// CRUDHRLookup adapts platform.crud for HR/Employee reads without importing feature modules.
type CRUDHRLookup struct {
	crud CRUDPort
}

// NewCRUDHRLookup returns an HRLookupPort backed by CRUDPort.
func NewCRUDHRLookup(crud CRUDPort) HRLookupPort {
	return &CRUDHRLookup{crud: crud}
}

func (p *CRUDHRLookup) GetEmployee(ctx context.Context, _, _, employeeID string) (map[string]any, error) {
	return crudGetRecord(ctx, p.crud, "Employee", employeeID, "employee_id is required", "plugincaps.hr.get_employee_failed", "plugincaps.CRUDHRLookup.GetEmployee")
}

func (p *CRUDHRLookup) FindEmployeeByUser(ctx context.Context, tenantID, companyID, userID string) (map[string]any, error) {
	if userID == "" {
		return nil, apperr.Validation("user_id is required")
	}
	filters := map[string]any{"user_id": userID}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, _, err := p.crud.List(ctx, "Employee", filters, 1, 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.hr.find_employee_by_user_failed", "plugincaps.CRUDHRLookup.FindEmployeeByUser", "crud_list", err)
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFoundMsg("employee not found")
	}
	return rows[0], nil
}

func (p *CRUDHRLookup) ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, "Employee", "plugincaps.hr.list_employees_failed", "plugincaps.CRUDHRLookup.ListEmployees", filters, limit, offset)
}

var _ HRLookupPort = (*CRUDHRLookup)(nil)
