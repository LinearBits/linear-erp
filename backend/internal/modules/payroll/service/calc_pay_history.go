package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// payFields are the fields of an employee that say what a day is paid.
var payFields = []string{"salary", "salary_type", "hourly_rate"}

// paySegmentsKey holds an employee row's pay by date ([]paySegment, oldest
// first). A row without it is paid the same on every day.
const paySegmentsKey = "__pay_segments"

// paySegment is what an employee is paid from a day on, until the next one
// starts. The first has a zero from.
type paySegment struct {
	from time.Time
	pay  map[string]any
}

// payHistorySQL reads, in one statement, the pay in force now and every dated
// change of it: the job that applies a change cannot come between the two. An
// edit of the employee's record is no change of date (see hr.EmployeeChange).
const payHistorySQL = `
SELECT e.id, e.salary::float8, e.salary_type, e.hourly_rate::float8, c.effective_from, c.status = 'applied', c.changes, c.previous
FROM employee_changes c
JOIN employees e ON e.id = c.employee_id AND e.tenant_id = c.tenant_id AND e.company_id = c.company_id
WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND ($3 = '' OR c.employee_id = $3)
	AND c.kind = 'pay' AND c.source = 'dated' AND c.status IN ('applied', 'scheduled')
ORDER BY e.id, c.effective_from, c.created_at`

type payChange struct {
	from              time.Time
	applied           bool
	changes, previous map[string]any
}

// loadPaySegments reads the pay by date of the employees whose pay changed on a
// date (all of them, or one).
func loadPaySegments(ctx context.Context, pool db.Pool, tenantID, companyID, employeeID string) (map[string][]paySegment, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := db.Querier(ctx, pool).Query(ctx, payHistorySQL, tenantID, companyID, employeeID)
	if err != nil {
		return nil, fmt.Errorf("list pay changes: %w", err)
	}
	defer rows.Close()
	now := map[string]map[string]any{}
	made := map[string][]payChange{}
	for rows.Next() {
		var id string
		var salary, rate *float64
		var salaryType *string
		var c payChange
		var changes, previous []byte
		if err := rows.Scan(&id, &salary, &salaryType, &rate, &c.from, &c.applied, &changes, &previous); err != nil {
			return nil, fmt.Errorf("list pay changes: %w", err)
		}
		if err := json.Unmarshal(changes, &c.changes); err != nil {
			return nil, fmt.Errorf("pay change of %s: %w", id, err)
		}
		if len(previous) > 0 {
			if err := json.Unmarshal(previous, &c.previous); err != nil {
				return nil, fmt.Errorf("pay change of %s: %w", id, err)
			}
		}
		now[id] = map[string]any{"salary": derefOrNil(salary), "salary_type": derefOrNil(salaryType), "hourly_rate": derefOrNil(rate)}
		made[id] = append(made[id], c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list pay changes: %w", err)
	}
	out := make(map[string][]paySegment, len(made))
	for id, changes := range made {
		out[id] = paySegments(now[id], changes)
	}
	return out, nil
}

func derefOrNil[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}

// paySegments works out the pay by date from the pay in force now: it walks
// back over the changes that took effect and forward over the planned ones.
// changes are oldest first; the ones that took effect come before the others.
func paySegments(now map[string]any, changes []payChange) []paySegment {
	applied := 0
	for applied < len(changes) && changes[applied].applied {
		applied++
	}
	out := make([]paySegment, len(changes)+1)
	pay := now
	for i := applied; i > 0; i-- {
		out[i] = paySegment{from: changes[i-1].from, pay: pay}
		pay = maps.Clone(pay)
		maps.Copy(pay, changes[i-1].previous)
	}
	out[0].pay = pay
	pay = now
	for i := applied; i < len(changes); i++ {
		pay = maps.Clone(pay)
		maps.Copy(pay, changes[i].changes)
		out[i+1] = paySegment{from: changes[i].from, pay: pay}
	}
	return out
}

// withPaySegments gives the employees whose pay changed on a date the pay of
// the period's last day (a period is paid at its own pay, whenever it is
// calculated) and their pay by date.
func withPaySegments(employees []map[string]any, segments map[string][]paySegment, period payrollPeriod) []map[string]any {
	if len(segments) == 0 {
		return employees
	}
	out := make([]map[string]any, len(employees))
	for i, emp := range employees {
		out[i] = emp
		mine, ok := segments[mapString(emp, "id")]
		if !ok {
			continue
		}
		last := period.end
		if left, ok := mapDate(emp, "termination_date"); ok && left.Before(last) {
			last = left
		}
		out[i] = maps.Clone(emp)
		out[i][paySegmentsKey] = mine
		maps.Copy(out[i], payOn(out[i], last))
	}
	return out
}

// payOn is what the employee is paid on a day.
func payOn(emp map[string]any, day time.Time) map[string]any {
	segments, _ := emp[paySegmentsKey].([]paySegment)
	pay := emp
	for _, s := range segments {
		if day.Before(s.from) {
			break
		}
		pay = s.pay
	}
	return pay
}

// everHourly reports whether the employee is, or on some day was, paid by the
// hour.
func everHourly(emp map[string]any) bool {
	segments, _ := emp[paySegmentsKey].([]paySegment)
	for _, s := range segments {
		if isHourly(s.pay) {
			return true
		}
	}
	return isHourly(emp)
}

// payPart is a stretch of days paid the same.
type payPart struct {
	days dayRange
	pay  map[string]any
}

// payParts splits the days an employee is employed in the period by what they
// are paid: one part when their pay does not change in it, none when they are
// not employed in it.
func (p payrollPeriod) payParts(emp map[string]any) []payPart {
	from, to := p.employedWindow(emp)
	if to.Before(from) {
		return nil
	}
	segments, _ := emp[paySegmentsKey].([]paySegment)
	if len(segments) == 0 {
		return []payPart{{days: dayRange{from: from, to: to}, pay: emp}}
	}
	var out []payPart
	for i, s := range segments {
		part := dayRange{from: from, to: to}
		if s.from.After(part.from) {
			part.from = s.from
		}
		if i+1 < len(segments) && !segments[i+1].from.After(part.to) {
			part.to = segments[i+1].from.AddDate(0, 0, -1)
		}
		if part.days() == 0 {
			continue
		}
		if n := len(out); n > 0 && samePay(out[n-1].pay, s.pay) {
			out[n-1].days.to = part.to
			continue
		}
		out = append(out, payPart{days: part, pay: s.pay})
	}
	return out
}

func samePay(a, b map[string]any) bool {
	if isHourly(a) != isHourly(b) {
		return false
	}
	for _, field := range payFields {
		x, _ := mapFloatOK(a, field)
		y, _ := mapFloatOK(b, field)
		if field != "salary_type" && x != y {
			return false
		}
	}
	return isHourly(a) || monthlySalary(1, mapString(a, "salary_type")) == monthlySalary(1, mapString(b, "salary_type"))
}

// ratedHours are the approved hours of an hourly employee paid at one rate;
// overtime is the part of them over the daily limit.
type ratedHours struct {
	rate, hours, overtime float64
}

// hoursByRate groups an hourly employee's approved hours by the rate of their
// day. Their pay does not change by date: one group.
func hoursByRate(emp map[string]any, inputs payrollInputs) []ratedHours {
	id := mapString(emp, "id")
	days := inputs.hoursByDay[id]
	if len(days) == 0 {
		rate, _ := mapFloatOK(emp, "hourly_rate")
		return []ratedHours{{rate: rate, hours: inputs.approvedHours[id], overtime: inputs.overtimeHours[id]}}
	}
	var out []ratedHours
	for _, day := range sortedDays(days) {
		rate, _ := mapFloatOK(payOn(emp, day), "hourly_rate")
		if n := len(out); n == 0 || out[n-1].rate != rate {
			out = append(out, ratedHours{rate: rate})
		}
		last := &out[len(out)-1]
		last.hours += days[day].hours
		last.overtime += days[day].overtime
	}
	return out
}

// baseLines names what base pay is made of: one line, or one for each stretch
// of days paid differently.
func baseLines(parts []types.PayslipLineDTO, decimals int) (float64, []types.PayslipLineDTO) {
	total := 0.0
	for _, line := range parts {
		total += line.Amount
	}
	total = money.Round(total, decimals)
	if len(parts) == 1 {
		parts[0].Name = "Base pay"
	}
	return total, parts
}

// rangeLabel is a stretch of days as a payslip reads it.
func rangeLabel(d dayRange) string {
	if d.from.Equal(d.to) {
		return d.from.Format("2 Jan")
	}
	return d.from.Format("2 Jan") + " to " + d.to.Format("2 Jan")
}
