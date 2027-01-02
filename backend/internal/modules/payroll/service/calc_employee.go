package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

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
	paid       bool
	hasHourly  bool
	scale      float64
	capScale   float64
	base       float64
	lines    []types.PayslipLineDTO // what base is made of
	leave    leaveAdjustment
	overtime overtimeLines
	timeOff  timeOffPay
	// through is the last day of the salary; zero when it pays late hours only.
	through time.Time
	// hourlyRate is what every hour was paid at; nil for a salary, and when
	// the rate changed among them.
	hourlyRate *float64
}

// employeeSalary works out an employee's salary for the period. paid is false
// when they earn none, with the reason to report (blank for former staff and
// off-cycle runs, which nobody expects to pay them). Each day is paid at the
// pay of that day: somebody whose raise starts inside the period earns the old
// salary before it and the new one from it.
func employeeSalary(ctx context.Context, emp map[string]any, inputs payrollInputs, period payrollPeriod) (salaryPay, string) {
	var pay salaryPay
	if inputs.itemsOnly {
		return pay, ""
	}
	id := mapString(emp, "id")
	hourly, extra := workedByPay(emp, inputs.worked[id])
	owed := everHourly(emp) && (hourly.hours() > 0 || len(inputs.daysOff.pay[id]) > 0)
	owedAny := owed || extra.overtime()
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
	other, elsewhere := inputs.paidElsewhere[id]
	if elsewhere {
		if rest, ok := other.leaves(emp, period); ok {
			emp, elsewhere = rest, false
		}
	}
	fraction := period.employedFraction(emp)
	if fraction <= 0 && !owedAny {
		if paidStatus {
			return pay, "not employed during the pay period"
		}
		return pay, ""
	}
	if elsewhere && !owedAny {
		return pay, "paid in " + other.run
	}
	pay.scale = period.months() * fraction
	pay.capScale = pay.scale
	pay.leave.decimals = inputs.decimals
	var salaried []payPart
	if !elsewhere {
		if fraction > 0 {
			_, pay.through = period.employedWindow(emp)
		}
		for _, part := range period.payParts(emp) {
			if !isHourly(part.pay) {
				salaried = append(salaried, part)
			} else {
				pay.hasHourly = true
			}
		}
	} else {
		// Hours approved after their final pay: the other run already
		// paid the fixed components.
		pay.scale = 0
		pay.capScale = period.months()
	}
	if owed || (len(salaried) == 0 && !owedAny) {
		if reason := pay.addHours(emp, hourly, inputs, owed, len(salaried) > 0); reason != "" {
			return pay, reason
		}
	}
	if len(salaried) > 0 {
		if reason := pay.addSalary(ctx, emp, salaried, inputs, period); reason != "" {
			return pay, reason
		}
	} else {
		pay.leave = unpaidLeaveAdjustment(emp, 0, period, inputs)
	}
	pay.addSalariedOvertime(emp, extra, inputs)
	pay.base, pay.lines = baseLines(pay.lines, inputs.decimals)
	pay.paid = true
	return pay, ""
}

// addHours adds the approved hours and paid days off of hourly pay. The reason
// says why there is none.
func (pay *salaryPay) addHours(emp map[string]any, worked workedDays, inputs payrollInputs, owed, hasSalaried bool) string {
	d := inputs.decimals
	groups := hoursByRate(worked, func(day time.Time) float64 {
		rate, _ := mapFloatOK(payOn(emp, day), "hourly_rate")
		return rate
	})
	if len(groups) == 0 {
		days := inputs.daysOff.pay[mapString(emp, "id")]
		var hourlyDays int
		for _, off := range days {
			dayPay := payOn(emp, off.day)
			if !isHourly(dayPay) {
				continue
			}
			hourlyDays++
			rate, _ := mapFloatOK(dayPay, "hourly_rate")
			groups = append(groups, ratedHours{rate: rate})
		}
		if len(days) == 0 {
			if hasSalaried {
				return ""
			}
			// Pure hourly employee with no hours or days off in this period.
			rate, _ := mapFloatOK(emp, "hourly_rate")
			groups = []ratedHours{{rate: rate}}
		} else if hourlyDays == 0 && hasSalaried {
			return ""
		}
	}
	for _, g := range groups {
		if !(g.rate > 0) || math.IsInf(g.rate, 0) {
			return "hourly employee has no hourly rate"
		}
	}
	if !owed {
		return "hourly employee: no approved timesheet hours or paid days off in the pay period"
	}
	for _, g := range groups {
		normal := g.hours
		for _, x := range g.extra {
			line := overtimePay(x.kind, x.hours, g.rate, x.multiplier, d)
			pay.overtime = pay.overtime.plus(line, d)
			normal -= line.hours
		}
		pay.lines = append(pay.lines, types.PayslipLineDTO{
			Type: "base", Name: fmt.Sprintf("Base pay (%g h at %g)", math.Round(normal*100)/100, g.rate),
			Amount: money.Round(normal*g.rate, d), Taxable: true,
		})
	}
	if len(groups) == 1 {
		pay.hourlyRate = &groups[0].rate
	}
	pay.timeOff = payDaysOff(emp, inputs.daysOff.pay[mapString(emp, "id")], d)
	return ""
}

// addSalary adds the salary of the parts of the period paid one, less unpaid
// leave. The reason says why there is none.
func (pay *salaryPay) addSalary(ctx context.Context, emp map[string]any, parts []payPart, inputs payrollInputs, period payrollPeriod) string {
	months, d := period.months(), inputs.decimals
	base := 0.0
	for _, part := range parts {
		salary, ok := mapFloatOK(part.pay, "salary")
		if !ok || math.IsNaN(salary) || math.IsInf(salary, 0) {
			logging.InfraEvent(ctx, slog.LevelWarn, "payroll.employee_skipped_invalid_salary",
				slog.String("employee_id", mapString(emp, "id")),
				slog.String(logging.FieldFailureLocation, "hr.service_payroll.buildPayrollPreviews"),
				slog.String(logging.FieldFailureReason, "salary_not_numeric"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			)
			return "salary field is non-numeric"
		}
		if salary <= 0 {
			return "no salary set"
		}
		fraction := float64(part.days.days()) / float64(period.days())
		amount := money.Round(monthlySalary(salary, mapString(part.pay, "salary_type"))*(months*fraction), d)
		base = money.Round(base+amount, d)
		pay.lines = append(pay.lines, types.PayslipLineDTO{
			Type: "base", Name: "Base pay (" + rangeLabel(part.days) + ")", Amount: amount, Taxable: true,
		})
	}
	pay.leave = unpaidLeaveAdjustment(emp, base, period, inputs)
	return ""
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
	leave, overtime, timeOff := salary.leave, salary.overtime.amount(d), salary.timeOff
	// This period's unpaid leave reduces the salary it earns: rate-based
	// components follow the reduced base. Leave of earlier periods
	// deducted or refunded now changes this payslip's pay and tax.
	earnedBase := salary.base - leave.currentAmount
	if salary.paid {
		leave.takeBackPaidDays(inputs.daysOff.recover[id], earnedBase-leave.laterAmount()+timeOff.amount)
	}
	// Days off are pay like the hours beside them: percentages count them.
	ratedBase := earnedBase + timeOff.amount

	earningComps, deductionComps, employerComps := splitSalaryComponents(employeeComponents(emp, components, inputs.salaryAssignments, period))
	earningLines, err := componentLinesWithCap(earningComps, "earning", salary.scale, salary.capScale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	deductionLines, err := componentLinesWithCap(deductionComps, "deduction", salary.scale, salary.capScale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	employerLines, err := componentLinesWithCap(employerComps, "employer_contribution", salary.scale, salary.capScale, ratedBase, d)
	if err != nil {
		return nil, "", err
	}
	employerContributions, _ := sumLines(employerLines, d)
	earnings, taxableEarnings := sumLines(earningLines, d)
	earnings = money.Round(earnings+leave.refundAmount+overtime+timeOff.amount, d)
	taxableEarnings = money.Round(taxableEarnings+leave.refundAmount+overtime+timeOff.amount, d)
	// Deductions taken before tax (employee social insurance) reduce
	// taxable pay.
	componentDeductions, preTaxDeductions := sumLines(deductionLines, d)

	// Benefit contributions: pre-tax ones reduce taxable pay; both are
	// deductions from net pay. They are monthly: a payslip without the
	// month's salary carries none.
	var benefit benefitAmounts
	if salary.paid && inputs.paidElsewhere[id].run == "" {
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
		lines = append(lines, salary.lines...)
	}
	lines = append(lines, timeOff.lines...)
	lines = append(lines, leaveAdjustmentLines(leave)...)
	lines = append(lines, salary.overtime.payslipLines()...)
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
	var paidThrough *string
	if !salary.through.IsZero() {
		day := salary.through.Format(time.DateOnly)
		paidThrough = &day
	}
	if salary.paid {
		hourly := isHourly(emp) || salary.hasHourly
		paidHourly = &hourly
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
		HourlyRate:           salary.hourlyRate,
		SalaryPaidThrough:    paidThrough,
		PaidDays:             timeOff.days,
		TakenBackDays:        leave.takenBackIDs,

		BenefitPreTax:   benefit.preTax,
		BenefitPostTax:  benefit.postTax,
		EmployerBenefit: benefit.employer,

		EmployerContributions: employerContributions,

		CommissionPay:    items.commission,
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
	// Hired after their first pay of the year is hired again: that pay is part
	// of the year too.
	if hired, ok := mapDate(emp, "hire_date"); ok && hired.After(start) && !hired.After(end) && (prior.firstEnd.IsZero() || !hired.After(prior.firstEnd)) {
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
