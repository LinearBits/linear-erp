package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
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
	// settings are the company's payroll settings (overtime rate, unpaid
	// leave day basis).
	settings hrsettings.Settings
	// unpaidLeave holds each employee's approved unpaid leave working days
	// since payroll began and the days earlier runs deducted.
	unpaidLeave unpaidLeave
	// calendar is the company's weekend and holidays in the period.
	calendar workCalendar
	// ytd is each employee's taxable pay and tax withheld by their earlier
	// payslips of the (calendar) tax year, and where the first of them starts.
	ytd map[string]yearToDate
	// benefits holds each employee's benefit enrolments covering the period.
	benefits map[string][]benefitCharge
	// salaryAssignments are the employee → component assignments
	// (EmployeeSalaryComponent) with optional amount/rate overrides.
	salaryAssignments map[string]map[string]map[string]any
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

func (o overtimeLine) name() string {
	return fmt.Sprintf("Overtime (%g h at %g×)", o.hours, o.multiplier)
}

func monthlySalary(salary float64, salaryType string) float64 {
	if strings.EqualFold(strings.TrimSpace(salaryType), salaryTypeAnnual) {
		return salary / 12
	}
	return salary
}

// buildPayrollPreviews calculates each employee's payslip. An employee who
// cannot be paid (no salary, no hours, negative net) is skipped with the
// reason; a salary component whose rate or amount is not a number fails the
// whole run, since paying it as 0 would underpay everyone it applies to.
func buildPayrollPreviews(
	ctx context.Context,
	employees []map[string]any,
	components []map[string]any,
	inputs payrollInputs,
	period payrollPeriod,
) ([]types.PayslipPreviewDTO, []types.SkippedEmployeeDTO, error) {
	out := make([]types.PayslipPreviewDTO, 0, len(employees))
	var skipped []types.SkippedEmployeeDTO

	empName := func(emp map[string]any) string {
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
	skip := func(emp map[string]any, reason string) {
		skipped = append(skipped, types.SkippedEmployeeDTO{
			EmployeeID:   mapString(emp, "id"),
			EmployeeName: empName(emp),
			Reason:       reason,
		})
	}

	d := inputs.decimals
	months := period.months()

	for _, emp := range employees {
		id := mapString(emp, "id")
		hourly := isHourly(emp)
		hours := inputs.approvedHours[id]
		status := strings.ToLower(strings.TrimSpace(mapString(emp, "employment_status")))
		_, paidStatus := paidEmploymentStatuses[status]
		_, hasTermination := mapDate(emp, "termination_date")
		if !paidStatus && !hasTermination {
			// Former staff earn nothing; an unrecognised status is reported
			// rather than silently dropped.
			if _, gone := unpaidEmploymentStatuses[status]; !gone {
				skip(emp, "employment status "+status+" is not paid")
			}
			continue
		}
		fraction := period.employedFraction(emp)
		if fraction <= 0 && (!hourly || hours <= 0) {
			if paidStatus {
				skip(emp, "not employed during the pay period")
			}
			continue
		}
		scale := months * fraction
		var periodBase float64
		var leave leaveAdjustment
		var overtime overtimeLine
		if hourly {
			rate, valid := mapFloatOK(emp, "hourly_rate")
			if !valid || !(rate > 0) || math.IsInf(rate, 0) {
				skip(emp, "hourly employee has no hourly rate")
				continue
			}
			if hours <= 0 {
				skip(emp, "hourly employee: no approved timesheet hours in the pay period")
				continue
			}
			overtime = overtimePay(inputs.overtimeHours[id], rate, inputs.settings.OvertimeMultiplier, d)
			periodBase = money.Round((hours-overtime.hours)*rate, d)
		} else {
			base, salaryOK := mapFloatOK(emp, "salary")
			if !salaryOK || math.IsNaN(base) || math.IsInf(base, 0) {
				logging.InfraEvent(ctx, slog.LevelWarn, "payroll.employee_skipped_invalid_salary",
					slog.String("employee_id", id),
					slog.String("raw_salary", fmt.Sprintf("%v", emp["salary"])),
					slog.String(logging.FieldFailureLocation, "hr.service_payroll.buildPayrollPreviews"),
					slog.String(logging.FieldFailureReason, "salary_not_numeric"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				)
				skip(emp, "salary field is non-numeric")
				continue
			}
			if base <= 0 {
				skip(emp, "no salary set")
				continue
			}
			monthly := monthlySalary(base, mapString(emp, "salary_type"))
			periodBase = money.Round(monthly*scale, d)
			leave = unpaidLeaveAdjustment(emp, monthly*months, periodBase, period, inputs)
		}
		// This period's unpaid leave reduces the salary it earns: rate-based
		// components follow the reduced base. Leave of earlier periods
		// deducted or refunded now changes this payslip's pay and tax.
		earnedBase := periodBase - leave.currentAmount

		earningComps, deductionComps, employerComps := splitSalaryComponents(employeeComponents(emp, components, inputs.salaryAssignments))
		earningLines, err := componentLines(earningComps, "earning", scale, earnedBase, d)
		if err != nil {
			return nil, nil, err
		}
		deductionLines, err := componentLines(deductionComps, "deduction", scale, earnedBase, d)
		if err != nil {
			return nil, nil, err
		}
		employerLines, err := componentLines(employerComps, "employer_contribution", scale, earnedBase, d)
		if err != nil {
			return nil, nil, err
		}
		employerContributions, _ := sumLines(employerLines, d)
		earnings, taxableEarnings := sumLines(earningLines, d)
		earnings = money.Round(earnings+leave.refundAmount+overtime.amount, d)
		taxableEarnings = money.Round(taxableEarnings+leave.refundAmount+overtime.amount, d)
		// Deductions taken before tax (employee social insurance) reduce
		// taxable pay.
		componentDeductions, preTaxDeductions := sumLines(deductionLines, d)

		// Benefit contributions: pre-tax ones reduce taxable pay; both are
		// deductions from net pay.
		benefit := benefitsFor(emp, inputs.benefits[mapString(emp, "id")], period, d)
		deductions := money.Round(componentDeductions+benefit.preTax+benefit.postTax, d)
		gross := money.Round(earnedBase-leave.lateAmount+earnings, d)
		taxableBase := math.Max(0, earnedBase-leave.lateAmount+taxableEarnings-benefit.preTax-preTaxDeductions)

		// Cumulative year to date: the brackets are annual, so the tax due on
		// the year's taxable pay so far is the tax on it annualized over the
		// part of the year this system paid the employee (from their first
		// payslip of the year, or this period when it is the first, or their
		// later hire date, to the period end or their termination date),
		// times that share of the year; this payslip withholds what earlier
		// ones did not. Months nobody paid them here are not assumed unpaid:
		// that would spread this pay over them and under-withhold.
		// Over-withholding is not refunded mid-year.
		prior := inputs.ytd[mapString(emp, "id")]
		windowStart := period.start
		if !prior.from.IsZero() && prior.from.Before(windowStart) {
			windowStart = prior.from
		}
		if hired, ok := mapDate(emp, "hire_date"); ok && hired.After(windowStart) && !hired.After(period.end) {
			windowStart = hired
		}
		windowEnd := period.end
		if left, ok := mapDate(emp, "termination_date"); ok && left.Before(windowEnd) && !left.Before(windowStart) {
			windowEnd = left
		}
		yearShare := yearMonths(windowStart, windowEnd) / 12
		taxablePay := money.Round(taxableBase, d)
		ytdTaxable := prior.taxable + taxablePay
		ytdTax := computeBracketTax(ytdTaxable/yearShare, inputs.taxBrackets) * yearShare
		tax := money.Round(math.Max(0, ytdTax-prior.tax), d)
		net := money.Round(gross-deductions-tax, d)
		// An employee whose deductions and tax exceed their pay is not paid a
		// negative amount: they are left out and reported.
		if net < 0 {
			skip(emp, "computed net pay is negative")
			continue
		}

		lines := []types.PayslipLineDTO{{Type: "base", Name: "Base pay", Amount: periodBase, Taxable: true}}
		lines = append(lines, leaveAdjustmentLines(leave)...)
		if overtime.amount > 0 {
			lines = append(lines, types.PayslipLineDTO{Type: "earning", Name: overtime.name(), Amount: overtime.amount, Taxable: true})
		}
		lines = append(lines, earningLines...)
		lines = append(lines, deductionLines...)
		if benefit.preTax > 0 {
			lines = append(lines, types.PayslipLineDTO{Type: "benefit_pre_tax", Name: "Benefits (pre-tax)", Amount: benefit.preTax})
		}
		if benefit.postTax > 0 {
			lines = append(lines, types.PayslipLineDTO{Type: "benefit_post_tax", Name: "Benefits", Amount: benefit.postTax})
		}
		if tax > 0 {
			lines = append(lines, types.PayslipLineDTO{Type: "tax", Name: "Income tax", Amount: tax})
		}
		if benefit.employer > 0 {
			lines = append(lines, types.PayslipLineDTO{Type: "employer_benefit", Name: "Employer benefit contribution", Amount: benefit.employer})
		}
		lines = append(lines, employerLines...)

		out = append(out, types.PayslipPreviewDTO{
			EmployeeID:   mapString(emp, "id"),
			EmployeeName: empName(emp),
			Base:         periodBase,
			Earnings:     earnings,
			Deductions:   deductions,
			Tax:          tax,
			Gross:        gross,
			Net:          net,
			TaxablePay:   taxablePay,
			Lines:        lines,

			UnpaidLeaveDays:      leave.deductedDays(),
			UnpaidLeaveDeduction: leave.deductedAmount(),
			LeaveDays:            leave.deductions,
			RefundedLeaveDays:    leave.refundedLeaveID,

			BenefitPreTax:   benefit.preTax,
			BenefitPostTax:  benefit.postTax,
			EmployerBenefit: benefit.employer,

			EmployerContributions: employerContributions,
		})
	}
	return out, skipped, nil
}

// componentLines are the payslip lines of an employee's earning or
// deduction components: a fixed amount scaled to the period, or a percentage
// of the earned base, each rounded to the currency's minor units (decimals).
func componentLines(components []map[string]any, lineType string, scale, earnedBase float64, decimals int) ([]types.PayslipLineDTO, error) {
	out := make([]types.PayslipLineDTO, 0, len(components))
	for _, c := range components {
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
	return out, nil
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

func splitSalaryComponents(components []map[string]any) (earnings, deductions, employer []map[string]any) {
	for _, c := range components {
		if !mapBool(c, "is_active") {
			continue
		}
		switch strings.ToLower(mapString(c, "component_type")) {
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
