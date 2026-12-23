// Package openinghours is when a company takes visits and orders: ranges of its
// own clock on the days of the week.
package openinghours

import (
	"fmt"
	"slices"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Hours are opening hours on one weekday (0 is Sunday), as company clock times.
type Hours struct {
	Day  int    `json:"day"`
	From string `json:"from"`
	To   string `json:"to"`
}

const clockLayout = "15:04"

// Bounds are the range's start and end, counted from midnight. "24:00" is the end
// of the day.
func (h Hours) Bounds() (from, to time.Duration, err error) {
	parse := func(s string) (time.Duration, error) {
		if s == "24:00" {
			return 24 * time.Hour, nil
		}
		t, err := time.Parse(clockLayout, s)
		return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, err
	}
	if from, err = parse(h.From); err == nil {
		to, err = parse(h.To)
	}
	return from, to, err
}

// Check refuses hours a visitor could not be shown: an unknown day, a
// range that ends before it starts, two that overlap.
func Check(hours []Hours) ([]Hours, error) {
	if len(hours) > 28 {
		return nil, apperr.Validation("give at most four opening times a day")
	}
	out := slices.Clone(hours)
	type span struct{ from, to time.Duration }
	taken := map[int][]span{}
	for _, h := range out {
		from, to, err := h.Bounds()
		if h.Day < 0 || h.Day > 6 || err != nil || to <= from {
			return nil, apperr.Validation(fmt.Sprintf("the opening time %s to %s is not a time range", h.From, h.To))
		}
		for _, other := range taken[h.Day] {
			if from < other.to && other.from < to {
				return nil, apperr.Validation(time.Weekday(h.Day).String() + " has two opening times that overlap")
			}
		}
		taken[h.Day] = append(taken[h.Day], span{from, to})
	}
	slices.SortFunc(out, func(a, b Hours) int {
		if a.Day != b.Day {
			return a.Day - b.Day
		}
		if a.From < b.From {
			return -1
		}
		return 1
	})
	return out, nil
}

// Within reports whether at falls in one of the hours on the clock of loc. The
// minute a range ends still does.
func Within(hours []Hours, at time.Time, loc *time.Location) bool {
	at = at.In(loc)
	clock := time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute
	for _, h := range hours {
		from, to, err := h.Bounds()
		if err != nil {
			continue
		}
		if time.Weekday(h.Day) == at.Weekday() && clock >= from && clock <= to {
			return true
		}
		// Midnight is also the last minute of the day before.
		if clock == 0 && to == 24*time.Hour && time.Weekday((h.Day+1)%7) == at.Weekday() {
			return true
		}
	}
	return false
}

// Times are the moments every step on the clock from first to last that are in
// the hours.
func Times(hours []Hours, first, last time.Time, step time.Duration, loc *time.Location) []time.Time {
	out := []time.Time{}
	at := first.Truncate(step)
	if at.Before(first) {
		at = at.Add(step)
	}
	for ; !at.After(last); at = at.Add(step) {
		if Within(hours, at, loc) {
			out = append(out, at)
		}
	}
	return out
}
