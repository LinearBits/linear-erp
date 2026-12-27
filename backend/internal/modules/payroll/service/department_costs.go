package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// departmentCost is what a payroll run costs for the departments of one cost
// center. departmentID is one of them, or "" for the employees of none.
type departmentCost struct {
	departmentID string
	amounts      payrollAmounts
}

// departmentCosts splits a run's cost by the cost center its employees'
// departments on the last day of the run's period name. A run where none names
// one is a single cost, booked in one line as before.
func departmentCosts(ctx context.Context, crud plugincaps.CRUDPort, pool db.Pool, tenantID, companyID string, run map[string]any, slips []map[string]any, totals payrollAmounts) ([]departmentCost, error) {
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
	employees, err := allRows(ctx, crud.List, "Employee", map[string]any{
		"company_id": companyID, "id": map[string]any{"$in": employeeIDs}, "include_archived": true,
	})
	if err != nil {
		return nil, fmt.Errorf("load the departments of paid employees: %w", err)
	}
	departmentOf := make(map[string]string, len(employees))
	for _, e := range employees {
		departmentOf[conv.FirstString(e, "id")] = conv.FirstString(e, "department_id")
	}
	if err := departmentsOn(ctx, pool, tenantID, companyID, payrollDate(run, "period_end"), departmentOf); err != nil {
		return nil, err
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

// departmentChangesSQL is where each employee who moves on a date was on $3:
// before the first move that took effect after it, or after the last planned one
// up to it.
const departmentChangesSQL = `
SELECT DISTINCT ON (c.employee_id) c.employee_id,
	COALESCE(CASE WHEN c.status = 'applied' THEN c.previous ELSE c.changes END ->> 'department_id', '')
FROM employee_changes c
WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.kind = 'job' AND c.source = 'dated' AND c.changes ? 'department_id'
	AND ((c.status = 'applied' AND c.effective_from > $3::date) OR (c.status = 'scheduled' AND c.effective_from <= $3::date))
ORDER BY c.employee_id, c.status, CASE WHEN c.status = 'applied' THEN c.effective_from - $3::date ELSE $3::date - c.effective_from END, c.created_at`

// departmentsOn puts the department each employee was in on day over the one
// they are in now.
func departmentsOn(ctx context.Context, pool db.Pool, tenantID, companyID, day string, departmentOf map[string]string) error {
	if pool == nil || day == "" {
		return nil
	}
	rows, err := db.Querier(ctx, pool).Query(ctx, departmentChangesSQL, tenantID, companyID, day)
	if err != nil {
		return fmt.Errorf("list department changes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var employee, department string
		if err := rows.Scan(&employee, &department); err != nil {
			return fmt.Errorf("list department changes: %w", err)
		}
		if _, paid := departmentOf[employee]; paid {
			departmentOf[employee] = department
		}
	}
	return rows.Err()
}
