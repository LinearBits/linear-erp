package service

import (
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

func rosterDay(s string) time.Time {
	t, err := time.Parse(isoDay, s)
	if err != nil {
		panic(err)
	}
	return t
}

func shift(id, employee, start, end string) WorkShift {
	return WorkShift{ID: id, EmployeeID: employee, Start: at(start), End: at(end)}
}

func rulesOf(vs []Violation) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Rule + "@" + v.Day
	}
	return out
}

func only(t *testing.T, vs []Violation, rule string) Violation {
	t.Helper()
	var found []Violation
	for _, v := range vs {
		if v.Rule == rule {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s breaches = %d (%v), want 1", rule, len(found), rulesOf(vs))
	}
	return found[0]
}

// 2026-09-07 is a Monday.

func TestCheckRosterRest(t *testing.T) {
	rules := LaborRules{MinRestHours: 11}
	// A late shift, then an early one 9 hours later.
	got := CheckRoster([]WorkShift{
		shift("early", "amira", "2026-09-08 07:00", "2026-09-08 15:00"),
		shift("late", "amira", "2026-09-07 14:00", "2026-09-07 22:00"),
	}, nil, rules, time.UTC)
	v := only(t, got, RuleRest)
	if v.EmployeeID != "amira" || v.Day != "2026-09-08" || v.Measured != 9 || v.Limit != 11 ||
		strings.Join(v.ShiftIDs, ",") != "late,early" || !strings.Contains(v.Message, "9 hours of rest") {
		t.Fatalf("rest breach = %+v", v)
	}

	// Exactly the minimum is enough; a split shift on one day is not a rest breach.
	ok := CheckRoster([]WorkShift{
		shift("a", "amira", "2026-09-07 08:00", "2026-09-07 12:00"),
		shift("b", "amira", "2026-09-07 13:00", "2026-09-07 20:00"),
		shift("c", "amira", "2026-09-08 07:00", "2026-09-08 15:00"),
	}, nil, rules, time.UTC)
	if len(ok) != 0 {
		t.Fatalf("breaches = %v, want none (11 hours of rest, and a split shift)", rulesOf(ok))
	}

	// A night shift followed by a morning shift the day it ends.
	night := CheckRoster([]WorkShift{
		shift("night", "amira", "2026-09-07 22:00", "2026-09-08 06:00"),
		shift("morning", "amira", "2026-09-08 09:00", "2026-09-08 13:00"),
	}, nil, rules, time.UTC)
	if v := only(t, night, RuleRest); v.Measured != 3 {
		t.Fatalf("rest after the night shift = %v, want 3", v.Measured)
	}

	// Overlapping shifts on Day 1: the shorter shift finishing earlier must not
	// mask the late-ending shift from Day 1.
	overlap := CheckRoster([]WorkShift{
		shift("long", "amira", "2026-09-07 08:00", "2026-09-07 23:00"),
		shift("short", "amira", "2026-09-07 09:00", "2026-09-07 13:00"),
		shift("next", "amira", "2026-09-08 07:00", "2026-09-08 15:00"),
	}, nil, rules, time.UTC)
	if v := only(t, overlap, RuleRest); v.Measured != 8 || strings.Join(v.ShiftIDs, ",") != "long,next" {
		t.Fatalf("overlapping rest breach = %+v, want 8h between long and next", v)
	}
}

func TestCheckRosterDaysFollowTheRosterTimezone(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no timezone database")
	}
	// 21:30 and 23:00 UTC are 00:30 and 02:00 the next day in Cairo (UTC+3 in
	// September): all 11 hours fall on one day there.
	shifts := []WorkShift{
		shift("a", "amira", "2026-09-07 21:30", "2026-09-07 22:30"),
		shift("b", "amira", "2026-09-07 23:00", "2026-09-08 09:00"),
	}
	rules := LaborRules{MinRestHours: 11, MaxDailyHours: 10}
	local := CheckRoster(shifts, nil, rules, cairo)
	if v := only(t, local, RuleDailyHours); v.Day != "2026-09-08" || v.Measured != 11 {
		t.Fatalf("Cairo = %v, want one 11-hour day on the 8th", rulesOf(local))
	}
	// UTC splits the second shift at midnight, leaving each day within its limit.
	utc := CheckRoster(shifts, nil, rules, time.UTC)
	if len(utc) != 0 {
		t.Fatalf("UTC = %v, want no breach", rulesOf(utc))
	}
}

func TestCheckRoster_OvernightTimeCountsOnFollowingDay(t *testing.T) {
	shifts := []WorkShift{
		shift("night", "amira", "2026-09-07 22:00", "2026-09-08 06:00"),
		shift("next", "amira", "2026-09-08 09:00", "2026-09-08 16:00"),
	}
	v := only(t, CheckRoster(shifts, nil, LaborRules{MaxDailyHours: 12}, time.UTC), RuleDailyHours)
	if v.Day != "2026-09-08" || v.Measured != 13 || strings.Join(v.ShiftIDs, ",") != "night,next" {
		t.Fatalf("daily breach = %+v, want 13 hours on the 8th", v)
	}

	v = only(t, CheckRoster(shifts[:1], nil, LaborRules{MaxConsecutiveDays: 1}, time.UTC), RuleConsecutiveDays)
	if v.Day != "2026-09-08" || v.Measured != 2 {
		t.Fatalf("consecutive breach = %+v, want two worked days", v)
	}
}

func TestCheckRoster_SplitsAtTheStartOfADayWithoutMidnight(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	shifts := []WorkShift{shift("night", "amira", "2026-09-06 03:00", "2026-09-06 07:00")}
	v := only(t, CheckRoster(shifts, nil, LaborRules{MaxDailyHours: 2}, santiago), RuleDailyHours)
	if v.Day != "2026-09-06" || v.Measured != 3 {
		t.Fatalf("daily breach = %+v, want three hours after the timezone change", v)
	}
}

func TestCheckRosterDailyHours(t *testing.T) {
	got := CheckRoster([]WorkShift{
		shift("a", "omar", "2026-09-07 06:00", "2026-09-07 13:00"),
		shift("b", "omar", "2026-09-07 14:00", "2026-09-07 20:30"),
		shift("c", "omar", "2026-09-09 08:00", "2026-09-09 20:00"),
	}, nil, LaborRules{MaxDailyHours: 12}, time.UTC)
	v := only(t, got, RuleDailyHours)
	if v.Day != "2026-09-07" || v.Measured != 13.5 || strings.Join(v.ShiftIDs, ",") != "a,b" {
		t.Fatalf("daily breach = %+v (exactly 12 hours on the 9th is allowed)", v)
	}
}

func TestCheckRosterWeeklyHours(t *testing.T) {
	var shifts []WorkShift
	// Monday to Friday, 10 hours a day: 50 hours.
	for i, day := range []string{"07", "08", "09", "10", "11"} {
		shifts = append(shifts, shift(string(rune('a'+i)), "omar", "2026-09-"+day+" 08:00", "2026-09-"+day+" 18:00"))
	}
	got := CheckRoster(shifts, nil, LaborRules{MaxWeeklyHours: 48}, time.UTC)
	v := only(t, got, RuleWeeklyHours)
	if v.Day != "2026-09-07" || v.Measured != 50 || len(v.ShiftIDs) != 5 {
		t.Fatalf("weekly breach = %+v", v)
	}

	// A Sunday night shift is split at midnight: 46 + 2 hours stay in the
	// first week, the other 6 open the next.
	shifts[4] = shift("e", "omar", "2026-09-11 08:00", "2026-09-11 14:00")
	shifts = append(shifts, shift("night", "omar", "2026-09-13 22:00", "2026-09-14 06:00"))
	if got := CheckRoster(shifts, nil, LaborRules{MaxWeeklyHours: 48}, time.UTC); len(got) != 0 {
		t.Fatalf("breaches = %+v, want none: 48 hours fall in the first week", got)
	}
	if got := CheckRoster(shifts, nil, LaborRules{MaxWeeklyHours: 47}, time.UTC); only(t, got, RuleWeeklyHours).Measured != 48 {
		t.Fatalf("breaches = %+v, want 48 hours against 47", got)
	}
}

func TestCheckRosterConsecutiveDays(t *testing.T) {
	var shifts []WorkShift
	for d := 7; d <= 14; d++ { // eight days in a row
		day := time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC).Format(isoDay)
		shifts = append(shifts, shift("s"+day[8:], "sara", day+" 09:00", day+" 13:00"))
	}
	shifts = append(shifts, shift("after", "sara", "2026-09-16 09:00", "2026-09-16 13:00")) // after a day off
	got := CheckRoster(shifts, nil, LaborRules{MaxConsecutiveDays: 6}, time.UTC)
	v := only(t, got, RuleConsecutiveDays)
	// One breach for the run: reported on the seventh day, counting all eight.
	if v.Day != "2026-09-13" || v.Measured != 8 || v.Limit != 6 || len(v.ShiftIDs) != 8 || !strings.Contains(v.Message, "8 days in a row up to 2026-09-14") {
		t.Fatalf("consecutive breach = %+v", v)
	}
	if got := CheckRoster(shifts[:6], nil, LaborRules{MaxConsecutiveDays: 6}, time.UTC); len(got) != 0 {
		t.Fatalf("six days in a row are allowed, got %v", rulesOf(got))
	}
}

func TestCheckRosterLeave(t *testing.T) {
	leave := []LeaveSpan{{EmployeeID: "sara", Start: rosterDay("2026-09-08"), End: rosterDay("2026-09-09")}}
	got := CheckRoster([]WorkShift{
		shift("before", "sara", "2026-09-07 16:00", "2026-09-08 00:00"), // ends at midnight: clear
		shift("into", "sara", "2026-09-07 20:00", "2026-09-08 02:00"),   // runs into the leave
		shift("during", "sara", "2026-09-09 09:00", "2026-09-09 17:00"),
		shift("after", "sara", "2026-09-10 09:00", "2026-09-10 17:00"),
		shift("other", "omar", "2026-09-08 09:00", "2026-09-08 17:00"), // someone else's leave
	}, leave, LaborRules{}, time.UTC)
	var ids []string
	for _, v := range got {
		if v.Rule != RuleLeave || v.EmployeeID != "sara" {
			t.Fatalf("unexpected breach %+v", v)
		}
		ids = append(ids, v.ShiftIDs...)
		if v.ShiftIDs[0] == "into" && v.Day != "2026-09-08" {
			t.Fatalf("overnight conflict appears on %s, want the first day of leave", v.Day)
		}
	}
	if strings.Join(ids, ",") != "into,during" {
		t.Fatalf("shifts on leave = %v, want into and during", ids)
	}
}

func TestCheckRosterOrdersByEmployeeThenDay(t *testing.T) {
	rules := DefaultLaborRules()
	if rules != (LaborRules{MinRestHours: 11, MaxDailyHours: 12, MaxWeeklyHours: 48, MaxConsecutiveDays: 6}) {
		t.Fatalf("defaults = %+v", rules)
	}
	got := CheckRoster([]WorkShift{
		shift("z2", "zed", "2026-09-09 06:00", "2026-09-09 20:00"),
		shift("z1", "zed", "2026-09-08 14:00", "2026-09-08 23:00"),
		shift("a1", "amy", "2026-09-10 06:00", "2026-09-10 19:00"),
	}, nil, rules, nil)
	want := []string{"daily_hours@2026-09-10", "daily_hours@2026-09-09", "rest@2026-09-09"}
	if strings.Join(rulesOf(got), " ") != strings.Join(want, " ") {
		t.Fatalf("breaches = %v, want %v", rulesOf(got), want)
	}
	if got[0].EmployeeID != "amy" || got[1].EmployeeID != "zed" {
		t.Fatalf("employees = %s, %s; want amy before zed", got[0].EmployeeID, got[1].EmployeeID)
	}
	if got := CheckRoster(nil, nil, rules, time.UTC); got != nil {
		t.Fatalf("an empty roster has no breaches, got %v", got)
	}
}
