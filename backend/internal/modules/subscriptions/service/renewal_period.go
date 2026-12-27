package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
)

// Renewal rules. A subscription bills in advance, one invoice per period:
//   - next_billing_date is the company-local calendar date the next period
//     starts; activation sets it to the activation day, resume moves a date
//     that passed while paused to the resume day (paused time is not billed);
//   - a period is due when next_billing_date <= today in the company's
//     timezone (companies.timezone, UTC when unset or unknown); missed periods
//     are caught up, at most maxRenewalPeriodsPerRun per subscription per run;
//   - periods advance by 1/3/12 months from the original billing day: month-end
//     stays month-end and an explicit day is clamped only in shorter months;
//   - a renewal invoice is due on its issue date; the subscription turns
//     overdue while any of its invoices is unpaid more than the company's
//     settings.subscription_grace_days (default 7) after its due date, is not
//     renewed while overdue, and returns to active once none is. A dunning rule
//     of the company's own is asked from the first day instead and says itself
//     how long the subscription stays active, pauses or ends.
const (
	maxRenewalPeriodsPerRun     = 24
	defaultGraceDays            = 7
	subscriptionStatusActive    = "active"
	subscriptionStatusOver      = "overdue"
	subscriptionStatusPaused    = "paused"
	subscriptionStatusCancelled = "cancelled"
)

func billingCycleMonths(cycle string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "monthly":
		return 1, true
	case "quarterly":
		return 3, true
	case "annually":
		return 12, true
	}
	return 0, false
}

func calendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// companyToday is the calendar date of now in the company timezone, as a UTC
// midnight (how the date columns are read and written).
func companyToday(now time.Time, timezone string) time.Time {
	return companyday.Date(now, companyday.LocationNamed(timezone))
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// advanceBillingDate returns the start of the period after the one starting on d.
func advanceBillingDate(d, anchor time.Time, cycle string) (time.Time, error) {
	months, ok := billingCycleMonths(cycle)
	if !ok {
		return time.Time{}, fmt.Errorf("unknown billing cycle %q", cycle)
	}
	d = calendarDay(d)
	target := time.Date(d.Year(), d.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := daysInMonth(target.Year(), target.Month())
	day := anchor.Day()
	if day > last || day == daysInMonth(anchor.Year(), anchor.Month()) {
		day = last
	}
	return time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, time.UTC), nil
}

func renewalAnchor(anchor, currentStart, currentEnd *time.Time, next time.Time) time.Time {
	if currentEnd != nil && !calendarDay(*currentEnd).AddDate(0, 0, 1).Equal(next) {
		return next
	}
	if anchor != nil {
		return calendarDay(*anchor)
	}
	if currentStart != nil {
		return calendarDay(*currentStart)
	}
	return next
}

// billingPeriod is one billed period, End inclusive.
type billingPeriod struct {
	Start time.Time
	End   time.Time
}

func (p billingPeriod) Label() string {
	return p.Start.Format(time.DateOnly) + " – " + p.End.Format(time.DateOnly)
}

// renewalPlan is what one run does to a locked subscription.
type renewalPlan struct {
	Status      string
	Periods     []billingPeriod
	NextBilling time.Time
}

// planRenewal decides a locked subscription's new status and the periods to
// invoice now. hasOverdueInvoice reports an unpaid invoice of the subscription
// past its grace period. A nil nextBilling starts billing today.
func planRenewal(status string, nextBilling *time.Time, anchor time.Time, cycle string, today time.Time, hasOverdueInvoice bool, limit int) (renewalPlan, error) {
	plan := renewalPlan{Status: status}
	if nextBilling != nil {
		plan.NextBilling = calendarDay(*nextBilling)
	}
	switch status {
	case subscriptionStatusOver:
		if hasOverdueInvoice {
			return plan, nil
		}
		plan.Status = subscriptionStatusActive
	case subscriptionStatusActive:
		if hasOverdueInvoice {
			plan.Status = subscriptionStatusOver
			return plan, nil
		}
	default:
		return plan, nil
	}
	if nextBilling == nil {
		plan.NextBilling = calendarDay(today)
	}
	today = calendarDay(today)
	for len(plan.Periods) < limit && !plan.NextBilling.After(today) {
		next, err := advanceBillingDate(plan.NextBilling, anchor, cycle)
		if err != nil {
			return renewalPlan{Status: status}, err
		}
		plan.Periods = append(plan.Periods, billingPeriod{Start: plan.NextBilling, End: next.AddDate(0, 0, -1)})
		plan.NextBilling = next
	}
	return plan, nil
}

// graceDays parses companies.settings.subscription_grace_days; blank or
// invalid values fall back to the default.
func graceDays(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return defaultGraceDays
	}
	return n
}

// overdueCutoff is the oldest due date still in grace. An invoice due on an
// earlier calendar day is overdue today.
func overdueCutoff(today time.Time, grace int) time.Time {
	return calendarDay(today).AddDate(0, 0, -grace)
}
