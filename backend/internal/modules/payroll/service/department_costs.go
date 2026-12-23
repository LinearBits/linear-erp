package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// departmentCost is what a payroll run costs for the departments of one cost
// center. departmentID is one of them, or "" for the employees of none.
type departmentCost struct {
	departmentID string
	amounts      payrollAmounts
}

// departmentCosts splits a run's cost by the cost center its employees'
// departments name. A run where none names one is a single cost, booked in one
// line as before.
func departmentCosts(ctx context.Context, crud plugincaps.CRUDPort, companyID string, slips []map[string]any, totals payrollAmounts) ([]departmentCost, error) {
	whole := []departmentCost{{amounts: totals}}
	departments, err := allRows(ctx, crud.List, "Department", map[string]any{"company_id": companyID})
	if err != nil {
		return nil, fmt.Errorf("load departments: %w", err)
	}
	centers := map[string]string{}
	for _, d := range departments {
		if ref := strings.ToLower(strings.TrimSpace(conv.FirstString(d, "cost_center"))); ref != "" {
			centers[conv.FirstString(d, "id")] = ref
		}
	}
	if len(centers) == 0 {
		return whole, nil
	}
	employeeIDs := make([]string, 0, len(slips))
	for _, slip := range slips {
		employeeIDs = append(employeeIDs, conv.FirstString(slip, "employee_id"))
	}
	employees, err := allRows(ctx, crud.List, "Employee", map[string]any{"company_id": companyID, "id": map[string]any{"$in": employeeIDs}})
	if err != nil {
		return nil, fmt.Errorf("load the departments of paid employees: %w", err)
	}
	departmentOf := make(map[string]string, len(employees))
	for _, e := range employees {
		departmentOf[conv.FirstString(e, "id")] = conv.FirstString(e, "department_id")
	}
	var out []departmentCost
	at := map[string]int{}
	for _, slip := range slips {
		amounts, err := payslipAmounts(slip, totals.decimals)
		if err != nil {
			return nil, err
		}
		department := departmentOf[conv.FirstString(slip, "employee_id")]
		center := centers[department]
		if center == "" {
			department = ""
		}
		i, ok := at[center]
		if !ok {
			i = len(out)
			at[center] = i
			out = append(out, departmentCost{departmentID: department, amounts: payrollAmounts{decimals: totals.decimals}})
		}
		out[i].amounts = out[i].amounts.plus(amounts)
	}
	return out, nil
}
