package hrsettings

import (
	"fmt"
	"slices"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Keys of how extra hours, absence and lateness change pay. Each is off until
// the company turns it on. The ones that start on a day (…_from) leave what
// happened before it alone, so turning one on does not pay or dock the past.
const (
	KeyOvertimeWeeklyAfter       = "overtime_weekly_after_hours"
	KeyOvertimeRestDayMultiplier = "overtime_rest_day_multiplier"
	KeyOvertimeHolidayMultiplier = "overtime_holiday_multiplier"
	KeyOvertimeSalariedFrom      = "overtime_salaried_from"
	KeyOvertimeMonthHours        = "overtime_month_hours"
	KeyOvertimeTimesheetRule     = "overtime_timesheet_rule"
	KeyAbsenceDeductionFrom      = "absence_deduction_from"
	KeyLateDeductionFrom         = "late_deduction_from"
	KeyLateDeductionSteps        = "late_deduction_steps"
)

const (
	MaxWeeklyHours   = 168
	MaxMonthHours    = 744
	MaxLateSteps     = 10
	MaxLateMinutes   = 1440
	minWeeklyHours   = 1
	minMonthlyDivide = 1
)

// LateStep is what a late clock-in costs from Minutes late on: a percent of a
// day's pay.
type LateStep struct {
	FromMinutes float64 `json:"from_minutes"`
	DayPercent  float64 `json:"day_percent"`
}

// TimePay are the settings of extra hours, absence and lateness.
type TimePay struct {
	// OvertimeWeeklyAfter pays the hours of a week over it as overtime, and the
	// multipliers pay every hour worked on a weekly day off or a public holiday.
	// All need OvertimeEnabled; 0 is off.
	OvertimeWeeklyAfter       float64
	OvertimeRestDayMultiplier float64
	OvertimeHolidayMultiplier float64
	// OvertimeSalariedFrom is the first day salaried staff are paid overtime
	// for, on top of their salary; zero is off. An hour of it is a month's
	// salary over OvertimeMonthHours.
	OvertimeSalariedFrom time.Time
	OvertimeMonthHours   float64
	// OvertimeTimesheetRule takes the limit and the rate of the workflow rule
	// timesheets.overtime_policy, as decided when a timesheet was sent, over the
	// ones here.
	OvertimeTimesheetRule bool
	// AbsenceDeductionFrom is the first day a salaried employee marked absent
	// without approved leave is not paid; zero is off.
	AbsenceDeductionFrom time.Time
	// LateDeductionFrom is the first day a late clock-in costs a salaried
	// employee pay; zero is off. LateDeductionSteps say how much; none takes
	// the minutes missed.
	LateDeductionFrom  time.Time
	LateDeductionSteps []LateStep
}

// SalariedOvertime reports whether a salaried day is paid overtime.
func (t TimePay) SalariedOvertime(day time.Time) bool {
	return t.OvertimeMonthHours > 0 && startedBy(t.OvertimeSalariedFrom, day)
}

// DeductsAbsence reports whether an absence on day costs a salaried employee
// the day.
func (t TimePay) DeductsAbsence(day time.Time) bool { return startedBy(t.AbsenceDeductionFrom, day) }

// DeductsLate reports whether being late on day costs a salaried employee pay.
func (t TimePay) DeductsLate(day time.Time) bool { return startedBy(t.LateDeductionFrom, day) }

// Complete reports what is missing for the settings that are on to work.
func (t TimePay) Complete() error {
	if !t.OvertimeSalariedFrom.IsZero() && t.OvertimeMonthHours <= 0 {
		return apperr.Validation("say how many hours a month of salary is divided by, so that an hour of overtime has a price")
	}
	return nil
}

func startedBy(from, day time.Time) bool { return !from.IsZero() && !day.Before(from) }

func (t *TimePay) apply(key string, value any) {
	switch key {
	case KeyOvertimeWeeklyAfter:
		t.OvertimeWeeklyAfter, _ = floatValue(value)
	case KeyOvertimeRestDayMultiplier:
		t.OvertimeRestDayMultiplier, _ = floatValue(value)
	case KeyOvertimeHolidayMultiplier:
		t.OvertimeHolidayMultiplier, _ = floatValue(value)
	case KeyOvertimeSalariedFrom:
		t.OvertimeSalariedFrom, _ = dayValue(value)
	case KeyOvertimeMonthHours:
		t.OvertimeMonthHours, _ = floatValue(value)
	case KeyOvertimeTimesheetRule:
		t.OvertimeTimesheetRule = value.(bool)
	case KeyAbsenceDeductionFrom:
		t.AbsenceDeductionFrom, _ = dayValue(value)
	case KeyLateDeductionFrom:
		t.LateDeductionFrom, _ = dayValue(value)
	case KeyLateDeductionSteps:
		t.LateDeductionSteps, _ = decodeList[LateStep](value)
	}
}

func isTimePayKey(key string) bool {
	return slices.Contains([]string{
		KeyOvertimeWeeklyAfter, KeyOvertimeRestDayMultiplier, KeyOvertimeHolidayMultiplier, KeyOvertimeSalariedFrom, KeyOvertimeMonthHours,
		KeyOvertimeTimesheetRule, KeyAbsenceDeductionFrom, KeyLateDeductionFrom, KeyLateDeductionSteps,
	}, key)
}

func validateTimePay(key string, value any) error {
	switch key {
	case KeyOvertimeWeeklyAfter:
		return zeroOrInRange("the hours a week before overtime", value, minWeeklyHours, MaxWeeklyHours)
	case KeyOvertimeRestDayMultiplier:
		return zeroOrInRange("the rate for work on a weekly day off", value, MinOvertimeRate, MaxOvertimeRate)
	case KeyOvertimeHolidayMultiplier:
		return zeroOrInRange("the rate for work on a public holiday", value, MinOvertimeRate, MaxOvertimeRate)
	case KeyOvertimeMonthHours:
		return zeroOrInRange("the hours in a month of salary", value, minMonthlyDivide, MaxMonthHours)
	case KeyOvertimeTimesheetRule:
		if _, ok := value.(bool); !ok {
			return apperr.Validation(key + " must be true or false")
		}
	case KeyOvertimeSalariedFrom, KeyAbsenceDeductionFrom, KeyLateDeductionFrom:
		if _, ok := dayValue(value); !ok {
			return apperr.Validation("the day it starts is a date (YYYY-MM-DD), or blank for off")
		}
	case KeyLateDeductionSteps:
		return validateLateSteps(value)
	}
	return nil
}

func validateLateSteps(value any) error {
	steps, ok := decodeList[LateStep](value)
	if !ok || len(steps) > MaxLateSteps {
		return apperr.Validation(fmt.Sprintf("the steps for being late are a list of up to %d", MaxLateSteps))
	}
	for i, s := range steps {
		if s.FromMinutes < 0 || s.FromMinutes > MaxLateMinutes || (i > 0 && s.FromMinutes <= steps[i-1].FromMinutes) {
			return apperr.Validation("each step for being late starts at more minutes than the one before it")
		}
		if s.DayPercent < 0 || s.DayPercent > 100 {
			return apperr.Validation("being late costs between 0 and 100% of a day's pay")
		}
	}
	return nil
}

func zeroOrInRange(what string, value any, low, high float64) error {
	if n, ok := floatValue(value); ok && n == 0 {
		return nil
	}
	return floatInRange(what+" (0 is off)", value, low, high)
}

// dayValue reads a day; blank is the zero time.
func dayValue(value any) (time.Time, bool) {
	text, ok := value.(string)
	if !ok {
		return time.Time{}, false
	}
	if text = strings.TrimSpace(text); text == "" {
		return time.Time{}, true
	}
	day, err := time.Parse(time.DateOnly, text)
	return day, err == nil
}
