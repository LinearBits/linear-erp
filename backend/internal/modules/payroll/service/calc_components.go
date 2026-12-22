package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// salaryAssignments are the company's salary component assignments: employee
// → component → assignments, each for its own dates.
type salaryAssignments map[string]map[string][]map[string]any

// payrollSalaryAssignments loads the company's salary component assignments.
func payrollSalaryAssignments(
	ctx context.Context,
	crudPort plugincaps.CRUDPort,
	tenantID, companyID string,
) (salaryAssignments, error) {
	filter := map[string]any{"company_id": companyID, "__skip_total": true}
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	out := salaryAssignments{}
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
			emp, component := mapString(row, "employee_id"), mapString(row, "salary_component_id")
			if out[emp] == nil {
				out[emp] = map[string][]map[string]any{}
			}
			out[emp][component] = append(out[emp][component], row)
		}
		if len(page) < int(batch) {
			return out, nil
		}
	}
}

// dueComponent is a salary component as one employee gets it, and the share
// of their paid days in the period it applies to (1 is all of them).
type dueComponent struct {
	row   map[string]any
	share float64
}

// dayRange is a run of days, both ends included; a zero end is open.
type dayRange struct{ from, to time.Time }

func rangeOf(row map[string]any) dayRange {
	from, _ := mapDate(row, "starts_on")
	to, _ := mapDate(row, "ends_on")
	return dayRange{from: from, to: to}
}

// within is the part of the range inside r.
func (d dayRange) within(r dayRange) dayRange {
	if d.from.IsZero() || (!r.from.IsZero() && r.from.After(d.from)) {
		d.from = r.from
	}
	if d.to.IsZero() || (!r.to.IsZero() && r.to.Before(d.to)) {
		d.to = r.to
	}
	return d
}

func (d dayRange) days() int { return inclusiveDays(d.from, d.to) }

// employeeComponents are the salary components that apply to one employee in
// the period: every "all" component, and each "selected" component the
// employee is assigned to. An assignment's amount or rate replaces the
// component's on the assignment's days; on other days an "all" component
// keeps its own and a "selected" one is not paid. A component or assignment
// that starts or ends inside the period counts for its days only.
func employeeComponents(emp map[string]any, components []map[string]any, assignments salaryAssignments, period payrollPeriod) []dueComponent {
	mine := assignments[mapString(emp, "id")]
	from, to := period.employedWindow(emp)
	paid := dayRange{from: from, to: to}
	if paid.days() == 0 {
		// Late hours of someone who left before the period: the dates are
		// read against the period itself.
		paid = dayRange{from: period.start, to: period.end}
	}
	out := make([]dueComponent, 0, len(components))
	add := func(row map[string]any, days int) {
		switch {
		case days <= 0:
		case days >= paid.days():
			out = append(out, dueComponent{row: row, share: 1})
		default:
			out = append(out, dueComponent{row: row, share: float64(days) / float64(paid.days())})
		}
	}
	for _, c := range components {
		window := rangeOf(c).within(paid)
		rest := window.days()
		for _, assignment := range mine[mapString(c, "id")] {
			days := rangeOf(assignment).within(window).days()
			if days <= 0 {
				continue
			}
			rest -= days
			own := maps.Clone(c)
			for _, field := range []string{"amount", "rate"} {
				if v, ok := assignment[field]; ok && v != nil {
					own[field] = v
				}
			}
			add(own, days)
		}
		if !strings.EqualFold(mapString(c, "applies_to"), "selected") {
			add(c, rest)
		}
	}
	return out
}

// mergeComponentLines adds up the lines one component got for different dates
// of the period, so a payslip names it once.
func mergeComponentLines(lines []types.PayslipLineDTO, decimals int) []types.PayslipLineDTO {
	out := lines[:0:0]
	at := map[string]int{}
	for _, l := range lines {
		if i, ok := at[l.ComponentID]; ok && l.ComponentID != "" {
			out[i].Amount = money.Round(out[i].Amount+l.Amount, decimals)
			continue
		}
		at[l.ComponentID] = len(out)
		out = append(out, l)
	}
	return out
}
