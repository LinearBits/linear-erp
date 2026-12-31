package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
)

// hourKind is how an approved hour is paid. An hour is one kind only: work on
// a public holiday, else on a weekly day off, else over the day's limit or the
// week's, else a normal hour.
type hourKind int

const (
	normalHours hourKind = iota
	overtimeHours
	restDayHours
	holidayHours
)

var hourKindNames = map[hourKind]string{overtimeHours: "Overtime", restDayHours: "Work on a day off", holidayHours: "Work on a public holiday"}

// workedHours are hours of one day paid alike. multiplier is times the rate; a
// normal hour is 1.
type workedHours struct {
	day        time.Time
	hours      float64
	kind       hourKind
	multiplier float64
}

// workedDays are an employee's worked hours, by day.
type workedDays []workedHours

func (w workedDays) hours() float64 {
	total := 0.0
	for _, h := range w {
		total += h.hours
	}
	return total
}

// overtime reports whether any of the hours is more than a normal one.
func (w workedDays) overtime() bool {
	return slices.ContainsFunc(w, func(h workedHours) bool { return h.kind != normalHours && h.hours > 0 })
}

// workedByPay splits worked hours into the days paid by the hour and the ones
// a salary pays.
func workedByPay(emp map[string]any, worked []workedHours) (hourly, salaried workedDays) {
	for _, w := range worked {
		if isHourly(payOn(emp, w.day)) {
			hourly = append(hourly, w)
			continue
		}
		salaried = append(salaried, w)
	}
	return hourly, salaried
}

// overtimeRules say which hours of a company are more than normal ones.
type overtimeRules struct {
	settings hrsettings.Settings
	calendar workCalendar
}

// overtimeLimit is where overtime starts in a day and in a week, and its rate.
// A nil limit is none. days are the days of a timesheet with a limit of their
// own, by date.
type overtimeLimit struct {
	daily, weekly *float64
	multiplier    float64
	days          map[string]overtimeLimit
}

// limitOf is the overtime limit of a timesheet's hours: the company's settings,
// or, when the company says so, what the workflow rule
// timesheets.overtime_policy decided as the timesheet was sent, for all of it
// or day by day. The rule names one number of hours: up to 24 it is a day's
// limit, above that a week's.
func (r overtimeRules) limitOf(sheet map[string]any) overtimeLimit {
	s := r.settings
	limit := overtimeLimit{daily: &s.OvertimeAfterHours, multiplier: s.OvertimeMultiplier}
	if s.OvertimeWeeklyAfter > 0 {
		limit.weekly = &s.OvertimeWeeklyAfter
	}
	if !s.OvertimeTimesheetRule {
		return limit
	}
	payload, _ := conv.JSONObject(sheet["raw_payload"])
	decided, ok := payload["overtime_policy"].(map[string]any)
	if !ok {
		return limit
	}
	limit = decidedLimit(decided, limit)
	days, _ := decided["days"].(map[string]any)
	limit.days = make(map[string]overtimeLimit, len(days))
	for day, raw := range days {
		of, _ := raw.(map[string]any)
		limit.days[day] = decidedLimit(of, limit)
	}
	return limit
}

// decidedLimit is the limit a rule decided. Hours without a rate are paid at
// the settings' one, a rate without hours counts from the first hour, and a
// rule that names neither leaves the settings.
func decidedLimit(decided map[string]any, settings overtimeLimit) overtimeLimit {
	rawAfter, hasAfter := decided["overtime_threshold_hours"]
	after, validAfter := conv.AsFloat64(rawAfter)
	if hasAfter && rawAfter != nil && (!validAfter || after < 0) {
		return settings
	}
	multiplier := conv.ToFloat64(decided["overtime_multiplier"])
	if multiplier <= 0 {
		if !hasAfter || rawAfter == nil {
			return settings
		}
		multiplier = settings.multiplier
	}
	if after > 24 {
		return overtimeLimit{weekly: &after, multiplier: multiplier}
	}
	return overtimeLimit{daily: &after, multiplier: multiplier}
}

// split divides the hours of a day into kinds. week is how many normal hours
// the employee already worked in the week; the day's are added to it.
func (r overtimeRules) split(day time.Time, hours float64, limit overtimeLimit, week *float64) []workedHours {
	s := r.settings
	if own, ok := limit.days[day.Format(time.DateOnly)]; ok {
		limit = own
	}
	if s.OvertimeEnabled {
		if s.OvertimeHolidayMultiplier > 0 && r.calendar.Holidays[day] {
			return []workedHours{{day: day, hours: hours, kind: holidayHours, multiplier: s.OvertimeHolidayMultiplier}}
		}
		if s.OvertimeRestDayMultiplier > 0 && r.calendar.Weekend[day.Weekday()] {
			return []workedHours{{day: day, hours: hours, kind: restDayHours, multiplier: s.OvertimeRestDayMultiplier}}
		}
	}
	normal := hours
	if s.OvertimeEnabled {
		if limit.daily != nil {
			normal = math.Min(normal, math.Max(0, *limit.daily))
		}
		if limit.weekly != nil {
			normal = math.Min(normal, math.Max(0, *limit.weekly-*week))
		}
		*week += normal
	}
	out := []workedHours{{day: day, hours: normal, multiplier: 1}}
	if over := hours - normal; over > 0 {
		out = append(out, workedHours{day: day, hours: over, kind: overtimeHours, multiplier: limit.multiplier})
	}
	return out
}

// daySheet is one employee's hours of one day.
type daySheet struct {
	hours float64
	limit overtimeLimit
}

// classify divides an employee's unpaid days into kinds, week by week. paid are
// the days of the same weeks earlier runs paid: they fill the week first.
func (r overtimeRules) classify(unpaid, paid map[time.Time]daySheet) []workedHours {
	weeks := map[time.Time]*float64{}
	week := func(day time.Time) *float64 {
		start := r.calendar.WeekStart(day)
		if weeks[start] == nil {
			weeks[start] = new(float64)
		}
		return weeks[start]
	}
	if r.settings.OvertimeEnabled {
		for _, day := range sortedDays(paid) {
			r.split(day, paid[day].hours, paid[day].limit, week(day))
		}
	}
	var out []workedHours
	for _, day := range sortedDays(unpaid) {
		out = append(out, r.split(day, unpaid[day].hours, unpaid[day].limit, week(day))...)
	}
	return out
}

// needsCalendar reports whether the kind of an hour depends on the day.
func (r overtimeRules) needsCalendar() bool {
	s := r.settings
	return s.OvertimeEnabled && (s.OvertimeHolidayMultiplier > 0 || s.OvertimeRestDayMultiplier > 0 || s.OvertimeWeeklyAfter > 0 || s.OvertimeTimesheetRule)
}

// overtimeLine is a kind of extra hours of a payslip, paid at multiplier times
// the rate. For hourly staff base pay then covers only the other hours; for
// salaried staff the salary covers all of them and this comes on top.
type overtimeLine struct {
	kind                      hourKind
	hours, multiplier, amount float64
}

func overtimePay(kind hourKind, hours, rate, multiplier float64, decimals int) overtimeLine {
	hours = math.Round(hours*100) / 100
	if hours <= 0 || rate <= 0 || multiplier <= 0 {
		return overtimeLine{}
	}
	return overtimeLine{kind: kind, hours: hours, multiplier: multiplier, amount: money.Round(hours*rate*multiplier, decimals)}
}

func (o overtimeLine) name() string {
	return fmt.Sprintf("%s (%g h at %g×)", hourKindNames[o.kind], o.hours, o.multiplier)
}

// overtimeLines are a payslip's extra hours, one line per kind and rate.
type overtimeLines []overtimeLine

func (lines overtimeLines) plus(line overtimeLine, decimals int) overtimeLines {
	if line.amount <= 0 {
		return lines
	}
	for i, l := range lines {
		if l.kind == line.kind && l.multiplier == line.multiplier {
			lines[i].hours = math.Round((l.hours+line.hours)*100) / 100
			lines[i].amount = money.Round(l.amount+line.amount, decimals)
			return lines
		}
	}
	return append(lines, line)
}

func (lines overtimeLines) amount(decimals int) float64 {
	total := 0.0
	for _, l := range lines {
		total += l.amount
	}
	return money.Round(total, decimals)
}

func (lines overtimeLines) payslipLines() []types.PayslipLineDTO {
	out := make([]types.PayslipLineDTO, 0, len(lines))
	for _, l := range lines {
		out = append(out, types.PayslipLineDTO{Type: "earning", Name: l.name(), Amount: l.amount, Taxable: true})
	}
	return out
}

// ratedHours are approved hours paid at one rate: hours is all of them, extra
// the ones paid at a multiple of it.
type ratedHours struct {
	rate, hours float64
	extra       []workedHours
}

// hoursByRate groups worked hours by the rate of their day, in order.
func hoursByRate(worked workedDays, rateOn func(day time.Time) float64) []ratedHours {
	var out []ratedHours
	for _, w := range worked {
		rate := rateOn(w.day)
		if n := len(out); n == 0 || out[n-1].rate != rate {
			out = append(out, ratedHours{rate: rate})
		}
		last := &out[len(out)-1]
		last.hours += w.hours
		if w.kind == normalHours {
			continue
		}
		merged := false
		for i, x := range last.extra {
			if x.kind == w.kind && x.multiplier == w.multiplier {
				last.extra[i].hours += w.hours
				merged = true
				break
			}
		}
		if !merged {
			last.extra = append(last.extra, w)
		}
	}
	return out
}

// overtimeEligible reports whether an employee is paid extra hours at all.
func overtimeEligible(emp map[string]any) bool { return mapString(emp, "overtime_pay") != "none" }

// salariedHourRate is what an hour of a salary is worth on a day: a month of it
// over the company's hours in a month.
func salariedHourRate(emp map[string]any, day time.Time, settings hrsettings.Settings) float64 {
	pay := payOn(emp, day)
	salary, ok := mapFloatOK(pay, "salary")
	if !ok || isHourly(pay) || settings.OvertimeMonthHours <= 0 {
		return 0
	}
	return monthlySalary(salary, mapString(pay, "salary_type")) / settings.OvertimeMonthHours
}

// addSalariedOvertime adds what salaried staff are paid for extra hours, on top
// of the salary.
func (pay *salaryPay) addSalariedOvertime(emp map[string]any, worked workedDays, inputs payrollInputs) {
	groups := hoursByRate(worked, func(day time.Time) float64 { return salariedHourRate(emp, day, inputs.settings) })
	for _, g := range groups {
		for _, x := range g.extra {
			pay.overtime = pay.overtime.plus(overtimePay(x.kind, x.hours, g.rate, x.multiplier, inputs.decimals), inputs.decimals)
		}
	}
}

// overtimeCalendar is the calendar the hours are divided by: the run's own, or
// one that starts early enough for hours approved long after their day.
func (s *Service) overtimeCalendar(ctx context.Context, tenantID, companyID string, have workCalendar, haveFrom time.Time) func(from, to time.Time) (workCalendar, error) {
	return func(from, to time.Time) (workCalendar, error) {
		if !from.Before(haveFrom) {
			return have, nil
		}
		return s.companyCalendar(ctx, tenantID, companyID, from, to)
	}
}
