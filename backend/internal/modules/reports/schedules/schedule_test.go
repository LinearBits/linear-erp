package schedules

import (
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/reportdoc"
)

func number(n int) *int { return &n }

func instant(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestNextAndLatest(t *testing.T) {
	cairo := func(s Schedule) Schedule { s.Time, s.TimeZone = "07:00", "Africa/Cairo"; return s }
	cases := []struct {
		name         string
		schedule     Schedule
		now          string
		next, latest string
	}{
		{"daily, before the time", cairo(Schedule{Frequency: daily}), "2026-12-22T04:59:00Z", "2026-12-22T05:00:00Z", "2026-12-21T05:00:00Z"},
		{"daily, at the time", cairo(Schedule{Frequency: daily}), "2026-12-22T05:00:00Z", "2026-12-23T05:00:00Z", "2026-12-22T05:00:00Z"},
		{"weekly on Sunday", cairo(Schedule{Frequency: weekly, Weekday: number(0)}), "2026-12-22T12:00:00Z", "2026-12-27T05:00:00Z", "2026-12-20T05:00:00Z"},
		{"monthly on the first", cairo(Schedule{Frequency: monthly, MonthDay: number(1)}), "2026-12-22T12:00:00Z", "2027-01-01T05:00:00Z", "2026-12-01T05:00:00Z"},
		{"monthly on the 31st of a short month", cairo(Schedule{Frequency: monthly, MonthDay: number(31)}), "2027-02-10T12:00:00Z", "2027-02-28T05:00:00Z", "2027-01-31T05:00:00Z"},
		// It is already Wednesday in Kiritimati (UTC+14).
		{"the day is the zone's own", Schedule{Frequency: weekly, Weekday: number(3), Time: "00:30", TimeZone: "Pacific/Kiritimati"}, "2026-12-22T10:00:00Z", "2026-12-22T10:30:00Z", "2026-12-15T10:30:00Z"},
		// 02:30 does not exist in New York on 14 March 2027; it goes an hour early.
		{"a time the clocks skip", Schedule{Frequency: daily, Time: "02:30", TimeZone: "America/New_York"}, "2027-03-14T06:00:00Z", "2027-03-14T06:30:00Z", "2027-03-13T07:30:00Z"},
		// 01:30 comes twice on 7 November 2027; the report goes once.
		{"a time the clocks repeat", Schedule{Frequency: daily, Time: "01:30", TimeZone: "America/New_York"}, "2027-11-07T05:30:00Z", "2027-11-08T06:30:00Z", "2027-11-07T05:30:00Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := instant(t, tc.now)
			if got := tc.schedule.next(now).Format(time.RFC3339); got != tc.next {
				t.Errorf("next = %s, want %s", got, tc.next)
			}
			if got := tc.schedule.latest(now).Format(time.RFC3339); got != tc.latest {
				t.Errorf("latest = %s, want %s", got, tc.latest)
			}
		})
	}
}

func TestSpan(t *testing.T) {
	cases := []struct {
		period, day string
		yearStart   int
		from, to    string
	}{
		{today, "2026-12-22", 1, "2026-12-22", "2026-12-22"},
		{yesterday, "2027-01-01", 1, "2026-12-31", "2026-12-31"},
		{last7Days, "2026-12-22", 1, "2026-12-15", "2026-12-21"},
		{thisMonth, "2026-12-22", 1, "2026-12-01", "2026-12-22"},
		{lastMonth, "2027-01-31", 1, "2026-12-01", "2026-12-31"},
		{lastMonth, "2027-03-31", 1, "2027-02-01", "2027-02-28"},
		{thisYear, "2026-12-22", 0, "2026-01-01", "2026-12-22"},
		{thisYear, "2026-12-22", 7, "2026-07-01", "2026-12-22"},
		{thisYear, "2027-03-02", 7, "2026-07-01", "2027-03-02"},
	}
	for _, tc := range cases {
		day, _ := time.Parse(time.DateOnly, tc.day)
		from, to := span(tc.period, day, tc.yearStart)
		if from.Format(time.DateOnly) != tc.from || to.Format(time.DateOnly) != tc.to {
			t.Errorf("%s on %s = %s to %s, want %s to %s", tc.period, tc.day, from.Format(time.DateOnly), to.Format(time.DateOnly), tc.from, tc.to)
		}
	}
}

func TestCheck(t *testing.T) {
	good := Schedule{
		Report: reportdoc.Sales, Period: yesterday, Frequency: daily, Weekday: number(3), Time: "07:00", TimeZone: "Africa/Cairo",
		Recipients: []string{" owner@example.test ", "", "OWNER@example.test", "books@example.test"},
	}
	got, err := good.check()
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Sales report" || got.Weekday != nil || strings.Join(got.Recipients, ",") != "owner@example.test,books@example.test" {
		t.Fatalf("tidied: %+v", got)
	}
	many := make([]string, maxRecipients+1)
	for i := range many {
		many[i] = string(rune('a'+i)) + "@example.test"
	}
	for name, change := range map[string]func(*Schedule){
		"report":            func(s *Schedule) { s.Report = "payroll" },
		"period":            func(s *Schedule) { s.Period = "forever" },
		"frequency":         func(s *Schedule) { s.Frequency = "hourly" },
		"weekday":           func(s *Schedule) { s.Frequency, s.Weekday = weekly, number(7) },
		"no weekday":        func(s *Schedule) { s.Frequency, s.Weekday = weekly, nil },
		"month day":         func(s *Schedule) { s.Frequency, s.MonthDay = monthly, number(0) },
		"time":              func(s *Schedule) { s.Time = "7:00" },
		"zone":              func(s *Schedule) { s.TimeZone = "Mars/Base" },
		"no zone":           func(s *Schedule) { s.TimeZone = "" },
		"the server's zone": func(s *Schedule) { s.TimeZone = "Local" },
		"no recipients":     func(s *Schedule) { s.Recipients = nil },
		"not an address":    func(s *Schedule) { s.Recipients = []string{"owner@example.test, x@example.test"} },
		"a named address":   func(s *Schedule) { s.Recipients = []string{"Owner <owner@example.test>"} },
		"too many":          func(s *Schedule) { s.Recipients = many },
		"a very long name":  func(s *Schedule) { s.Name = strings.Repeat("x", maxName+1) },
	} {
		bad := good
		change(&bad)
		if _, err := bad.check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestEveryKindCanBeWritten(t *testing.T) {
	for _, k := range kinds {
		if k.title() == "" {
			t.Errorf("%s has no title", k.id)
		}
	}
}
