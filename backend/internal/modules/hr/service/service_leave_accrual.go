package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Leave type accrual methods (leave_types.accrual_method).
const (
	// accrualNone grants the whole yearly allowance on the first of January.
	accrualNone = "none"
	// accrualMonthly earns a twelfth of the allowance for each calendar month
	// of employment, credited on the month's first day. The hire month counts
	// when the employee was hired on or before its 15th.
	accrualMonthly = "monthly"
)

// leaveAccrual is how one leave type's yearly allowance becomes available to
// one employee. It is computed from the hire date and the leave type every
// time it is needed, so nothing has to post accruals: a balance row keeps the
// year's whole entitlement (minus what was used, plus HR adjustments), and
// what is not earned yet by a date is held back from it on read.
type leaveAccrual struct {
	allowance float64
	monthly   bool
	hire      time.Time // zero when the employee has no hire date
}

func newLeaveAccrual(leaveType, employee map[string]any) leaveAccrual {
	acc := leaveAccrual{
		allowance: math.Max(0, conv.ToFloat64(leaveType["days_per_year"])),
		monthly:   strings.EqualFold(strings.TrimSpace(conv.AsString(leaveType["accrual_method"])), accrualMonthly),
	}
	if hire, ok := mapDate(employee, "hire_date"); ok {
		acc.hire = hire
	}
	return acc
}

// firstMonth is the first month the employee earns in: the hire month when
// hired on or before its 15th, else the month after. Unknown hire: any month.
func (a leaveAccrual) firstMonth() time.Time {
	if a.hire.IsZero() {
		return time.Time{}
	}
	first := monthStart(a.hire)
	if a.hire.Day() > 15 {
		first = first.AddDate(0, 1, 0)
	}
	return first
}

// monthsEarned counts the months of year credited by asOf (inclusive).
func (a leaveAccrual) monthsEarned(year int, asOf time.Time) int {
	first := a.firstMonth()
	asOf = leaveDate(asOf)
	n := 0
	for m := time.January; m <= time.December; m++ {
		start := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
		if start.After(asOf) {
			break
		}
		if !first.IsZero() && start.Before(first) {
			continue
		}
		n++
	}
	return n
}

// entitlement is what the employee earns of the leave type over year.
func (a leaveAccrual) entitlement(year int) float64 {
	if !a.monthly {
		return a.allowance
	}
	return a.earned(a.monthsEarned(year, time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)))
}

// accrued is the part of year's entitlement earned by asOf.
func (a leaveAccrual) accrued(year int, asOf time.Time) float64 {
	if !a.monthly {
		return a.allowance
	}
	return a.earned(a.monthsEarned(year, asOf))
}

// unaccrued is the part of year's entitlement not yet earned by asOf.
func (a leaveAccrual) unaccrued(year int, asOf time.Time) float64 {
	return math.Max(0, a.entitlement(year)-a.accrued(year, asOf))
}

func (a leaveAccrual) earned(months int) float64 {
	return money.Round(a.allowance*float64(months)/12, leaveDayDecimals)
}

// leaveAccrualFor loads what the accrual of a leave type for an employee
// depends on: their hire date, for a monthly-accruing type.
func (s *DefaultService) leaveAccrualFor(ctx context.Context, leaveType map[string]any, employeeID string) (leaveAccrual, error) {
	acc := newLeaveAccrual(leaveType, nil)
	if !acc.monthly {
		return acc, nil
	}
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return leaveAccrual{}, err
	}
	return newLeaveAccrual(leaveType, employee), nil
}

// leaveCarryIn is what of the employee's unused days of the leave type in
// year-1 rolls into year: at most the type's carry_over_max_days (0, the
// default, lets unused days lapse). Unused is the previous year's balance
// row (its entitlement and what it carried in, minus use, plus
// adjustments); with no row, nothing was taken, so it is that year's whole
// entitlement for an employee hired before year began. Unpaid types carry
// nothing.
func (s *DefaultService) leaveCarryIn(ctx context.Context, employeeID string, leaveType map[string]any, year int) (float64, error) {
	limit := conv.ToFloat64(leaveType["carry_over_max_days"])
	if limit <= 0 {
		return 0, nil
	}
	if paid, ok := leaveType["is_paid"].(bool); ok && !paid {
		return 0, nil
	}
	scope := tenant.FromContext(ctx)
	rows, _, err := s.deps.CRUD.List(ctx, "LeaveBalance", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "employee_id": employeeID,
		"leave_type_id": conv.AsString(leaveType["id"]), "year": year - 1, "__skip_total": true,
	}, 5, 0)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		if conv.AsString(row["employee_id"]) == employeeID && conv.AsString(row["leave_type_id"]) == conv.AsString(leaveType["id"]) &&
			int(conv.ToFloat64(row["year"])) == year-1 {
			return money.Round(math.Min(limit, math.Max(0, conv.ToFloat64(row["balance"]))), leaveDayDecimals), nil
		}
	}
	employee, err := s.employeeInScope(ctx, employeeID)
	if err != nil {
		return 0, err
	}
	hire, ok := mapDate(employee, "hire_date")
	if !ok || hire.Year() >= year {
		return 0, nil
	}
	return money.Round(math.Min(limit, newLeaveAccrual(leaveType, employee).entitlement(year-1)), leaveDayDecimals), nil
}

// leaveOpening is a year's balance before any use: its entitlement plus
// what rolls in from the year before.
func (s *DefaultService) leaveOpening(ctx context.Context, employeeID string, leaveType map[string]any, acc leaveAccrual, year int) (float64, error) {
	carry, err := s.leaveCarryIn(ctx, employeeID, leaveType, year)
	if err != nil {
		return 0, err
	}
	return money.Round(acc.entitlement(year)+carry, leaveDayDecimals), nil
}

// leaveAvailable is what the employee can take of a leave type in year by
// asOf: the balance row (whole-year entitlement minus use, plus adjustments)
// less what is not earned yet by asOf; without a row, what is earned by asOf.
// capped is false for unpaid leave without a balance row: it is not limited.
func (s *DefaultService) leaveAvailable(ctx context.Context, employeeID string, leaveType, row map[string]any, year int, asOf time.Time) (available float64, capped bool, err error) {
	if row == nil {
		if paid, ok := leaveType["is_paid"].(bool); ok && !paid {
			return 0, false, nil
		}
	}
	acc, err := s.leaveAccrualFor(ctx, leaveType, employeeID)
	if err != nil {
		return 0, false, err
	}
	if row == nil {
		carry, err := s.leaveCarryIn(ctx, employeeID, leaveType, year)
		if err != nil {
			return 0, false, err
		}
		return money.Round(acc.accrued(year, asOf)+carry, leaveDayDecimals), true, nil
	}
	return money.Round(conv.ToFloat64(row["balance"])-acc.unaccrued(year, asOf), leaveDayDecimals), true, nil
}

// insufficientLeave is the refusal for a request needing more days of a
// year than the employee has by then.
func insufficientLeave(leaveType map[string]any, need float64, year int, available float64) error {
	name := conv.AsString(leaveType["name"])
	if strings.EqualFold(conv.AsString(leaveType["accrual_method"]), accrualMonthly) {
		return apperr.Validation(fmt.Sprintf("insufficient leave balance: %g working day(s) requested in %d, %g %s day(s) accrued and left by then",
			need, year, math.Max(0, available), name))
	}
	return apperr.Validation(fmt.Sprintf("insufficient leave balance: %g working day(s) requested in %d, %g %s day(s) left",
		need, year, math.Max(0, available), name))
}

// lastDayIn is the last day of [start, end] that falls in year: the date by
// which a monthly-accruing leave's days of that year must have been earned.
func lastDayIn(year int, end time.Time) time.Time {
	end = leaveDate(end)
	if yearEnd := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC); end.After(yearEnd) {
		return yearEnd
	}
	return end
}

// leaveAsOf is the day a year's balance is shown as of: today in the current
// year, the year's last day for a past year, and before the year's first
// month for a future one (nothing of it earned yet).
func leaveAsOf(today time.Time, year int) time.Time {
	switch {
	case year < today.Year():
		return time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	case year > today.Year():
		return time.Date(year-1, time.December, 31, 0, 0, 0, 0, time.UTC)
	}
	return today
}
