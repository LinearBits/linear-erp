package online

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

func (h Hours) bounds() (from, to time.Duration, err error) {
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

// checkHours refuses hours a visitor could not be shown: an unknown day, a
// range that ends before it starts, two that overlap.
func checkHours(hours []Hours) ([]Hours, error) {
	if len(hours) > 28 {
		return nil, apperr.Validation("give at most four opening times a day")
	}
	out := slices.Clone(hours)
	type span struct{ from, to time.Duration }
	taken := map[int][]span{}
	for _, h := range out {
		from, to, err := h.bounds()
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

// session is time that is taken: a booking, or a staff member's day off. An
// empty staff is a booking nobody was named for.
type session struct {
	staff, service string
	start, end     time.Time
}

// offer is what decides which times a service can still be booked at.
type offer struct {
	service  string
	length   time.Duration
	capacity int
	step     time.Duration
	hours    []Hours
	staff    []string
	taken    []session
	closed   map[string]bool // company days (2006-01-02) nobody works
	loc      *time.Location
	// earliest and latest bound the start.
	earliest, latest time.Time
}

// starts are the bookable times on a company day.
func (o offer) starts(day time.Time) []time.Time {
	y, m, d := day.Date()
	if o.closed[day.Format(time.DateOnly)] || o.length <= 0 || o.step <= 0 {
		return nil
	}
	var out []time.Time
	for _, h := range o.hours {
		from, to, err := h.bounds()
		if err != nil || time.Weekday(h.Day) != time.Date(y, m, d, 12, 0, 0, 0, time.UTC).Weekday() {
			continue
		}
		for at := from; at+o.length <= to; at += o.step {
			start := time.Date(y, m, d, 0, int(at/time.Minute), 0, 0, o.loc)
			// A clock time the day skips (the change to summer time) is not one.
			if h, mm, _ := start.Clock(); time.Duration(h)*time.Hour+time.Duration(mm)*time.Minute != at {
				continue
			}
			if start.Before(o.earliest) || start.After(o.latest) || o.freeStaff(start) == "" {
				continue
			}
			out = append(out, start)
		}
	}
	slices.SortFunc(out, time.Time.Compare)
	return out
}

// freeStaff is who takes a booking at start: somebody already giving this
// session with a place left, else the first in the page's order who is free,
// else "". Every overlapping booking nobody was named for still needs one of
// them, so it takes one off the free ones.
func (o offer) freeStaff(start time.Time) string {
	end := start.Add(o.length)
	unnamed := 0
	busy, joined := map[string]bool{}, map[string]int{}
	for _, t := range o.taken {
		if !t.start.Before(end) || !t.end.After(start) {
			continue
		}
		switch {
		case t.staff == "":
			unnamed++
		case t.service == o.service && t.start.Equal(start) && t.end.Equal(end):
			joined[t.staff]++
		default:
			busy[t.staff] = true
		}
	}
	free := make([]string, 0, len(o.staff))
	for _, s := range o.staff {
		if busy[s] || joined[s] >= max(o.capacity, 1) {
			continue
		}
		if joined[s] > 0 {
			return s
		}
		free = append(free, s)
	}
	if len(free) <= unnamed {
		return ""
	}
	return free[0]
}

// offers reports whether start is one of the bookable times.
func (o offer) offers(start time.Time) bool {
	return slices.ContainsFunc(o.starts(start.In(o.loc)), start.Equal)
}
