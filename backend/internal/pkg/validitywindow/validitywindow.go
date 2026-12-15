// Package validitywindow applies the whole-day rule to promotion and coupon
// validity dates: a date-only bound, or a timestamp stored at midnight (UTC or
// company time, which is how date pickers persist a calendar date), denotes a
// whole calendar day in the company's timezone. A start bound opens at the
// beginning of that day and an end bound stays valid through its last instant.
// Any other timestamp is an exact instant and is used as-is.
package validitywindow

import (
	"fmt"
	"strings"
	"time"
)

// Location loads an IANA timezone name, falling back to UTC.
func Location(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

func isMidnight(t time.Time) bool {
	return t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0
}

// calendarDay returns the calendar date a midnight timestamp denotes.
func calendarDay(t time.Time, loc *time.Location) (y int, m time.Month, d int, ok bool) {
	switch {
	case isMidnight(t.In(loc)):
		y, m, d = t.In(loc).Date()
		return y, m, d, true
	case isMidnight(t.UTC()):
		y, m, d = t.UTC().Date()
		return y, m, d, true
	}
	return 0, 0, 0, false
}

// Start returns the instant a start bound opens.
func Start(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	if y, m, d, ok := calendarDay(t, loc); ok {
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	}
	return t
}

// End returns the last instant an end bound is still valid.
func End(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	if y, m, d, ok := calendarDay(t, loc); ok {
		return time.Date(y, m, d, 0, 0, 0, 0, loc).AddDate(0, 0, 1).Add(-time.Nanosecond)
	}
	return t
}

// Contains reports whether now falls inside [start, end] under the whole-day
// rule. A nil bound is open.
func Contains(start, end *time.Time, now time.Time, loc *time.Location) bool {
	if start != nil && now.Before(Start(*start, loc)) {
		return false
	}
	if end != nil && now.After(End(*end, loc)) {
		return false
	}
	return true
}

// ParseBound parses a stored bound (date-only, RFC 3339, or a zone-less
// timestamp read in loc) and applies the whole-day rule.
func ParseBound(raw string, loc *time.Location, isEnd bool) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02", time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		t, err := time.ParseInLocation(layout, raw, loc)
		if err != nil {
			continue
		}
		if isEnd {
			return End(t, loc), nil
		}
		return Start(t, loc), nil
	}
	return time.Time{}, fmt.Errorf("unrecognized date %q", raw)
}
