package service

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// leavingPay is what a month and a day of an employee's last pay are worth. A
// day is 0 until the company says how many days a month's pay is divided by.
type leavingPay struct{ month, day float64 }

// leavingPayOf values a month of the employee's pay on their last day: the
// salary (or the hourly rate over the company's standard hours) and the earning
// components that count for leavers.
func leavingPayOf(emp map[string]any, components []map[string]any, assignments salaryAssignments, lastDay time.Time, settings hrsettings.Settings, decimals int) (leavingPay, error) {
	var pay leavingPay
	base, _ := mapFloatOK(emp, "salary")
	month := monthlySalary(base, mapString(emp, "salary_type"))
	if isHourly(emp) {
		rate, _ := mapFloatOK(emp, "hourly_rate")
		month = rate * settings.StandardDailyHours * settings.LeavingMonthDays
	}
	var counted []map[string]any
	for _, c := range components {
		if mapBool(c, "counts_for_leaving") && strings.EqualFold(mapString(c, "component_type"), "earning") {
			counted = append(counted, c)
		}
	}
	due := employeeComponents(emp, counted, assignments, payrollPeriod{start: lastDay, end: lastDay})
	lines, err := componentLines(due, "earning", 1, month, decimals)
	if err != nil {
		return pay, err
	}
	extra, _ := sumLines(lines, decimals)
	pay.month = month + extra
	if settings.LeavingMonthDays > 0 {
		pay.day = pay.month / settings.LeavingMonthDays
	}
	return pay, nil
}

// serviceYears is the length of service from the hire date through the last
// day: completed years, and the part of the next one by its days.
func serviceYears(start, lastDay time.Time, wholeOnly bool) float64 {
	after := lastDay.AddDate(0, 0, 1)
	if !after.After(start) {
		return 0
	}
	years := 0
	for !start.AddDate(years+1, 0, 0).After(after) {
		years++
	}
	if wholeOnly {
		return float64(years)
	}
	from, to := start.AddDate(years, 0, 0), start.AddDate(years+1, 0, 0)
	return float64(years) + after.Sub(from).Hours()/to.Sub(from).Hours()
}

// endOfService is the award for years of service under the company's steps, and
// how it was worked out. Each step counts for the years between it and the
// next one.
func endOfService(settings hrsettings.Leaving, years float64, pay leavingPay, resigned bool, decimals int) (float64, string) {
	if len(settings.ServiceTiers) == 0 || years <= 0 || years < settings.ServiceMinYears {
		return 0, ""
	}
	award := 0.0
	var how []string
	for i, tier := range settings.ServiceTiers {
		until := years
		if i+1 < len(settings.ServiceTiers) {
			until = math.Min(years, settings.ServiceTiers[i+1].FromYears)
		}
		part := until - tier.FromYears
		if part <= 0 {
			continue
		}
		unit := pay.day
		if tier.Unit == hrsettings.ServiceUnitMonths {
			unit = pay.month
		}
		award += part * tier.Amount * unit
		how = append(how, fmt.Sprintf("%s years at %s %s of pay", short(part), short(tier.Amount), tier.Unit))
	}
	if award <= 0 {
		return 0, ""
	}
	detail := strings.Join(how, ", ")
	if resigned && len(settings.ServiceResignedTiers) > 0 {
		percent := 100.0
		for _, step := range settings.ServiceResignedTiers {
			if years >= step.FromYears {
				percent = step.Percent
			}
		}
		award *= percent / 100
		detail += fmt.Sprintf("; %s%% of it after resigning", short(percent))
	}
	if limit := settings.ServiceMaxMonths * pay.month; settings.ServiceMaxMonths > 0 && award > limit {
		award = limit
		detail += fmt.Sprintf("; at most %s months of pay", short(settings.ServiceMaxMonths))
	}
	return money.Round(award, decimals), detail
}

// calculatedLines are the lines of a settlement that follow from the
// employee's record, their leave and the company's settings.
func calculatedLines(settings hrsettings.Settings, leave []plugincaps.LeavePayout, years float64, pay leavingPay, resigned bool, decimals int) []types.SettlementLine {
	var out []types.SettlementLine
	for _, l := range leave {
		amount := money.Round(l.Days*pay.day, decimals)
		if amount <= 0 {
			continue
		}
		out = append(out, types.SettlementLine{
			Type: types.SettlementLeave, Name: "Unused leave: " + l.LeaveTypeName,
			Detail: fmt.Sprintf("%s days at %.*f", short(l.Days), decimals, pay.day),
			Amount: amount, Taxable: settings.LeavingLeaveTaxable, LeaveTypeID: l.LeaveTypeID, LeaveYear: l.Year, Days: l.Days,
		})
	}
	if amount, detail := endOfService(settings.Leaving, years, pay, resigned, decimals); amount > 0 {
		out = append(out, types.SettlementLine{
			Type: types.SettlementEndOfService, Name: "End of service", Detail: detail, Amount: amount, Taxable: settings.ServiceTaxable,
		})
	}
	return out
}

// needsDayPay reports whether something is counted in days while the company
// has not said what a day is worth.
func needsDayPay(settings hrsettings.Settings, leave []plugincaps.LeavePayout, hourly bool) bool {
	if settings.LeavingMonthDays > 0 {
		return false
	}
	if len(leave) > 0 {
		return true
	}
	for _, tier := range settings.ServiceTiers {
		if tier.Unit == hrsettings.ServiceUnitDays || hourly {
			return true
		}
	}
	return false
}

func isSettlementDeduction(lineType string) bool {
	return lineType == types.SettlementEquipment || lineType == types.SettlementOtherDeduction
}

func settlementTotals(lines []types.SettlementLine, decimals int) (pay, deductions float64) {
	for _, l := range lines {
		if l.Deduction {
			deductions = money.Round(deductions+l.Amount, decimals)
			continue
		}
		pay = money.Round(pay+l.Amount, decimals)
	}
	return pay, deductions
}

// short is a number without needless zeros, to two decimals.
func short(n float64) string {
	return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64)
}
