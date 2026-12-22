package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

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
	for _, emp := range employees {
		slip, reason, err := employeePayslip(ctx, emp, components, inputs, period)
		if err != nil {
			return nil, nil, err
		}
		if slip != nil {
			out = append(out, *slip)
			continue
		}
		if reason != "" {
			skipped = append(skipped, types.SkippedEmployeeDTO{
				EmployeeID: mapString(emp, "id"), EmployeeName: payrollEmployeeName(emp), Reason: reason,
			})
		}
	}
	return out, skipped, nil
}

// salaryPay is what an employee earns in the period before components and
// pay items: salary or hours, days off, less unpaid leave. scale is the number of
// salary months it covers.
type salaryPay struct {
	paid     bool
	scale    float64
	base     float64
	leave    leaveAdjustment
	overtime overtimeLine
	timeOff  timeOffPay
}

// employeeSalary works out an employee's salary for the period. paid is false
// when they earn none, with the reason to report (blank for former staff and
// off-cycle runs, which nobody expects to pay them).
func employeeSalary(ctx context.Context, emp map[string]any, inputs payrollInputs, period payrollPeriod) (salaryPay, string) {
	var pay salaryPay
	if inputs.itemsOnly {
		return pay, ""
	}
	id := mapString(emp, "id")
	hourly := isHourly(emp)
	hours, off := inputs.approvedHours[id], inputs.daysOff.pay[id]
	owed := hourly && (hours > 0 || len(off) > 0)
	status := strings.ToLower(strings.TrimSpace(mapString(emp, "employment_status")))
	_, paidStatus := paidEmploymentStatuses[status]
	_, hasTermination := mapDate(emp, "termination_date")
	if !paidStatus && !hasTermination {
		// Former staff earn nothing; an unrecognised status is reported
		// rather than silently dropped.
		if _, gone := unpaidEmploymentStatuses[status]; !gone {
			return pay, "employment status " + status + " is not paid"
		}
		return pay, ""
	}
	fraction := period.employedFraction(emp)
	if fraction <= 0 && !owed {
		if paidStatus {
			return pay, "not employed during the pay period"
		}
		return pay, ""
	}
	other := inputs.paidElsewhere[id]
	if other != "" && !owed {
		return pay, "paid in " + other
	}
	d := inputs.decimals
	months := period.months()
	pay.scale = months * fraction
	if hourly {
		rate, valid := mapFloatOK(emp, "hourly_rate")
		if !valid || !(rate > 0) || math.IsInf(rate, 0) {
			return pay, "hourly employee has no hourly rate"
		}
		if !owed {
			return pay, "hourly employee: no approved timesheet hours or paid days off in the pay period"
		}
		pay.timeOff = payDaysOff(id, off, rate, d)
		pay.leave.decimals = d
		pay.overtime = overtimePay(inputs.overtimeHours[id], rate, inputs.settings.OvertimeMultiplier, d)
		pay.base = money.Round((hours-pay.overtime.hours)*rate, d)
		if other != "" {
			// Hours approved after their final pay: the other run already
			// paid the fixed components.
			pay.scale = 0
		}
		pay.paid = true
		return pay, ""
	}
	base, salaryOK := mapFloatOK(emp, "salary")
	if !salaryOK || math.IsNaN(base) || math.IsInf(base, 0) {
		logging.InfraEvent(ctx, slog.LevelWarn, "payroll.employee_skipped_invalid_salary",
			slog.String("employee_id", id),
			slog.String("raw_salary", fmt.Sprintf("%v", emp["salary"])),
			slog.String(logging.FieldFailureLocation, "hr.service_payroll.buildPayrollPreviews"),
			slog.String(logging.FieldFailureReason, "salary_not_numeric"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
		return pay, "salary field is non-numeric"
	}
	if base <= 0 {
		return pay, "no salary set"
	}
	monthly := monthlySalary(base, mapString(emp, "salary_type"))
	pay.base = money.Round(monthly*pay.scale, d)
	pay.leave = unpaidLeaveAdjustment(emp, monthly*months, pay.base, period, inputs)
	pay.paid = true
	return pay, ""
}

// employeePayslip calculates one employee's payslip: their salary with its
// components, benefits and leave, then the pay items due. Someone who earns
// no salary in the period is still paid their items. nil with a reason leaves
// them out of the run.
func employeePayslip(ctx context.Context, emp map[string]any, components []map[string]any, inputs payrollInputs, period payrollPeriod) (*types.PayslipPreviewDTO, string, error) {
	id := mapString(emp, "id")
	d := inputs.decimals
	due := inputs.payItems[id]
	salary, reason := employeeSalary(ctx, emp, inputs, period)
	if !salary.paid {
		if !hasEarningItem(due) {
			if reason == "" && inputs.itemsOnly && len(due) > 0 {
				reason = "only deductions are waiting; they come off the next pay"
			}
			return nil, reason, nil
		}
		salary, components = salaryPay{}, nil
	}
	leave, overtime, timeOff := salary.leave, salary.overtime, salary.timeOff
	// This period's unpaid leave reduces the salary it earns: rate-based
	// components follow the reduced base. Leave of earlier periods
	// deducted or refunded now changes this payslip's pay and tax.
	earnedBase := salary.base - leave.currentAmount
	if salary.paid {
		leave.takeBackPaidDays(inputs.daysOff.recover[id], earnedBase-leave.lateAmount+timeOff.amount)
	}
	// Days off are pay like the hours beside them: percentages count them.
	ratedBase := earnedBase + timeOff.amount

	earningComps, deductionComps, employerComps := splitSalaryComponents(employeeComponents(emp, components, inputs.salaryAssignments, period))
	earningLines, err := componentLines(earningComps, "earning", salary.scale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	deductionLines, err := componentLines(deductionComps, "deduction", salary.scale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	employerLines, err := componentLines(employerComps, "employer_contribution", salary.scale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	employerContributions, _ := sumLines(employerLines, d)
	earnings, taxableEarnings := sumLines(earningLines, d)
	earnings = money.Round(earnings+leave.refundAmount+overtime.amount+timeOff.amount, d)
	taxableEarnings = money.Round(taxableEarnings+leave.refundAmount+overtime.amount+timeOff.amount, d)
	// Deductions taken before tax (employee social insurance) reduce
	// taxable pay.
	componentDeductions, preTaxDeductions := sumLines(deductionLines, d)

	// Benefit contributions: pre-tax ones reduce taxable pay; both are
	// deductions from net pay. They are monthly: a payslip without the
	// month's salary carries none.
	var benefit benefitAmounts
	if salary.paid && inputs.paidElsewhere[id] == "" {
		benefit = benefitsFor(emp, inputs.benefits[id], period, d)
	}
	items := earningItems(due, d)
	deductions := money.Round(componentDeductions+benefit.preTax+benefit.postTax, d)
	gross := money.Round(earnedBase-leave.laterAmount()+earnings+items.earnings, d)
	regular := money.Round(math.Max(0, earnedBase-leave.laterAmount()+taxableEarnings-benefit.preTax-preTaxDeductions), d)

	taxes := newYearTax(emp, inputs, period, salary.paid)
	tax := taxes.due(regular, items.taxable, d)
	net := money.Round(gross-deductions-tax, d)
	// An employee whose deductions and tax exceed their pay is not paid a
	// negative amount: they are left out and reported.
	if net < 0 {
		return nil, "computed net pay is negative", nil
	}
	// Deducted pay items come last, out of the pay that is left. One taken
	// before tax lowers the tax too.
	items.takeDeductions(due, net, d)
	deductions = money.Round(deductions+items.deductions, d)
	taxablePay := money.Round(math.Max(0, regular+items.taxable), d)
	tax = min(tax, taxes.due(regular, taxablePay-regular, d))
	net = money.Round(gross-deductions-tax, d)

	var lines []types.PayslipLineDTO
	if salary.paid && (salary.base > 0 || len(timeOff.lines) == 0) {
		lines = append(lines, types.PayslipLineDTO{Type: "base", Name: "Base pay", Amount: salary.base, Taxable: true})
	}
	lines = append(lines, timeOff.lines...)
	lines = append(lines, leaveAdjustmentLines(leave)...)
	if overtime.amount > 0 {
		lines = append(lines, types.PayslipLineDTO{Type: "earning", Name: overtime.name(), Amount: overtime.amount, Taxable: true})
	}
	lines = append(lines, earningLines...)
	lines = append(lines, items.earningLines...)
	lines = append(lines, deductionLines...)
	lines = append(lines, items.deductionLines...)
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

	var paidHourly *bool
	var hourlyRate *float64
	if salary.paid {
		hourly := isHourly(emp)
		paidHourly = &hourly
		if rate, ok := mapFloatOK(emp, "hourly_rate"); ok && hourly {
			hourlyRate = &rate
		}
	}
	return &types.PayslipPreviewDTO{
		EmployeeID:   id,
		EmployeeName: payrollEmployeeName(emp),
		Base:         salary.base,
		Earnings:     money.Round(earnings+items.earnings, d),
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
		Hourly:               paidHourly,
		HourlyRate:           hourlyRate,
		PaidDays:             timeOff.days,
		TakenBackDays:        leave.takenBackIDs,

		BenefitPreTax:   benefit.preTax,
		BenefitPostTax:  benefit.postTax,
		EmployerBenefit: benefit.employer,

		EmployerContributions: employerContributions,

		OneOffTaxable:    money.Round(taxablePay-regular, d),
		CostRecovered:    items.costRecovered,
		AdvanceRecovered: items.advanceRecovered,
		PayItems:         items.takes,
		Carried:          items.carried,
	}, "", nil
}

// yearTax is an employee's income tax for the tax year up to a payslip.
//
// Cumulative year to date: the brackets are annual, so the tax due on the
// year's regular pay so far is the tax on it annualized over the part of the
// year this system paid the employee (from their first payslip of the year,
// or this period when it is the first, or their later hire date, to the
// period end or their termination date), times that share of the year; a
// payslip withholds what earlier ones did not. Months nobody paid them here
// are not assumed unpaid: that would spread this pay over them and
// under-withhold. Over-withholding is not refunded mid-year.
//
// Pay items are paid once, so they are not annualized: they add the tax their
// amount adds on top of the annualized regular pay.
type yearTax struct {
	prior    yearToDate
	share    float64
	brackets []TaxBracket
}

// newYearTax reads the tax year of an employee. salaried is a payslip with
// regular pay, which extends the paid part of the year to this period; one
// with pay items only leaves it as it was.
func newYearTax(emp map[string]any, inputs payrollInputs, period payrollPeriod, salaried bool) yearTax {
	prior := inputs.ytd[mapString(emp, "id")]
	t := yearTax{prior: prior, brackets: inputs.taxBrackets}
	start, end := period.start, period.end
	if !salaried {
		start, end = prior.from, prior.to
		if start.IsZero() {
			return t
		}
	}
	if !prior.from.IsZero() && prior.from.Before(start) {
		start = prior.from
	}
	if prior.to.After(end) {
		end = prior.to
	}
	if hired, ok := mapDate(emp, "hire_date"); ok && hired.After(start) && !hired.After(end) {
		start = hired
	}
	if left, ok := mapDate(emp, "termination_date"); ok && left.Before(end) && !left.Before(start) {
		end = left
	}
	t.share = yearMonths(start, end) / 12
	return t
}

// due is the tax to withhold from a payslip with the given regular taxable
// pay and one-off taxable pay.
func (t yearTax) due(regular, oneOff float64, decimals int) float64 {
	yearRegular := t.prior.taxable - t.prior.oneOff + regular
	yearOneOff := t.prior.oneOff + oneOff
	annual := 0.0
	if t.share > 0 {
		annual = yearRegular / t.share
	}
	onRegular := computeBracketTax(annual, t.brackets)
	total := onRegular * t.share
	if yearOneOff != 0 {
		total += computeBracketTax(annual+yearOneOff, t.brackets) - onRegular
	}
	return money.Round(math.Max(0, total-t.prior.tax), decimals)
}
