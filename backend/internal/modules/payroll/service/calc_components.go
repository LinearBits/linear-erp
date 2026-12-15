package service

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// payrollSalaryAssignments loads the company's employee salary-component
// assignments: employee id → component id → assignment row.
func payrollSalaryAssignments(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
) (map[string]map[string]map[string]any, error) {
	filter := map[string]any{"company_id": companyID, "__skip_total": true}
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	out := map[string]map[string]map[string]any{}
	batch := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "EmployeeSalaryComponent", filter, batch, offset)
		if err != nil {
			return nil, fmt.Errorf("list salary component assignments: %w", err)
		}
		for _, row := range page {
			if mapString(row, "company_id") != companyID {
				continue
			}
			emp := mapString(row, "employee_id")
			if out[emp] == nil {
				out[emp] = map[string]map[string]any{}
			}
			out[emp][mapString(row, "salary_component_id")] = row
		}
		if len(page) < int(batch) {
			return out, nil
		}
	}
}

// employeeComponents are the salary components that apply to one employee:
// every "all" component, and each "selected" component the employee is
// assigned to. An assignment's amount or rate replaces the component's.
func employeeComponents(emp map[string]any, components []map[string]any, assignments map[string]map[string]map[string]any) []map[string]any {
	mine := assignments[mapString(emp, "id")]
	out := make([]map[string]any, 0, len(components))
	for _, c := range components {
		assignment, assigned := mine[mapString(c, "id")]
		if !assigned {
			if strings.EqualFold(mapString(c, "applies_to"), "selected") {
				continue
			}
			out = append(out, c)
			continue
		}
		own := maps.Clone(c)
		for _, field := range []string{"amount", "rate"} {
			if v, ok := assignment[field]; ok && v != nil {
				own[field] = v
			}
		}
		out = append(out, own)
	}
	return out
}
