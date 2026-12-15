package validitywindow

import (
	"testing"
	"time"
)

func TestContains(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	at := func(s string) *time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	tests := []struct {
		name       string
		start, end *time.Time
		now        string
		want       bool
	}{
		// 2026-12-31 22:30 Cairo (UTC+2) is still inside a "valid to 2026-12-31" promotion.
		{name: "midnight UTC end covers the whole day in company time", end: at("2026-12-31T00:00:00Z"), now: "2026-12-31T20:30:00Z", want: true},
		{name: "midnight end expires after that day", end: at("2026-12-31T00:00:00Z"), now: "2026-12-31T22:30:00Z", want: false},
		{name: "local midnight end covers the day", end: at("2026-12-30T22:00:00Z"), now: "2026-12-31T21:00:00Z", want: true},
		{name: "exact end instant is honoured", end: at("2026-12-31T12:00:00Z"), now: "2026-12-31T12:00:01Z", want: false},
		{name: "date start opens at local midnight", start: at("2027-01-01T00:00:00Z"), now: "2026-12-31T22:30:00Z", want: true},
		{name: "before the start day", start: at("2027-01-01T00:00:00Z"), now: "2026-12-31T21:30:00Z", want: false},
		{name: "open bounds", now: "2026-12-31T21:30:00Z", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Contains(tc.start, tc.end, *at(tc.now), cairo); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseBound(t *testing.T) {
	end, err := ParseBound("2026-12-31", time.UTC, true)
	if err != nil || !end.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Nanosecond)) {
		t.Fatalf("end = %v, err %v", end, err)
	}
	start, err := ParseBound("2026-12-31", time.UTC, false)
	if err != nil || !start.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("start = %v, err %v", start, err)
	}
	if _, err := ParseBound("31/12/2026", time.UTC, true); err == nil {
		t.Fatal("expected unreadable date error")
	}
}
