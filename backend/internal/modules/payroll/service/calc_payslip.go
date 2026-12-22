package service

import (
	"fmt"
	"math"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
)

// sumPayrollPreviews totals the payslips in the minor units of the payroll
// currency (decimals).
func sumPayrollPreviews(previews []types.PayslipPreviewDTO, decimals int) payrollTotals {
	var t payrollTotals
	for _, p := range previews {
		t.gross += p.Gross
		t.deductions += p.Deductions
		t.tax += p.Tax
		t.net += p.Net
		t.employerBenefits += p.EmployerBenefit
		t.employerContributions += p.EmployerContributions
	}
	t.gross = money.Round(t.gross, decimals)
	t.deductions = money.Round(t.deductions, decimals)
	t.tax = money.Round(t.tax, decimals)
	t.net = money.Round(t.net, decimals)
	t.employerBenefits = money.Round(t.employerBenefits, decimals)
	t.employerContributions = money.Round(t.employerContributions, decimals)
	return t
}

// paidEmploymentStatuses are paid in full for the period; any other status is
// paid only for the days before its termination_date inside the period.
var paidEmploymentStatuses = map[string]struct{}{
	"active": {}, "probation": {}, "on_leave": {},
}

var unpaidEmploymentStatuses = map[string]struct{}{
	"inactive": {}, "terminated": {}, "resigned": {},
}

// payrollInputs are the run-level inputs to the payslip calculation.
type payrollInputs struct {
	// decimals of the payroll currency (the company base currency): every
	// amount is rounded to its minor units.
	decimals int
	// taxBrackets is the company's annual tax table (rates as fractions).
	taxBrackets []TaxBracket
	// approvedHours are each hourly employee's approved timesheet hours in
	// the period; overtimeHours the part of them paid at the overtime rate.
	approvedHours map[string]float64
	overtimeHours map[string]float64
	// hoursByDay are the same hours by day, for the employees whose pay
	// changed on a date.
	hoursByDay map[string]map[time.Time]dayHours
	// settings are the company's payroll settings (overtime rate, unpaid
	// leave day basis).
	settings hrsettings.Settings
	// unpaidLeave holds each employee's approved unpaid leave working days
	// since payroll began and the days earlier runs deducted.
	unpaidLeave approvedLeave
	// daysOff are the leave and holidays the run pays hourly staff.
	daysOff daysOff
	// calendar is the company's weekend and holidays in the period.
	calendar workCalendar
	// ytd is each employee's taxable pay and tax withheld by their earlier
	// payslips of the (calendar) tax year, and where the first of them starts.
	ytd map[string]yearToDate
	// benefits holds each employee's benefit enrolments covering the period.
	benefits map[string][]benefitCharge
	// salaryAssignments are the employee → component assignments
	// (EmployeeSalaryComponent) with optional amount/rate overrides.
	salaryAssignments salaryAssignments
	// payItems are each employee's approved pay items due by the period end.
	payItems map[string][]payItem
	// itemsOnly is an off-cycle run: it pays pay items and nothing else.
	itemsOnly bool
	// paidElsewhere names the other run that already pays an employee's
	// salary for part of the period: this one pays them hours and items only.
	paidElsewhere map[string]string
}

// isHourly reports whether the employee is paid hourly_rate per approved
// timesheet hour (salary_type "hourly"); otherwise salary is a monthly or,
// with salary_type "annual", a yearly amount.
func isHourly(emp map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(mapString(emp, "salary_type")), salaryTypeHourly)
}

// overtimeLine is an hourly employee's overtime: the hours over the daily
// threshold, paid at multiplier times the rate on top of nothing else (base
// pay then covers only the other hours).
type overtimeLine struct {
	hours, multiplier, amount float64
}

func overtimePay(hours, rate, multiplier float64, decimals int) overtimeLine {
	hours = math.Round(hours*100) / 100
	if hours <= 0 || rate <= 0 || multiplier <= 0 {
		return overtimeLine{}
	}
	return overtimeLine{hours: hours, multiplier: multiplier, amount: money.Round(hours*rate*multiplier, decimals)}
}

// plus adds overtime paid at another hourly rate.
func (o overtimeLine) plus(other overtimeLine, decimals int) overtimeLine {
	if other.amount <= 0 {
		return o
	}
	return overtimeLine{
		hours: math.Round((o.hours+other.hours)*100) / 100, multiplier: other.multiplier,
		amount: money.Round(o.amount+other.amount, decimals),
	}
}

func (o overtimeLine) name() string {
	return fmt.Sprintf("Overtime (%g h at %g×)", o.hours, o.multiplier)
}

func monthlySalary(salary float64, salaryType string) float64 {
	if strings.EqualFold(strings.TrimSpace(salaryType), salaryTypeAnnual) {
		return salary / 12
	}
	return salary
}

// componentLines are the payslip lines of an employee's earning or
// deduction components: a fixed amount scaled to the period, or a percentage
// of the earned base, each for the component's share of the paid days and
// rounded to the currency's minor units (decimals).
func componentLines(components []dueComponent, lineType string, scale, earnedBase float64, decimals int) ([]types.PayslipLineDTO, error) {
	out := make([]types.PayslipLineDTO, 0, len(components))
	for _, due := range components {
		c, scale, earnedBase := due.row, scale*due.share, earnedBase*due.share
		name := mapString(c, "name")
		if name == "" {
			name = mapString(c, "id")
		}
		var amount float64
		if strings.EqualFold(mapString(c, "calculation_type"), "percentage") {
			r, ok := mapFloatOK(c, "rate")
			if !ok {
				return nil, fmt.Errorf("salary component %q has a rate that is not a number (%v)", name, c["rate"])
			}
			base := earnedBase
			// A ceiling (max_base, monthly) caps the pay the rate applies
			// to, scaled to the period like a fixed amount.
			if ceiling, ok := mapFloatOK(c, "max_base"); ok && c["max_base"] != nil && ceiling > 0 && base > ceiling*scale {
				base = ceiling * scale
			}
			amount = base * r / 100
		} else {
			a, ok := mapFloatOK(c, "amount")
			if !ok {
				return nil, fmt.Errorf("salary component %q has an amount that is not a number (%v)", name, c["amount"])
			}
			amount = a * scale
		}
		amount = money.Round(amount, decimals)
		if amount == 0 {
			continue
		}
		out = append(out, types.PayslipLineDTO{
			Type: lineType, ComponentID: mapString(c, "id"), Name: name, Amount: amount,
			Taxable: (lineType == "earning" && mapBool(c, "is_taxable")) ||
				(lineType == "deduction" && mapBool(c, "deduct_before_tax")),
		})
	}
	return mergeComponentLines(out, decimals), nil
}

// sumLines is the total of lines and the taxable part of it, in minor units
// of a currency with the given decimals.
func sumLines(lines []types.PayslipLineDTO, decimals int) (total, taxable float64) {
	for _, l := range lines {
		total += l.Amount
		if l.Taxable {
			taxable += l.Amount
		}
	}
	return money.Round(total, decimals), money.Round(taxable, decimals)
}

// skippedSummary renders excluded employees for the run's notes so an
// operator sees who was left unpaid and why.
func skippedSummary(skipped []types.SkippedEmployeeDTO) string {
	if len(skipped) == 0 {
		return ""
	}
	parts := make([]string, 0, len(skipped))
	for _, s := range skipped {
		parts = append(parts, fmt.Sprintf("%s (%s)", s.EmployeeName, s.Reason))
	}
	return fmt.Sprintf("Not paid in this run (%d): %s", len(skipped), strings.Join(parts, "; "))
}

func splitSalaryComponents(components []dueComponent) (earnings, deductions, employer []dueComponent) {
	for _, c := range components {
		if !mapBool(c.row, "is_active") {
			continue
		}
		switch strings.ToLower(mapString(c.row, "component_type")) {
		case "deduction":
			deductions = append(deductions, c)
		case "employer_contribution":
			employer = append(employer, c)
		default:
			earnings = append(earnings, c)
		}
	}
	return earnings, deductions, employer
}
