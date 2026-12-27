package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// runNumberPrefixes start the automatic number of each run type.
var runNumberPrefixes = map[string]string{
	types.RunTypeRegular:  "PR",
	types.RunTypeOffCycle: "OC",
	types.RunTypeFinal:    "FP",
}

// runTypeOf is a stored run's type; a run without one is regular.
func runTypeOf(run map[string]any) string {
	if t := strings.ToLower(strings.TrimSpace(mapString(run, "run_type"))); t != "" {
		return t
	}
	return types.RunTypeRegular
}

// normalizeRunType checks the run type of a request and who it pays.
func normalizeRunType(req *types.ProcessPayrollRequest) error {
	req.RunType = strings.ToLower(strings.TrimSpace(req.RunType))
	if req.RunType == "" {
		req.RunType = types.RunTypeRegular
	}
	seen := map[string]bool{}
	ids := req.EmployeeIDs[:0:0]
	for _, id := range req.EmployeeIDs {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	req.EmployeeIDs = ids
	switch req.RunType {
	case types.RunTypeRegular:
		if len(ids) > 0 {
			return apperr.Validation("a regular payroll run pays everyone; use an off-cycle or final pay run for chosen employees")
		}
	case types.RunTypeOffCycle:
	case types.RunTypeFinal:
		if len(ids) == 0 {
			return apperr.Validation("choose the employees who left to calculate their final pay")
		}
	default:
		return apperr.Validation("run_type must be regular, off_cycle or final")
	}
	return nil
}

// chosenEmployees are the employees of ids; one that is not in the company
// refuses the run. A final run pays only employees whose last day is in the
// period.
func chosenEmployees(employees []map[string]any, ids []string, runType string, period payrollPeriod) ([]map[string]any, error) {
	if len(ids) == 0 {
		return employees, nil
	}
	byID := make(map[string]map[string]any, len(employees))
	for _, emp := range employees {
		byID[mapString(emp, "id")] = emp
	}
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		emp := byID[id]
		if emp == nil {
			return nil, apperr.Validation("employee " + id + " was not found in this company")
		}
		if runType == types.RunTypeFinal {
			left, ok := mapDate(emp, "termination_date")
			if !ok || left.Before(period.start) || left.After(period.end) {
				return nil, apperr.Validation(fmt.Sprintf("%s has no last day between %s and %s; set the termination date on the employee first",
					payrollEmployeeName(emp), period.start.Format(time.DateOnly), period.end.Format(time.DateOnly)))
			}
		}
		out = append(out, emp)
	}
	return out, nil
}

// otherSalary is another live run that pays an employee's salary for part of
// the period, and the last day it pays (zero when its payslip does not say).
type otherSalary struct {
	run     string
	through time.Time
}

// leaves is the employee as this run pays them: from the day after the ones the
// other run pays. ok is false when it pays every day they are employed.
func (o otherSalary) leaves(emp map[string]any, period payrollPeriod) (rest map[string]any, ok bool) {
	from, to := period.employedWindow(emp)
	if o.through.IsZero() || !o.through.Before(to) {
		return emp, false
	}
	if !o.through.Before(from) {
		emp = maps.Clone(emp)
		emp["hire_date"] = o.through.AddDate(0, 0, 1)
	}
	return emp, true
}

// salaryPaidElsewhere is, per employee, the other live run that already
// pays their salary for part of the period: a final run for a regular one, a
// regular or final run for a final one. Nobody is paid the same days twice.
func salaryPaidElsewhere(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID, runType string, period payrollPeriod) (map[string]otherSalary, error) {
	out := map[string]otherSalary{}
	if runType == types.RunTypeOffCycle {
		return out, nil
	}
	numbers := map[string]string{}
	var ids []any
	filter := map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"period_start": map[string]any{"$lte": period.end.Format(time.DateOnly)},
		"period_end":   map[string]any{"$gte": period.start.Format(time.DateOnly)},
		"__skip_total": true,
	}
	const batch = int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "PayrollRun", filter, batch, offset)
		if err != nil {
			return nil, fmt.Errorf("list payroll runs of the period: %w", err)
		}
		for _, run := range page {
			id := mapString(run, "id")
			if id == runID || payrollRunIsDead(run) || !overlaps(run, period) {
				continue
			}
			other := runTypeOf(run)
			if other == types.RunTypeFinal || (other == types.RunTypeRegular && runType == types.RunTypeFinal) {
				numbers[id] = mapString(run, "run_number")
				ids = append(ids, id)
			}
		}
		if len(page) < int(batch) {
			break
		}
	}
	const chunk = 200
	for start := 0; start < len(ids); start += chunk {
		slipFilter := map[string]any{
			"company_id": companyID, "payroll_run_id": map[string]any{"$in": ids[start:min(start+chunk, len(ids))]}, "__skip_total": true,
		}
		for offset := int32(0); ; offset += batch {
			page, _, err := crudPort.List(ctx, "Payslip", slipFilter, batch, offset)
			if err != nil {
				return nil, fmt.Errorf("list payslips of the period: %w", err)
			}
			for _, slip := range page {
				number, ok := numbers[mapString(slip, "payroll_run_id")]
				if !ok || strings.EqualFold(mapString(slip, "status"), "cancelled") {
					continue
				}
				emp := mapString(slip, "employee_id")
				other := otherSalary{run: number, through: out[emp].through}
				if through, ok := mapDate(slip, "salary_paid_through"); ok && through.After(other.through) {
					other.through = through
				}
				out[emp] = other
			}
			if len(page) < int(batch) {
				break
			}
		}
	}
	return out, nil
}

// overlaps reports whether a stored run covers part of the period.
func overlaps(run map[string]any, period payrollPeriod) bool {
	start, okStart := mapDate(run, "period_start")
	end, okEnd := mapDate(run, "period_end")
	return !okStart || !okEnd || (!end.Before(period.start) && !start.After(period.end))
}

// payrollEmployeeName is how a run names an employee.
func payrollEmployeeName(emp map[string]any) string {
	if n := mapString(emp, "full_name"); n != "" {
		return n
	}
	if n := strings.TrimSpace(mapString(emp, "first_name") + " " + mapString(emp, "last_name")); n != "" {
		return n
	}
	for _, key := range []string{"employee_number", "email"} {
		if n := mapString(emp, key); n != "" {
			return n
		}
	}
	return mapString(emp, "id")
}
