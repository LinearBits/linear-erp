package repository

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestAdvanceRecurringDate(t *testing.T) {
	cases := []struct {
		from, freq, want string
	}{
		{"2026-01-15", "monthly", "2026-02-15"},
		{"2026-01-31", "monthly", "2026-02-28"},
		{"2026-02-28", "monthly", "2026-03-31"}, // month end stays on month end
		{"2028-01-31", "monthly", "2028-02-29"},
		{"2026-01-30", "monthly", "2026-02-28"},
		{"2026-03-30", "monthly", "2026-04-30"},
		{"2026-04-30", "monthly", "2026-05-31"},
		{"2026-12-15", "monthly", "2027-01-15"},
		{"2026-01-31", "quarterly", "2026-04-30"},
		{"2026-11-30", "quarterly", "2027-02-28"},
		{"2026-05-10", "quarterly", "2026-08-10"},
		{"2028-02-29", "yearly", "2029-02-28"},
		{"2026-06-01", "yearly", "2027-06-01"},
	}
	for _, tc := range cases {
		got, ok := advanceRecurringDate(day(tc.from), tc.freq)
		if !ok || got.Format(time.DateOnly) != tc.want {
			t.Errorf("advance(%s, %s) = %s, %v; want %s", tc.from, tc.freq, got.Format(time.DateOnly), ok, tc.want)
		}
	}
	if _, ok := advanceRecurringDate(day("2026-01-01"), "weekly"); ok {
		t.Error("unknown frequency must not advance")
	}
}

func TestAdvanceRecurringDateDoesNotDriftOverAYear(t *testing.T) {
	d := day("2026-01-31")
	var got []string
	for i := 0; i < 12; i++ {
		d, _ = advanceRecurringDate(d, "monthly")
		got = append(got, d.Format(time.DateOnly))
	}
	want := []string{"2026-02-28", "2026-03-31", "2026-04-30", "2026-05-31", "2026-06-30", "2026-07-31",
		"2026-08-31", "2026-09-30", "2026-10-31", "2026-11-30", "2026-12-31", "2027-01-31"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("month %d = %s, want %s (all: %v)", i+1, got[i], want[i], got)
		}
	}
}

func TestDueRecurringPeriods(t *testing.T) {
	ptr := func(s string) *time.Time { v := day(s); return &v }
	cases := []struct {
		name     string
		next     string
		end      *time.Time
		freq     string
		today    string
		limit    int
		want     []string
		wantNext string
	}{
		{"not yet due", "2026-10-01", nil, "monthly", "2026-09-25", 36, nil, "2026-10-01"},
		{"due today", "2026-09-25", nil, "monthly", "2026-09-25", 36, []string{"2026-09-25"}, "2026-10-25"},
		{"catch up missed months", "2026-06-30", nil, "monthly", "2026-09-25", 36,
			[]string{"2026-06-30", "2026-07-31", "2026-08-31"}, "2026-09-30"},
		{"end date inclusive", "2026-07-01", ptr("2026-08-01"), "monthly", "2026-09-25", 36,
			[]string{"2026-07-01", "2026-08-01"}, "2026-09-01"},
		{"already past end", "2026-09-01", ptr("2026-08-31"), "monthly", "2026-09-25", 36, nil, "2026-09-01"},
		{"bounded catch up", "2020-01-10", nil, "monthly", "2026-09-25", 3,
			[]string{"2020-01-10", "2020-02-10", "2020-03-10"}, "2020-04-10"},
		{"quarterly", "2026-01-15", nil, "quarterly", "2026-09-25", 36,
			[]string{"2026-01-15", "2026-04-15", "2026-07-15"}, "2026-10-15"},
		{"yearly", "2025-03-01", nil, "yearly", "2026-09-25", 36, []string{"2025-03-01", "2026-03-01"}, "2027-03-01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			periods, next, err := dueRecurringPeriods(day(tc.next), tc.end, tc.freq, day(tc.today), tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range periods {
				got = append(got, p.Format(time.DateOnly))
			}
			if len(got) != len(tc.want) {
				t.Fatalf("periods = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("periods = %v, want %v", got, tc.want)
				}
			}
			if next.Format(time.DateOnly) != tc.wantNext {
				t.Fatalf("next = %s, want %s", next.Format(time.DateOnly), tc.wantNext)
			}
		})
	}
	if _, _, err := dueRecurringPeriods(day("2026-01-01"), nil, "", day("2026-09-25"), 36); err == nil {
		t.Fatal("unknown frequency must error")
	}
}

func TestDueRecurringPeriodsIgnoresTimeOfDay(t *testing.T) {
	next := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	today := time.Date(2026, 9, 25, 23, 59, 0, 0, time.UTC)
	periods, _, err := dueRecurringPeriods(next, nil, "monthly", today, 36)
	if err != nil || len(periods) != 1 {
		t.Fatalf("periods = %v, err = %v; want the period due today", periods, err)
	}
}

// A schedule on the 30th passes through 28 February and returns to the 30th:
// the anchor day is kept, so a clamped month does not turn it into month ends.
func TestRecurringAnchorDayDoesNotDriftThroughFebruary(t *testing.T) {
	anchor := recurringAnchorDay(day("2026-01-30"), 0)
	if anchor != 30 {
		t.Fatalf("anchor of the 30th = %d", anchor)
	}
	periods, next, err := dueRecurringPeriodsOn(day("2026-01-30"), nil, "monthly", day("2026-04-15"), 36, anchor)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-01-30", "2026-02-28", "2026-03-30"}
	if len(periods) != len(want) {
		t.Fatalf("periods = %v, want %v", periods, want)
	}
	for i := range want {
		if got := periods[i].Format(time.DateOnly); got != want[i] {
			t.Fatalf("period %d = %s, want %s", i, got, want[i])
		}
	}
	if next.Format(time.DateOnly) != "2026-04-30" {
		t.Fatalf("next = %s, want 2026-04-30", next.Format(time.DateOnly))
	}
	// The job stopped on 28 February with the anchor stored: the next run
	// still knows the schedule is the 30th.
	if got := recurringAnchorDay(day("2026-02-28"), 30); got != 30 {
		t.Fatalf("stored anchor lost on a clamped date: %d", got)
	}
	// Month end is anchor 31 and survives February the same way.
	if got := recurringAnchorDay(day("2026-02-28"), 31); got != 31 {
		t.Fatalf("month-end anchor lost: %d", got)
	}
	// Someone moved the next date to the 12th: a new anchor.
	if got := recurringAnchorDay(day("2026-03-12"), 30); got != 12 {
		t.Fatalf("moved schedule keeps the old anchor: %d", got)
	}
	// No stored anchor on the last day of a month: month end, as before.
	if got := recurringAnchorDay(day("2026-02-28"), 0); got != 31 {
		t.Fatalf("unanchored month end = %d, want 31", got)
	}
}

// What is due is decided on the company's calendar: at 22:30 UTC on the 30th
// Cairo is already on the 31st.
func TestRecurringTemplateCompanyDay(t *testing.T) {
	now := time.Date(2026, 10, 30, 22, 30, 0, 0, time.UTC)
	if got := (recurringTemplateRef{Timezone: "Africa/Cairo"}).companyDay(now).Format(time.DateOnly); got != "2026-10-31" {
		t.Fatalf("Cairo day = %s, want 2026-10-31", got)
	}
	if got := (recurringTemplateRef{Timezone: "America/Bogota"}).companyDay(time.Date(2026, 10, 31, 2, 0, 0, 0, time.UTC)).Format(time.DateOnly); got != "2026-10-30" {
		t.Fatalf("Bogota day = %s, want 2026-10-30", got)
	}
	for _, zone := range []string{"", "Not/AZone"} {
		if got := (recurringTemplateRef{Timezone: zone}).companyDay(now).Format(time.DateOnly); got != "2026-10-30" {
			t.Fatalf("zone %q day = %s, want the UTC day", zone, got)
		}
	}
}

func recurringTestDay(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRecurringScheduleAnchor(t *testing.T) {
	tests := []struct {
		name, next, journal, previous string
		stored, want                  int
	}{
		{"the journal's day, clamped by February", "2026-02-28", "2026-01-30", "", 0, 30},
		{"a month end stays one", "2026-02-28", "2026-01-31", "", 0, 31},
		{"another day than the journal's", "2026-02-15", "2026-01-30", "", 0, 15},
		{"from February to an ordinary day", "2026-03-28", "2026-02-28", "", 0, 28},
		{"an unchanged date keeps its anchor", "2026-02-28", "2026-01-10", "2026-02-28", 29, 29},
		{"a moved date drops the anchor it had", "2026-04-28", "2026-01-10", "2026-03-30", 30, 28},
		{"a moved date in February is not the old anchor", "2027-02-28", "2026-01-10", "2027-01-30", 30, 31},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var previous *time.Time
			if tt.previous != "" {
				d := recurringTestDay(t, tt.previous)
				previous = &d
			}
			if got := RecurringScheduleAnchor(recurringTestDay(t, tt.next), recurringTestDay(t, tt.journal), previous, tt.stored); got != tt.want {
				t.Fatalf("anchor = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRecurringReversalDay(t *testing.T) {
	tests := []struct{ name, journal, reverseOn, period, want string }{
		{"the first of the next month", "2026-01-31", "2026-02-01", "2026-02-28", "2026-03-01"},
		{"from mid-month to the first", "2026-01-15", "2026-02-01", "2026-12-15", "2027-01-01"},
		{"a month end stays one", "2026-01-15", "2026-01-31", "2026-02-15", "2026-02-28"},
		{"never on the copy's own date", "2026-01-30", "2026-01-31", "2026-02-28", "2026-03-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := recurringReversalDay(recurringTestDay(t, tt.journal), recurringTestDay(t, tt.reverseOn), recurringTestDay(t, tt.period))
			if got.Format(time.DateOnly) != tt.want {
				t.Fatalf("reversal day = %s, want %s", got.Format(time.DateOnly), tt.want)
			}
		})
	}
}
