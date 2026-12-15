package execution

import (
	"strings"
	"testing"
	"time"
)

func TestParseCron_ValidExpressions(t *testing.T) {
	cases := []string{
		"* * * * *",
		"0 9 * * 1-5",
		"*/15 * * * *",
		"0 0 1 * *",
		"30 8 15 6 *",
		"0 12 1-15 * 0,6",
	}
	for _, expr := range cases {
		if _, err := parseCron(expr); err != nil {
			t.Fatalf("parseCron(%q): %v", expr, err)
		}
	}
}

func TestParseCron_InvalidFieldCount(t *testing.T) {
	if _, err := parseCron("* * *"); err == nil {
		t.Fatal("expected error for 3 fields")
	}
}

func TestParseCronField_RangesAndSteps(t *testing.T) {
	got, err := parseCronField("1-5/2", cronMinute)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{1, 3, 5}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i, v := range want {
		if got[i] != v {
			t.Fatalf("index %d: got %d want %d", i, got[i], v)
		}
	}
}

func TestParseCronField_Invalid(t *testing.T) {
	invalid := []string{"*/0", "abc", "70", "1-2-3", "1-100"}
	for _, field := range invalid {
		if _, err := parseCronField(field, cronMinute); err == nil {
			t.Fatalf("expected error for %q", field)
		}
	}
}

func TestCronSchedule_NextRunEveryMinute(t *testing.T) {
	cs, err := parseCron("* * * * *")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2024, 6, 15, 10, 30, 45, 0, time.UTC)
	next, err := cs.nextRun(from)
	if err != nil {
		t.Fatal(err)
	}
	if next.Minute() != 31 || next.Hour() != 10 {
		t.Fatalf("expected next minute, got %v", next)
	}
}

func TestCronSchedule_NextRunDailyAtNine(t *testing.T) {
	cs, err := parseCron("0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2024, 6, 15, 10, 0, 0, 0, time.UTC)
	next, err := cs.nextRun(from)
	if err != nil {
		t.Fatal(err)
	}
	if next.Day() != 16 || next.Hour() != 9 || next.Minute() != 0 {
		t.Fatalf("expected next day 09:00, got %v", next)
	}
}

func TestCronSchedule_DomDowORSemantics(t *testing.T) {
	// 15th of month OR Saturday (weekday 6)
	cs, err := parseCron("0 9 15 * 6")
	if err != nil {
		t.Fatal(err)
	}
	if cs.domWild || cs.dowWild {
		t.Fatal("both dom and dow should be restricted")
	}
	// Saturday June 1 2024 is not the 15th — should still match via dow.
	from := time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC)
	next, err := cs.nextRun(from)
	if err != nil {
		t.Fatal(err)
	}
	if next.Weekday() != time.Saturday || next.Hour() != 9 {
		t.Fatalf("expected Saturday 09:00, got %v", next)
	}
}

func TestCronSchedule_DSTTransitions(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	cases := []struct {
		name string
		expr string
		from time.Time
		want []time.Time
	}{
		{
			name: "spring-forward: 02:30 runs right after the gap",
			expr: "30 2 * * *",
			from: time.Date(2026, 3, 8, 0, 0, 0, 0, ny),
			want: []time.Time{time.Date(2026, 3, 8, 3, 0, 0, 0, ny), time.Date(2026, 3, 9, 2, 30, 0, 0, ny)},
		},
		{
			name: "fall-back: 01:30 runs once",
			expr: "30 1 * * *",
			from: time.Date(2026, 11, 1, 0, 0, 0, 0, ny),
			want: []time.Time{
				time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC), // 01:30 EDT
				time.Date(2026, 11, 2, 6, 30, 0, 0, time.UTC), // next day 01:30 EST
			},
		},
		{
			name: "fall-back: hourly-wildcard job keeps firing in the repeated hour",
			expr: "30 * * * *",
			from: time.Date(2026, 11, 1, 0, 45, 0, 0, ny),
			want: []time.Time{
				time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC), // 01:30 EDT
				time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC), // 01:30 EST
				time.Date(2026, 11, 1, 7, 30, 0, 0, time.UTC), // 02:30 EST
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs, err := parseCron(tc.expr)
			if err != nil {
				t.Fatal(err)
			}
			from := tc.from
			for i, want := range tc.want {
				got, err := cs.nextRun(from)
				if err != nil {
					t.Fatal(err)
				}
				if !got.Equal(want) {
					t.Fatalf("run %d: got %v, want %v", i, got, want.In(ny))
				}
				from = got
			}
		})
	}
}

// nextRunWithin fails the test when the search for the next run does not
// return: a walk that stops advancing spins in the scheduler's goroutine.
func nextRunWithin(t *testing.T, cs *cronSchedule, from time.Time) time.Time {
	t.Helper()
	type result struct {
		at  time.Time
		err error
	}
	done := make(chan result, 1)
	go func() {
		at, err := cs.nextRun(from)
		done <- result{at, err}
	}()
	select {
	case res := <-done:
		if res.err != nil {
			t.Fatal(res.err)
		}
		return res.at
	case <-time.After(5 * time.Second):
		t.Fatalf("nextRun(%v) did not return", from)
		return time.Time{}
	}
}

// On the day the clock moves back one wall-clock hour happens twice. A job
// that does not run in that hour has to be walked through it: the search used
// to step back to the first occurrence for ever, so every fixed-hour schedule
// in a zone with DST stopped (and spun) after its last run before that day.
func TestCronSchedule_FallBackDayIsWalkedThrough(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	cases := []struct {
		name string
		expr string
		from time.Time
		want []time.Time
	}{
		{
			name: "daily job after the repeated hour",
			expr: "0 9 * * *",
			from: time.Date(2026, 10, 31, 9, 0, 0, 0, ny),
			want: []time.Time{time.Date(2026, 11, 1, 14, 0, 0, 0, time.UTC), time.Date(2026, 11, 2, 14, 0, 0, 0, time.UTC)},
		},
		{
			name: "job in the hour after the repeated one runs once",
			expr: "0 2 * * *",
			from: time.Date(2026, 10, 31, 12, 0, 0, 0, ny),
			want: []time.Time{time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC), time.Date(2026, 11, 2, 7, 0, 0, 0, time.UTC)},
		},
		{
			name: "weekly job on the day itself",
			expr: "30 18 * * 0",
			from: time.Date(2026, 10, 25, 19, 0, 0, 0, ny),
			want: []time.Time{time.Date(2026, 11, 1, 23, 30, 0, 0, time.UTC), time.Date(2026, 11, 8, 23, 30, 0, 0, time.UTC)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cs, err := parseCron(tc.expr)
			if err != nil {
				t.Fatal(err)
			}
			from := tc.from
			for i, want := range tc.want {
				got := nextRunWithin(t, cs, from)
				if !got.Equal(want) {
					t.Fatalf("run %d: got %v, want %v", i, got, want.In(ny))
				}
				from = got
			}
		})
	}
}

// A daily schedule runs once on every day of the year in any zone, whatever
// its DST rules do to the hours around it.
func TestCronSchedule_DailyRunsEveryDayOfTheYear(t *testing.T) {
	for _, zone := range []string{"America/New_York", "Europe/Berlin", "Africa/Cairo", "Asia/Beirut", "Asia/Riyadh", "Asia/Kolkata", "Australia/Sydney"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skip("tzdata unavailable")
		}
		for _, expr := range []string{"0 0 * * *", "0 1 * * *", "30 2 * * *", "0 9 * * *", "59 23 * * *"} {
			cs, err := parseCron(expr)
			if err != nil {
				t.Fatal(err)
			}
			days := make(map[string]int)
			from := time.Date(2025, 12, 31, 12, 0, 0, 0, loc)
			for {
				next := nextRunWithin(t, cs, from)
				if next.Year() > 2026 {
					break
				}
				if next.Year() == 2026 {
					days[next.Format(time.DateOnly)]++
				}
				from = next
			}
			if len(days) != 365 {
				t.Errorf("%s %q: ran on %d days of 2026, want 365", zone, expr, len(days))
			}
			for day, runs := range days {
				if runs != 1 {
					t.Errorf("%s %q: %d runs on %s, want 1", zone, expr, runs, day)
				}
			}
		}
	}
}

// Some zones move the clock forward at midnight (Egypt, Lebanon), so the day
// has no 00:00. A midnight schedule runs at the first instant of that day
// instead of being skipped until the next one.
func TestCronSchedule_MidnightGap(t *testing.T) {
	cases := []struct {
		zone string
		// gapDay is a day whose first hour does not exist in the zone.
		gapDay time.Time
	}{
		{zone: "Africa/Cairo", gapDay: time.Date(2026, 4, 24, 0, 0, 0, 0, time.UTC)},
		{zone: "Asia/Beirut", gapDay: time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.zone, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Skip("tzdata unavailable")
			}
			y, m, d := tc.gapDay.Date()
			dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
			if dayStart.Hour() != 1 {
				t.Skipf("tzdata has no midnight gap on %s", tc.gapDay.Format(time.DateOnly))
			}
			nextDay := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
			for _, expr := range []string{"0 0 * * *", "@daily", "30 0 * * *"} {
				cs, err := parseCron(expr)
				if err != nil {
					t.Fatal(err)
				}
				// From the evening before (the walk reaches the day hour by
				// hour) and from the run of the day before (day by day).
				dayBefore, err := cs.nextRun(dayStart.Add(-36 * time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				for _, from := range []time.Time{dayStart.Add(-30 * time.Minute), dayBefore} {
					got, err := cs.nextRun(from)
					if err != nil {
						t.Fatal(err)
					}
					if !got.Equal(dayStart) {
						t.Fatalf("%q from %v: got %v, want %v", expr, from, got, dayStart)
					}
					// The run is not repeated, and the next day is unaffected.
					after, err := cs.nextRun(got)
					if err != nil {
						t.Fatal(err)
					}
					want := nextDay
					if expr == "30 0 * * *" {
						want = nextDay.Add(30 * time.Minute)
					}
					if !after.Equal(want) {
						t.Fatalf("%q after the gap day: got %v, want %v", expr, after, want)
					}
				}
			}
			// A schedule that also names the first existing hour runs once.
			cs, err := parseCron("0 0,1 * * *")
			if err != nil {
				t.Fatal(err)
			}
			first, err := cs.nextRun(dayStart.Add(-30 * time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			second, err := cs.nextRun(first)
			if err != nil {
				t.Fatal(err)
			}
			if !first.Equal(dayStart) || !second.Equal(nextDay) {
				t.Fatalf("0 0,1: got %v then %v, want %v then %v", first, second, dayStart, nextDay)
			}
		})
	}
}

// The dialect the studio offers must be the dialect the scheduler runs: names,
// 7 for Sunday, "start/step" and the @ macros used to be rejected at run time
// after being accepted at save.
func TestParseCron_Dialect(t *testing.T) {
	ref := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC) // a Sunday
	cases := []struct {
		name string
		expr string
		want []time.Time
	}{
		{"weekday name", "0 9 * * MON", []time.Time{time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)}},
		{"weekday name range, lower case", "0 9 * * mon-fri", []time.Time{
			time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC), time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC),
		}},
		{"7 is Sunday", "0 9 * * 7", []time.Time{time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)}},
		{"0 is Sunday", "0 9 * * 0", []time.Time{time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)}},
		{"range ending on 7 includes Sunday", "0 9 * * 6-7", []time.Time{
			time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC), time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC),
		}},
		{"month name", "0 0 1 JAN *", []time.Time{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}},
		{"start/step", "5/15 * * * *", []time.Time{
			time.Date(2026, 10, 4, 12, 5, 0, 0, time.UTC), time.Date(2026, 10, 4, 12, 20, 0, 0, time.UTC),
			time.Date(2026, 10, 4, 12, 35, 0, 0, time.UTC), time.Date(2026, 10, 4, 12, 50, 0, 0, time.UTC),
			time.Date(2026, 10, 4, 13, 5, 0, 0, time.UTC),
		}},
		{"@hourly", "@hourly", []time.Time{time.Date(2026, 10, 4, 13, 0, 0, 0, time.UTC)}},
		{"@daily", "@daily", []time.Time{time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)}},
		{"@weekly", "@weekly", []time.Time{time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)}},
		{"@monthly", "@monthly", []time.Time{time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}},
		{"@yearly", "@YEARLY", []time.Time{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}},
		{"leap day is further than a year away", "0 0 29 2 *", []time.Time{time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NextCronRuns(tc.expr, time.UTC, ref, len(tc.want))
			if err != nil {
				t.Fatalf("NextCronRuns(%q): %v", tc.expr, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d runs, want %d: %v", len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if !got[i].Equal(tc.want[i]) {
					t.Fatalf("run %d = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// Save validation calls ValidateCron, so everything the scheduler cannot run
// must fail here with a message that names the field.
func TestValidateCron(t *testing.T) {
	valid := []string{"* * * * *", "0 9 * * 1-5", "*/15 * * * *", "0 9 * * MON-FRI", "0 9 * * 7", "5/15 * * * *", "@daily", "0 0 29 2 *"}
	for _, expr := range valid {
		if err := ValidateCron(expr); err != nil {
			t.Errorf("ValidateCron(%q) = %v, want nil", expr, err)
		}
	}
	invalid := []struct {
		expr      string
		wantInErr string
	}{
		{"61 * * * *", "minute"},
		{"0 25 * * *", "hour"},
		{"0 9 32 * *", "day-of-month"},
		{"0 9 * 13 *", "month"},
		{"0 9 * * 8", "day-of-week"},
		{"0 9 * * FUNDAY", "day-of-week"},
		{"0 9 * * FRI-MON", "day-of-week"},
		{"*/0 * * * *", "minute"},
		{"0 9 * *", "5 fields"},
		{"0 9 * * 1 2026", "5 fields"},
		{"@fortnightly", "5 fields"},
		{"0 0 31 2 *", "never runs"},
	}
	for _, tc := range invalid {
		err := ValidateCron(tc.expr)
		if err == nil {
			t.Errorf("ValidateCron(%q) = nil, want an error", tc.expr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantInErr) {
			t.Errorf("ValidateCron(%q) = %q, want it to mention %q", tc.expr, err, tc.wantInErr)
		}
	}
}

func TestNextCronRuns_EvaluatesInTheGivenTimezone(t *testing.T) {
	riyadh, err := ScheduleLocation("Asia/Riyadh")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	from := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	runs, err := NextCronRuns("0 9 * * *", riyadh, from, 2)
	if err != nil {
		t.Fatal(err)
	}
	// 09:00 Riyadh is 06:00 UTC all year.
	if len(runs) != 2 || !runs[0].Equal(time.Date(2026, 10, 5, 6, 0, 0, 0, time.UTC)) || !runs[1].Equal(time.Date(2026, 10, 6, 6, 0, 0, 0, time.UTC)) {
		t.Fatalf("runs = %v", runs)
	}
	if runs[0].Location().String() != "Asia/Riyadh" {
		t.Fatalf("runs are reported in %s, want the schedule's zone", runs[0].Location())
	}
}

func TestNextCronRuns_ClampsCount(t *testing.T) {
	runs, err := NextCronRuns("* * * * *", time.UTC, time.Now(), 10_000)
	if err != nil || len(runs) != MaxCronPreviewRuns {
		t.Fatalf("len=%d err=%v, want %d runs", len(runs), err, MaxCronPreviewRuns)
	}
	runs, err = NextCronRuns("* * * * *", time.UTC, time.Now(), 0)
	if err != nil || len(runs) != 1 {
		t.Fatalf("len=%d err=%v, want 1 run for a non-positive count", len(runs), err)
	}
}

func TestScheduleLocation(t *testing.T) {
	if loc, err := ScheduleLocation("  "); err != nil || loc != time.UTC {
		t.Fatalf("empty zone = %v, %v; want UTC", loc, err)
	}
	if _, err := ScheduleLocation("Mars/Olympus_Mons"); err == nil || !strings.Contains(err.Error(), "Mars/Olympus_Mons") {
		t.Fatalf("unknown zone error = %v, want it to name the zone", err)
	}
}
