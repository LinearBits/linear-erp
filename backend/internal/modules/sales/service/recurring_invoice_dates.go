package service

import (
	"math"
	"time"
)

const (
	recurringWeekly    = "weekly"
	recurringMonthly   = "monthly"
	recurringQuarterly = "quarterly"
	recurringYearly    = "yearly"
)

// recurringMonths is how many months apart a schedule's invoices are; weekly
// ones are counted in days.
var recurringMonths = map[string]int{recurringWeekly: 0, recurringMonthly: 1, recurringQuarterly: 3, recurringYearly: 12}

func isRecurringFrequency(frequency string) bool {
	_, ok := recurringMonths[frequency]
	return ok
}

// recurringAnchor is the day of the month a schedule that starts on day runs
// on: 31 for the last day of a month, 0 for a weekly one, which has none.
func recurringAnchor(day time.Time, frequency string) int {
	if frequency == recurringWeekly {
		return 0
	}
	if day.Day() == daysInMonth(day.Year(), day.Month()) {
		return 31
	}
	return day.Day()
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// nextRecurringDay is the date after day on a schedule anchored on the anchor
// day of the month, which a shorter month clamps to its last.
func nextRecurringDay(day time.Time, frequency string, anchor int) time.Time {
	months := recurringMonths[frequency]
	if months == 0 {
		return day.AddDate(0, 0, 7)
	}
	if anchor < 1 {
		anchor = recurringAnchor(day, frequency)
	}
	target := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return time.Date(target.Year(), target.Month(), min(anchor, daysInMonth(target.Year(), target.Month())), 0, 0, 0, 0, time.UTC)
}

// recurringDayFrom is the schedule's first date on or after from.
func recurringDayFrom(day, from time.Time, frequency string, anchor int) time.Time {
	for day.Before(from) {
		day = nextRecurringDay(day, frequency, anchor)
	}
	return day
}

// recurringSteps is how many of a schedule's steps lie between two days, to the
// nearest one and never fewer than one.
func recurringSteps(from, to time.Time, frequency string) int {
	days := 7.0
	if months := recurringMonths[frequency]; months > 0 {
		days = float64(months) * 365.25 / 12
	}
	return max(1, int(math.Round(to.Sub(from).Hours()/24/days)))
}

// afterRecurringSteps is day moved on by whole steps of a schedule; a shorter
// month clamps it to its last day.
func afterRecurringSteps(day time.Time, frequency string, steps int) time.Time {
	months := recurringMonths[frequency] * steps
	if months == 0 {
		return day.AddDate(0, 0, 7*steps)
	}
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(day.Day(), daysInMonth(first.Year(), first.Month()))-1)
}
