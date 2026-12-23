// Package schedules sends a company's reports by email at the times it chose.
//
// A schedule runs with the access of the person who saved it last. Each run
// asks again whether that person may read the report, makes it the way the
// report page would for them, and queues one email per recipient under a key
// that names the run, so a run that is repeated sends nothing twice.
package schedules

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
)

// How often a schedule goes.
const (
	daily   = "daily"
	weekly  = "weekly"
	monthly = "monthly"
)

// The days a report covers, counted from the company's day at the run.
const (
	today     = "today"
	yesterday = "yesterday"
	last7Days = "last_7_days"
	thisMonth = "this_month"
	lastMonth = "last_month"
	thisYear  = "this_year"
)

var periods = []string{today, yesterday, last7Days, thisMonth, lastMonth, thisYear}

const (
	maxName       = 80
	maxRecipients = 10
	maxSchedules  = 50
)

// Schedule is one report and when it goes to whom.
type Schedule struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Report    string `json:"report"`
	Period    string `json:"period"`
	Frequency string `json:"frequency"`
	// Weekday is 0 (Sunday) to 6, for a weekly schedule.
	Weekday *int `json:"weekday,omitempty"`
	// MonthDay is 1 to 31, for a monthly one; a shorter month sends on its
	// last day.
	MonthDay *int `json:"month_day,omitempty"`
	// Time is the time of day (HH:MM) in TimeZone.
	Time       string   `json:"time"`
	TimeZone   string   `json:"time_zone"`
	Recipients []string `json:"recipients"`
	Active     bool     `json:"active"`
}

// check tidies the schedule and refuses one that could not run.
func (s Schedule) check() (Schedule, error) {
	kind, ok := reportOf(s.Report)
	if !ok {
		return s, apperr.Validation("Choose a report.")
	}
	s.Name = mailqueue.SingleLine(s.Name)
	if s.Name == "" {
		s.Name = kind.title()
	}
	if len([]rune(s.Name)) > maxName {
		return s, apperr.Validation(fmt.Sprintf("Keep the name under %d characters.", maxName))
	}
	if !slices.Contains(periods, s.Period) {
		return s, apperr.Validation("Choose the days the report covers.")
	}
	switch s.Frequency {
	case daily:
		s.Weekday, s.MonthDay = nil, nil
	case weekly:
		if s.Weekday == nil || *s.Weekday < 0 || *s.Weekday > 6 {
			return s, apperr.Validation("Choose the day of the week.")
		}
		s.MonthDay = nil
	case monthly:
		if s.MonthDay == nil || *s.MonthDay < 1 || *s.MonthDay > 31 {
			return s, apperr.Validation("Choose the day of the month.")
		}
		s.Weekday = nil
	default:
		return s, apperr.Validation("Choose how often the report goes.")
	}
	s.Time = strings.TrimSpace(s.Time)
	if at, err := time.Parse("15:04", s.Time); err != nil || at.Format("15:04") != s.Time {
		return s, apperr.Validation("Choose the time of day.")
	}
	s.TimeZone = strings.TrimSpace(s.TimeZone)
	if zone, err := time.LoadLocation(s.TimeZone); err != nil || s.TimeZone == "" || zone == time.Local {
		return s, apperr.Validation("Choose a time zone from the list.")
	}
	recipients := make([]string, 0, len(s.Recipients))
	seen := map[string]bool{}
	for _, typed := range s.Recipients {
		if strings.TrimSpace(typed) == "" {
			continue
		}
		address := mailqueue.ValidAddress(typed)
		if address == "" {
			return s, apperr.Validation(fmt.Sprintf("%q is not an email address.", strings.TrimSpace(typed)))
		}
		if key := strings.ToLower(address); !seen[key] {
			seen[key] = true
			recipients = append(recipients, address)
		}
	}
	if len(recipients) == 0 {
		return s, apperr.Validation("Add at least one email address.")
	}
	if len(recipients) > maxRecipients {
		return s, apperr.Validation(fmt.Sprintf("Send a report to at most %d addresses.", maxRecipients))
	}
	s.Recipients = recipients
	return s, nil
}

// searchDays is longer than any gap between two runs.
const searchDays = 63

// next is the first time the schedule goes after t.
func (s Schedule) next(t time.Time) time.Time {
	return s.search(t, 1, func(at time.Time) bool { return at.After(t) })
}

// latest is the last time the schedule was due at or before t.
func (s Schedule) latest(t time.Time) time.Time {
	return s.search(t, -1, func(at time.Time) bool { return !at.After(t) })
}

func (s Schedule) search(t time.Time, step int, fits func(time.Time) bool) time.Time {
	loc := companyday.LocationNamed(s.TimeZone)
	clock, err := time.Parse("15:04", s.Time)
	if err != nil {
		return time.Time{}
	}
	y, m, d := t.In(loc).Date()
	for i := range searchDays {
		at := time.Date(y, m, d+i*step, clock.Hour(), clock.Minute(), 0, 0, loc)
		if s.falls(time.Date(y, m, d+i*step, 0, 0, 0, 0, time.UTC)) && fits(at) {
			return at.UTC()
		}
	}
	return time.Time{}
}

// falls reports whether the schedule goes on a calendar day.
func (s Schedule) falls(day time.Time) bool {
	switch {
	case s.Frequency == weekly && s.Weekday != nil:
		return int(day.Weekday()) == *s.Weekday
	case s.Frequency == monthly && s.MonthDay != nil:
		lastDay := time.Date(day.Year(), day.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		return day.Day() == min(*s.MonthDay, lastDay)
	}
	return s.Frequency == daily
}

// span is the first and last day period covers when it is day at the company,
// whose fiscal year starts in month yearStart.
func span(period string, day time.Time, yearStart int) (from, to time.Time) {
	monthStart := day.AddDate(0, 0, 1-day.Day())
	switch period {
	case yesterday:
		return day.AddDate(0, 0, -1), day.AddDate(0, 0, -1)
	case last7Days:
		return day.AddDate(0, 0, -7), day.AddDate(0, 0, -1)
	case thisMonth:
		return monthStart, day
	case lastMonth:
		return monthStart.AddDate(0, -1, 0), monthStart.AddDate(0, 0, -1)
	case thisYear:
		if yearStart < 1 || yearStart > 12 {
			yearStart = 1
		}
		from = time.Date(day.Year(), time.Month(yearStart), 1, 0, 0, 0, 0, time.UTC)
		if from.After(day) {
			from = from.AddDate(-1, 0, 0)
		}
		return from, day
	}
	return day, day
}

var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// often says in words when the schedule goes.
func (s Schedule) often() string {
	when := "every day"
	switch {
	case s.Frequency == weekly && s.Weekday != nil:
		when = "every " + weekdays[*s.Weekday]
	case s.Frequency == monthly && s.MonthDay != nil:
		when = fmt.Sprintf("every month on day %d", *s.MonthDay)
	}
	return when + " at " + s.Time + " (" + s.TimeZone + ")"
}
