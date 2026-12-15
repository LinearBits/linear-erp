package service

import (
	"testing"
	"time"
)

// movedSinceCount mirrors expectedAtCount's SQL filter:
// moved_at > at OR (moved_at = countDayStart(at) AND created_at > at).
func movedSinceCount(movedAt, createdAt, at time.Time, loc *time.Location) bool {
	return movedAt.After(at) || (movedAt.Equal(countDayStart(at, loc)) && createdAt.After(at))
}

func TestMovedSinceCountJudgesByMovedAt(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz data")
	}
	at := time.Date(2026, 3, 10, 15, 0, 0, 0, cairo)
	day := func(d string) time.Time { v, _ := time.ParseInLocation(time.DateOnly, d, cairo); return v }
	clock := func(h int) time.Time { return time.Date(2026, 3, 10, h, 0, 0, 0, cairo) }

	if got := countDayStart(at.UTC(), cairo); !got.Equal(day("2026-03-10")) {
		t.Fatalf("countDayStart = %v, want the company's midnight", got)
	}
	cases := []struct {
		name               string
		movedAt, createdAt time.Time
		want               bool
	}{
		{"sale after the count", clock(16), clock(16), true},
		{"sale before the count", clock(11), clock(11), false},
		{"receipt timed before the count, entered after", clock(10), clock(17), false},
		{"receipt dated an earlier day, entered after", day("2026-03-09"), clock(17), false},
		{"receipt dated the count's day, entered after", day("2026-03-10"), clock(17), true},
		{"receipt dated the count's day, entered before", day("2026-03-10"), clock(9), false},
		{"receipt dated the next day", day("2026-03-11"), day("2026-03-11").Add(time.Hour), true},
	}
	for _, c := range cases {
		if got := movedSinceCount(c.movedAt, c.createdAt, at, cairo); got != c.want {
			t.Errorf("%s: moved since = %v, want %v", c.name, got, c.want)
		}
	}
}
