package service

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// LaborRules are the limits a roster is checked against. A zero limit is not
// checked.
type LaborRules struct {
	// MinRestHours is the least rest between the end of one day's work and
	// the start of the next day's.
	MinRestHours float64 `json:"min_rest_hours"`
	// MaxDailyHours is the most hours worked in one calendar day.
	MaxDailyHours float64 `json:"max_daily_hours"`
	// MaxWeeklyHours is the most hours in one week, Monday to Sunday.
	MaxWeeklyHours float64 `json:"max_weekly_hours"`
	// MaxConsecutiveDays is the longest run of days worked without a day off.
	MaxConsecutiveDays int `json:"max_consecutive_days"`
}

// DefaultLaborRules follow the European Working Time Directive: 11 hours of
// daily rest, a 48-hour week, and one day off in seven. The daily limit is
// what 11 hours of rest leave of a day, less a break.
func DefaultLaborRules() LaborRules {
	return LaborRules{MinRestHours: 11, MaxDailyHours: 12, MaxWeeklyHours: 48, MaxConsecutiveDays: 6}
}

// Roster rules a shift can breach.
const (
	RuleRest            = "rest"
	RuleDailyHours      = "daily_hours"
	RuleWeeklyHours     = "weekly_hours"
	RuleConsecutiveDays = "consecutive_days"
	RuleLeave           = "leave"
)

// WorkShift is one live shift of an employee.
type WorkShift struct {
	ID         string
	EmployeeID string
	ScheduleID string
	Start, End time.Time
	Role       string
}

// LeaveSpan is an employee's approved leave, first to last day inclusive, as
// calendar dates (midnight UTC).
type LeaveSpan struct {
	EmployeeID string
	Start, End time.Time
}

// Violation is one breach of a rule by one employee's shifts.
type Violation struct {
	Rule       string `json:"rule"`
	EmployeeID string `json:"employee_id"`
	// ShiftIDs are the shifts that together breach the rule, earliest first.
	ShiftIDs []string `json:"shift_ids"`
	// Day is the working day (or the Monday of the week) the breach falls on.
	Day string `json:"day"`
	// Measured is what the roster has and Limit what the rule allows, in the
	// rule's unit (hours, or days for consecutive_days; 0 for leave).
	Measured float64 `json:"measured"`
	Limit    float64 `json:"limit"`
	Message  string  `json:"message"`
	// CoverShiftID is the shift to hand to someone else to clear the breach
	// when a schedule is checked: the last of ShiftIDs that is that
	// schedule's own (a breach may also name a neighbouring schedule's shift,
	// which is not this schedule's to reassign).
	CoverShiftID string `json:"cover_shift_id,omitempty"`
}

const isoDay = "2006-01-02"

// workDay is the calendar day a shift starts on in loc, at midnight UTC so
// days compare and subtract exactly.
func workDay(t time.Time, loc *time.Location) time.Time {
	l := t.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func localDayStart(day time.Time, loc *time.Location) time.Time {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	if workDay(start, loc).Before(day) {
		// A timezone change can skip midnight and make time.Date resolve into the prior day.
		_, transition := start.ZoneBounds()
		if !transition.IsZero() {
			return transition
		}
	}
	return start
}

// weekStart is the Monday of day's week.
func weekStart(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func hours(d time.Duration) float64 { return math.Round(d.Hours()*100) / 100 }

func trimHours(h float64) string {
	if h == math.Trunc(h) {
		return fmt.Sprintf("%d", int(h))
	}
	return fmt.Sprintf("%.2f", h)
}

// CheckRoster returns every breach of rules among the shifts, per employee,
// ordered by employee, day and rule. Days and weeks are those of loc.
//
//   - Rest: two shifts that start on different days are at least MinRestHours
//     apart. Two shifts on one day are a split shift; the daily limit covers
//     them.
//   - Daily hours: actual time inside a local calendar day totals at most
//     MaxDailyHours.
//   - Weekly hours: the hours actually worked from Monday 00:00 to the next
//     Monday total at most MaxWeeklyHours (a Sunday night shift is split
//     between the two weeks).
//   - Consecutive days: at most MaxConsecutiveDays days in a row include work.
//   - Leave: no shift overlaps a day of approved leave.
func CheckRoster(shifts []WorkShift, leaves []LeaveSpan, rules LaborRules, loc *time.Location) []Violation {
	return CheckRosterWithRules(shifts, leaves, func(string, []WorkShift) LaborRules { return rules }, loc)
}

// CheckRosterWithRules checks each employee's shifts against the LaborRules
// resolved for that employee and their rostered shifts.
func CheckRosterWithRules(shifts []WorkShift, leaves []LeaveSpan, rulesFor func(employeeID string, shifts []WorkShift) LaborRules, loc *time.Location) []Violation {
	if loc == nil {
		loc = time.UTC
	}
	byEmployee := map[string][]WorkShift{}
	for _, s := range shifts {
		byEmployee[s.EmployeeID] = append(byEmployee[s.EmployeeID], s)
	}
	leaveOf := map[string][]LeaveSpan{}
	for _, l := range leaves {
		leaveOf[l.EmployeeID] = append(leaveOf[l.EmployeeID], l)
	}
	employees := make([]string, 0, len(byEmployee))
	for id := range byEmployee {
		employees = append(employees, id)
	}
	sort.Strings(employees)

	var out []Violation
	for _, id := range employees {
		own := byEmployee[id]
		sort.SliceStable(own, func(i, j int) bool { return own[i].Start.Before(own[j].Start) })
		empRules := DefaultLaborRules()
		if rulesFor != nil {
			empRules = rulesFor(id, own)
		}
		out = append(out, employeeViolations(id, own, leaveOf[id], empRules, loc)...)
	}
	return out
}

func employeeViolations(id string, shifts []WorkShift, leaves []LeaveSpan, rules LaborRules, loc *time.Location) []Violation {
	var out []Violation
	add := func(rule string, day time.Time, measured, limit float64, message string, ids ...string) {
		out = append(out, Violation{
			Rule: rule, EmployeeID: id, ShiftIDs: ids, Day: day.Format(isoDay),
			Measured: measured, Limit: limit, Message: message,
		})
	}

	// Rest between working days: compare the start of each new day against the
	// shift with the latest End seen across all prior days, not just shifts[i-1],
	// so a shorter overlapping shift does not mask a late-ending shift.
	if rules.MinRestHours > 0 && len(shifts) > 1 {
		dayStart := workDay(shifts[0].Start, loc)
		runningLatest := shifts[0]
		for i := 1; i < len(shifts); i++ {
			next := shifts[i]
			day := workDay(next.Start, loc)
			if day.After(dayStart) {
				prev := runningLatest
				if rest := hours(next.Start.Sub(prev.End)); rest < rules.MinRestHours {
					add(RuleRest, day, rest, rules.MinRestHours,
						fmt.Sprintf("%s hours of rest before the shift on %s; %s are required",
							trimHours(math.Max(rest, 0)), day.Format(isoDay), trimHours(rules.MinRestHours)),
						prev.ID, next.ID)
				}
				dayStart = day
			}
			if next.End.After(runningLatest.End) {
				runningLatest = next
			}
		}
	}

	// Hours per working day, and the days worked.
	type dayLoad struct {
		day   time.Time
		hours float64
		ids   []string
	}
	loads := map[time.Time]*dayLoad{}
	var days []*dayLoad
	for _, s := range shifts {
		for cursor := s.Start; cursor.Before(s.End); {
			day := workDay(cursor, loc)
			next := localDayStart(day.AddDate(0, 0, 1), loc)
			until := s.End
			if next.Before(until) {
				until = next
			}
			load := loads[day]
			if load == nil {
				load = &dayLoad{day: day}
				loads[day] = load
				days = append(days, load)
			}
			load.hours += until.Sub(cursor).Hours()
			load.ids = append(load.ids, s.ID)
			cursor = until
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].day.Before(days[j].day) })
	if rules.MaxDailyHours > 0 {
		for _, d := range days {
			if total := math.Round(d.hours*100) / 100; total > rules.MaxDailyHours {
				add(RuleDailyHours, d.day, total, rules.MaxDailyHours,
					fmt.Sprintf("%s hours on %s; the limit is %s", trimHours(total), d.day.Format(isoDay), trimHours(rules.MaxDailyHours)),
					d.ids...)
			}
		}
	}

	// Hours per week, by the time actually worked inside it.
	if rules.MaxWeeklyHours > 0 {
		type weekLoad struct {
			hours float64
			ids   []string
		}
		weeks := map[time.Time]*weekLoad{}
		var order []time.Time
		for _, s := range shifts {
			for cursor := s.Start; cursor.Before(s.End); {
				monday := weekStart(workDay(cursor, loc))
				next := localDayStart(monday.AddDate(0, 0, 7), loc)
				until := s.End
				if next.Before(until) {
					until = next
				}
				w := weeks[monday]
				if w == nil {
					w = &weekLoad{}
					weeks[monday] = w
					order = append(order, monday)
				}
				w.hours += until.Sub(cursor).Hours()
				if n := len(w.ids); n == 0 || w.ids[n-1] != s.ID {
					w.ids = append(w.ids, s.ID)
				}
				cursor = until
			}
		}
		sort.Slice(order, func(i, j int) bool { return order[i].Before(order[j]) })
		for _, monday := range order {
			w := weeks[monday]
			if total := math.Round(w.hours*100) / 100; total > rules.MaxWeeklyHours {
				add(RuleWeeklyHours, monday, total, rules.MaxWeeklyHours,
					fmt.Sprintf("%s hours in the week of %s; the limit is %s", trimHours(total), monday.Format(isoDay), trimHours(rules.MaxWeeklyHours)),
					w.ids...)
			}
		}
	}

	// Days worked in a row: one breach per run, on the first day past the limit.
	if rules.MaxConsecutiveDays > 0 {
		run := 0
		var ids []string
		reported := false
		for i, d := range days {
			if i > 0 && d.day.Equal(days[i-1].day.AddDate(0, 0, 1)) {
				run++
			} else {
				run, ids, reported = 1, nil, false
			}
			ids = append(ids, d.ids...)
			if run > rules.MaxConsecutiveDays && !reported {
				reported = true
				add(RuleConsecutiveDays, d.day, float64(run), float64(rules.MaxConsecutiveDays),
					fmt.Sprintf("%d days in a row up to %s; a day off is due after %d", run, d.day.Format(isoDay), rules.MaxConsecutiveDays),
					append([]string(nil), ids...)...)
			} else if reported {
				// The run goes on: the same breach, now longer.
				last := &out[len(out)-1]
				last.Measured = float64(run)
				last.ShiftIDs = append([]string(nil), ids...)
				last.Message = fmt.Sprintf("%d days in a row up to %s; a day off is due after %d", run, d.day.Format(isoDay), rules.MaxConsecutiveDays)
			}
		}
	}

	// Shifts on approved leave.
	for _, s := range shifts {
		first := workDay(s.Start, loc)
		// A shift ending exactly at midnight does not touch the next day.
		last := workDay(s.End.Add(-time.Nanosecond), loc)
		for _, l := range leaves {
			if !last.Before(l.Start) && !first.After(l.End) {
				day := first
				if l.Start.After(day) {
					day = l.Start
				}
				add(RuleLeave, day, 0, 0,
					fmt.Sprintf("on approved leave from %s to %s", l.Start.Format(isoDay), l.End.Format(isoDay)), s.ID)
				break
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return out[i].Rule < out[j].Rule
	})
	return out
}
