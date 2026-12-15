package execution

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// maxScheduleLookahead bounds the search for the next run. Five years covers
// the rarest valid schedule (29 February) while still ending the search for an
// expression that can never match, such as 31 February.
const maxScheduleLookahead = 5 * 366 * 24 * time.Hour

// MaxCronPreviewRuns caps how many upcoming runs NextCronRuns returns.
const MaxCronPreviewRuns = 20

// errCronNeverRuns reports an expression whose fields parse but never match a date.
var errCronNeverRuns = errors.New("schedule never runs (no matching date in the next five years)")

// cronFieldSpec describes one of the five cron fields.
type cronFieldSpec struct {
	name     string
	min, max int
	// names maps lower-case three-letter names to values (months, weekdays).
	names map[string]int
	// wrap, when set, is the value that equals zero: 7 is Sunday in day-of-week.
	wrap int
}

var (
	cronMinute     = cronFieldSpec{name: "minute", min: 0, max: 59}
	cronHour       = cronFieldSpec{name: "hour", min: 0, max: 23}
	cronDayOfMonth = cronFieldSpec{name: "day-of-month", min: 1, max: 31}
	cronMonth      = cronFieldSpec{name: "month", min: 1, max: 12, names: map[string]int{
		"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
		"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
	}}
	cronDayOfWeek = cronFieldSpec{name: "day-of-week", min: 0, max: 7, wrap: 7, names: map[string]int{
		"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
	}}
)

// cronMacros are the shorthand schedules and the five-field form they stand for.
var cronMacros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// cronSchedule is a parsed schedule: one membership table per field, indexed
// by the field value.
type cronSchedule struct {
	minutes    [60]bool
	hours      [24]bool
	daysOfMon  [32]bool
	months     [13]bool
	daysOfWeek [7]bool
	// domWild and dowWild record whether day-of-month and day-of-week were
	// "*". Standard cron (vixie, POSIX) fires when EITHER matches if both are
	// restricted, and requires both to match when at least one is a wildcard.
	domWild bool
	dowWild bool
	// everyHour is set when the hour field matches all 24 hours.
	everyHour bool
}

// parseCron parses the dialect the scheduler runs:
//
//	minute hour day-of-month month day-of-week
//
// Each field is "*", a value, a range "a-b", a step "*/n", "a-b/n" or "a/n"
// (from a to the field maximum), or a comma-separated list of those. Months
// and weekdays also accept three-letter English names (JAN-DEC, SUN-SAT,
// case-insensitive); weekday 0 and 7 are both Sunday. The macros @yearly,
// @annually, @monthly, @weekly, @daily, @midnight and @hourly are accepted
// in place of the five fields.
func parseCron(expr string) (*cronSchedule, error) {
	expr = strings.TrimSpace(expr)
	if macro, ok := cronMacros[strings.ToLower(expr)]; ok {
		expr = macro
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("expected 5 fields (minute hour day-of-month month day-of-week), got %d", len(fields))
	}
	cs := &cronSchedule{domWild: fields[2] == "*", dowWild: fields[4] == "*"}
	targets := []struct {
		spec  cronFieldSpec
		table []bool
	}{
		{cronMinute, cs.minutes[:]},
		{cronHour, cs.hours[:]},
		{cronDayOfMonth, cs.daysOfMon[:]},
		{cronMonth, cs.months[:]},
		{cronDayOfWeek, cs.daysOfWeek[:]},
	}
	for i, target := range targets {
		values, err := parseCronField(fields[i], target.spec)
		if err != nil {
			return nil, err
		}
		for _, v := range values {
			target.table[v] = true
		}
	}
	cs.everyHour = true
	for _, on := range cs.hours {
		cs.everyHour = cs.everyHour && on
	}
	return cs, nil
}

// parseCronField expands one field into the values it matches, in the order
// written. Errors name the field so a save-time validation message is usable.
func parseCronField(field string, spec cronFieldSpec) ([]int, error) {
	var result []int
	for _, part := range strings.Split(field, ",") {
		values, err := spec.expand(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", spec.name, err)
		}
		result = append(result, values...)
	}
	return result, nil
}

// expand resolves a single list element: "*", "a", "a-b", each optionally
// followed by "/step".
func (spec cronFieldSpec) expand(part string) ([]int, error) {
	if part == "" {
		return nil, errors.New("empty value")
	}
	base, stepText, hasStep := strings.Cut(part, "/")
	step := 1
	if hasStep {
		n, err := strconv.Atoi(stepText)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid step in %q", part)
		}
		step = n
	}

	// An open-ended element ("*" or "a/n") stops at the last distinct value,
	// so a wrapping field does not count Sunday twice.
	start, end := spec.min, spec.max
	if spec.wrap > 0 {
		end = spec.wrap - 1
	}
	switch {
	case base == "*":
	case strings.Contains(base, "-"):
		lo, hi, _ := strings.Cut(base, "-")
		var err error
		if start, err = spec.value(lo); err != nil {
			return nil, err
		}
		if end, err = spec.value(hi); err != nil {
			return nil, err
		}
		if start > end {
			return nil, fmt.Errorf("range %q starts after it ends", base)
		}
	default:
		v, err := spec.value(base)
		if err != nil {
			return nil, err
		}
		if spec.wrap > 0 {
			v %= spec.wrap
		}
		start = v
		if !hasStep {
			end = v
		}
	}

	values := make([]int, 0, (end-start)/step+1)
	for v := start; v <= end; v += step {
		if spec.wrap > 0 {
			values = append(values, v%spec.wrap)
			continue
		}
		values = append(values, v)
	}
	return values, nil
}

// value parses one number or name and checks it against the field's range.
func (spec cronFieldSpec) value(token string) (int, error) {
	if n, ok := spec.names[strings.ToLower(token)]; ok {
		return n, nil
	}
	n, err := strconv.Atoi(token)
	if err != nil {
		return 0, fmt.Errorf("%q is not a valid value", token)
	}
	if n < spec.min || n > spec.max {
		return 0, fmt.Errorf("%d is outside %d-%d", n, spec.min, spec.max)
	}
	return n, nil
}

// nextRun returns the first matching minute strictly after from, in from's location.
func (cs *cronSchedule) nextRun(from time.Time) (time.Time, error) {
	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.Add(maxScheduleLookahead)
	for t.Before(limit) {
		if !cs.months[int(t.Month())] {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		domMatch, dowMatch := cs.daysOfMon[t.Day()], cs.daysOfWeek[int(t.Weekday())]
		dayMatch := domMatch && dowMatch
		if !cs.domWild && !cs.dowWild {
			dayMatch = domMatch || dowMatch
		}
		if !dayMatch {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !cs.hours[t.Hour()] {
			// Spring-forward gap: a fixed-hour job whose hour does not exist
			// today runs at the first instant after the gap (vixie-cron style)
			// instead of being skipped for the day. The gap is either behind
			// t, at the start of its day, or right after the hour t is in.
			if cs.skippedAtDayStart(t) {
				return t, nil
			}
			prev := t
			// The next hour starts when this one's minutes are over. Counting
			// in elapsed time keeps the walk moving through the hour a
			// fall-back repeats, where the wall clock reads the same twice.
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute)
			if skipped := prev.Hour() + 1; skipped < 24 && t.Hour() != skipped && clockMovedForward(prev, t) && cs.hours[skipped] {
				return t, nil
			}
			continue
		}
		if !cs.minutes[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		// Fall-back overlap: a fixed-hour job must not fire again when the
		// same wall-clock time repeats. Jobs on every hour keep firing, since
		// real time has elapsed.
		if !cs.everyHour && isRepeatedWallTime(t) {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, errCronNeverRuns
}

// skippedAtDayStart reports whether t is the first instant of a day that has
// no 00:00 because the clock moved forward at midnight (Egypt, Lebanon), and
// the schedule names one of the hours that are missing.
func (cs *cronSchedule) skippedAtDayStart(t time.Time) bool {
	if t.Hour() == 0 || t.Minute() != 0 || t.Add(-time.Minute).Day() == t.Day() {
		return false
	}
	for hour := 0; hour < t.Hour(); hour++ {
		if cs.hours[hour] {
			return true
		}
	}
	return false
}

// clockMovedForward reports whether the zone's UTC offset grew between two
// instants (DST start).
func clockMovedForward(from, to time.Time) bool {
	_, before := from.Zone()
	_, after := to.Zone()
	return after > before
}

// isRepeatedWallTime reports whether t's wall-clock time already occurred
// earlier the same day because the zone's UTC offset moved back (DST end).
func isRepeatedWallTime(t time.Time) bool {
	_, offNow := t.Zone()
	_, offBefore := t.Add(-3 * time.Hour).Zone()
	if offBefore <= offNow {
		return false
	}
	earlier := t.Add(-time.Duration(offBefore-offNow) * time.Second)
	y1, m1, d1 := t.Date()
	y0, m0, d0 := earlier.Date()
	return y1 == y0 && m1 == m0 && d1 == d0 && t.Hour() == earlier.Hour() && t.Minute() == earlier.Minute()
}

// ValidateCron reports why expr cannot be scheduled: a syntax error naming the
// offending field, or a schedule that never matches a date. Save validation
// calls it so a workflow is never stored with a schedule the scheduler rejects.
func ValidateCron(expr string) error {
	cs, err := parseCron(expr)
	if err != nil {
		return err
	}
	_, err = cs.nextRun(time.Now().UTC())
	return err
}

// ScheduleLocation resolves an IANA timezone name; an empty name is UTC.
func ScheduleLocation(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q", name)
	}
	return loc, nil
}

// NextCronRuns returns the next count run times of expr after from, evaluated
// in loc. count is clamped to 1..MaxCronPreviewRuns.
func NextCronRuns(expr string, loc *time.Location, from time.Time, count int) ([]time.Time, error) {
	cs, err := parseCron(expr)
	if err != nil {
		return nil, err
	}
	if loc == nil {
		loc = time.UTC
	}
	count = min(max(count, 1), MaxCronPreviewRuns)
	runs := make([]time.Time, 0, count)
	cursor := from.In(loc)
	for len(runs) < count {
		next, err := cs.nextRun(cursor)
		if err != nil {
			if len(runs) == 0 {
				return nil, err
			}
			break
		}
		runs = append(runs, next)
		cursor = next
	}
	return runs, nil
}
