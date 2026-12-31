package service

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// June 2026 with Friday and Saturday off: the 1st is a Monday, and the 17th, a
// Wednesday, is a public holiday here.
func overtimeSettings() hrsettings.Settings {
	s := hrsettings.Defaults()
	s.OvertimeEnabled, s.OvertimeAfterHours, s.OvertimeMultiplier = true, 8, 1.5
	return s
}

func rulesFor(s hrsettings.Settings) overtimeRules {
	return overtimeRules{settings: s, calendar: workCalendar{Weekend: defaultWeekend, Holidays: map[time.Time]bool{day(2026, 6, 17): true}}}
}

func hoursByKind(worked []workedHours) map[hourKind]float64 {
	out := map[hourKind]float64{}
	for _, w := range worked {
		out[w.kind] += w.hours
	}
	return out
}

func TestEachHourIsOneKind(t *testing.T) {
	const (
		tuesday   = 2
		friday    = 5
		wednesday = 17
	)
	for name, c := range map[string]struct {
		day    int
		set    func(*hrsettings.Settings)
		hours  float64
		before float64 // normal hours already worked in the week
		want   map[hourKind]float64
	}{
		"overtime off":                        {tuesday, func(s *hrsettings.Settings) { s.OvertimeEnabled = false }, 12, 0, map[hourKind]float64{normalHours: 12}},
		"over the day's limit":                {tuesday, func(*hrsettings.Settings) {}, 10, 0, map[hourKind]float64{normalHours: 8, overtimeHours: 2}},
		"over the week's limit":               {tuesday, func(s *hrsettings.Settings) { s.OvertimeWeeklyAfter = 48 }, 8, 44, map[hourKind]float64{normalHours: 4, overtimeHours: 4}},
		"over both limits is counted once":    {tuesday, func(s *hrsettings.Settings) { s.OvertimeWeeklyAfter = 48 }, 10, 44, map[hourKind]float64{normalHours: 4, overtimeHours: 6}},
		"a day off without its own rate":      {friday, func(*hrsettings.Settings) {}, 10, 0, map[hourKind]float64{normalHours: 8, overtimeHours: 2}},
		"a day off, every hour at its rate":   {friday, func(s *hrsettings.Settings) { s.OvertimeRestDayMultiplier = 2 }, 10, 44, map[hourKind]float64{restDayHours: 10}},
		"a public holiday":                    {wednesday, func(s *hrsettings.Settings) { s.OvertimeHolidayMultiplier = 3 }, 10, 44, map[hourKind]float64{holidayHours: 10}},
		"a holiday without its own rate":      {wednesday, func(s *hrsettings.Settings) { s.OvertimeRestDayMultiplier = 2 }, 10, 0, map[hourKind]float64{normalHours: 8, overtimeHours: 2}},
		"rates of days off need overtime on":  {friday, func(s *hrsettings.Settings) { s.OvertimeEnabled, s.OvertimeRestDayMultiplier = false, 2 }, 10, 0, map[hourKind]float64{normalHours: 10}},
		"the week is full: all of it is over": {tuesday, func(s *hrsettings.Settings) { s.OvertimeWeeklyAfter = 40 }, 6, 45, map[hourKind]float64{normalHours: 0, overtimeHours: 6}},
	} {
		t.Run(name, func(t *testing.T) {
			s := overtimeSettings()
			c.set(&s)
			rules, week := rulesFor(s), c.before
			got := hoursByKind(rules.split(day(2026, 6, c.day), c.hours, rules.limitOf(nil), &week))
			for _, kind := range []hourKind{normalHours, overtimeHours, restDayHours, holidayHours} {
				if got[kind] != c.want[kind] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
}

func TestAHolidayOnADayOffIsAHoliday(t *testing.T) {
	s := overtimeSettings()
	s.OvertimeRestDayMultiplier, s.OvertimeHolidayMultiplier = 2, 3
	rules := rulesFor(s)
	rules.calendar.Holidays[day(2026, 6, 19)] = true // a Friday
	got := rules.split(day(2026, 6, 19), 5, rules.limitOf(nil), new(float64))
	if len(got) != 1 || got[0].kind != holidayHours || got[0].multiplier != 3 {
		t.Fatalf("got %+v", got)
	}
}

// The week starts after the days off, and days an earlier run paid fill it
// first.
func TestWeeklyOvertimeAcrossRuns(t *testing.T) {
	s := overtimeSettings()
	s.OvertimeAfterHours, s.OvertimeWeeklyAfter = 24, 40
	rules := rulesFor(s)
	if got := rules.calendar.WeekStart(day(2026, 6, 6)); !got.Equal(day(2026, 5, 31)) { // Saturday belongs to the week of Sunday 31 May
		t.Fatalf("week of Saturday 6 June starts %v", got)
	}
	limit := rules.limitOf(nil)
	at := func(hours float64, days ...int) map[time.Time]daySheet {
		out := map[time.Time]daySheet{}
		for _, d := range days {
			out[day(2026, 6, d)] = daySheet{hours: hours, limit: limit}
		}
		return out
	}
	// 1–4 June: 36 h, paid. Then 9 h on Saturday the 6th, and Sunday the 7th
	// starts a new week.
	got := rules.classify(at(9, 6, 7), at(9, 1, 2, 3, 4))
	if kinds := hoursByKind(got); kinds[normalHours] != 4+9 || kinds[overtimeHours] != 5 {
		t.Fatalf("kinds = %v (%+v)", kinds, got)
	}
}

func TestTheTimesheetRuleSetsLimitAndRate(t *testing.T) {
	s := overtimeSettings()
	sheet := func(after, times float64) map[string]any {
		return map[string]any{"raw_payload": map[string]any{"overtime_policy": map[string]any{"overtime_threshold_hours": after, "overtime_multiplier": times}}}
	}
	if got := rulesFor(s).limitOf(sheet(6, 2)); *got.daily != 8 || got.multiplier != 1.5 {
		t.Fatalf("the rule is not asked for: %+v", got)
	}
	s.OvertimeTimesheetRule = true
	rules := rulesFor(s)
	if got := rules.limitOf(sheet(6, 2)); *got.daily != 6 || got.weekly != nil || got.multiplier != 2 {
		t.Fatalf("a limit of 6 h is a day's: %+v", got)
	}
	if got := rules.limitOf(sheet(40, 1.25)); got.daily != nil || *got.weekly != 40 || got.multiplier != 1.25 {
		t.Fatalf("a limit of 40 h is a week's: %+v", got)
	}
	if got := rules.limitOf(map[string]any{}); *got.daily != 8 || got.multiplier != 1.5 {
		t.Fatalf("a timesheet the rule did not decide keeps the settings: %+v", got)
	}
	// Negative, NaN, or Inf threshold hours fall back to settings instead of producing negative normal hours.
	for _, bad := range []float64{-2, math.NaN(), math.Inf(1)} {
		got := rules.limitOf(sheet(bad, 2))
		if got.daily == nil || *got.daily != 8 || got.multiplier != 1.5 {
			t.Fatalf("bad threshold %v was accepted: %+v", bad, got)
		}
	}
}

// A rule of the company's own decides day by day: a public holiday paid double
// leaves the other days of the timesheet at theirs.
func TestTheTimesheetRuleSetsTheLimitOfADay(t *testing.T) {
	s := overtimeSettings()
	s.OvertimeTimesheetRule = true
	rules := rulesFor(s)
	of := func(after, times float64) map[string]any {
		return map[string]any{"overtime_threshold_hours": after, "overtime_multiplier": times}
	}
	limit := rules.limitOf(map[string]any{"raw_payload": map[string]any{"overtime_policy": map[string]any{
		"requires_approval": true, "days": map[string]any{
			"2026-06-15": of(6, 1.25), "2026-06-17": of(0, 2),
			"2026-06-22": map[string]any{"overtime_threshold_hours": 7.0}, "2026-06-23": map[string]any{"overtime_multiplier": 2.0},
		},
	}}})
	got := rules.classify(map[time.Time]daySheet{
		day(2026, 6, 15): {hours: 10, limit: limit},
		day(2026, 6, 16): {hours: 10, limit: limit}, // not decided: the settings say 8 h
		day(2026, 6, 17): {hours: 5, limit: limit},
		day(2026, 6, 22): {hours: 9, limit: limit}, // no rate: the settings say 1.5
		day(2026, 6, 23): {hours: 3, limit: limit}, // no hours: from the first one
	}, nil)
	want := []workedHours{
		{day: day(2026, 6, 15), hours: 6, multiplier: 1}, {day: day(2026, 6, 15), hours: 4, kind: overtimeHours, multiplier: 1.25},
		{day: day(2026, 6, 16), hours: 8, multiplier: 1}, {day: day(2026, 6, 16), hours: 2, kind: overtimeHours, multiplier: 1.5},
		{day: day(2026, 6, 17), hours: 0, multiplier: 1}, {day: day(2026, 6, 17), hours: 5, kind: overtimeHours, multiplier: 2},
		{day: day(2026, 6, 22), hours: 7, multiplier: 1}, {day: day(2026, 6, 22), hours: 2, kind: overtimeHours, multiplier: 1.5},
		{day: day(2026, 6, 23), hours: 0, multiplier: 1}, {day: day(2026, 6, 23), hours: 3, kind: overtimeHours, multiplier: 2},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func salariedOvertimeSettings() hrsettings.Settings {
	s := overtimeSettings()
	s.OvertimeSalariedFrom, s.OvertimeMonthHours = day(2026, 6, 10), 200
	return s
}

// Salaried staff keep their salary and get the extra hours on top, from the day
// the company set.
func TestSalariedOvertimeFromItsDay(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = inListFilter
	staff := []map[string]any{
		{"id": "s1", "salary": 4000.0, "employment_status": "active"},
		{"id": "s2", "salary": 4000.0, "employment_status": "active", "overtime_pay": "none"},
		{"id": "s3", "salary": 48000.0, "salary_type": "annual", "employment_status": "active"},
	}
	for _, emp := range []string{"s1", "s2", "s3"} {
		repo.Seed("Timesheet", map[string]any{"id": "ts-" + emp, "company_id": "c1", "tenant_id": "t1", "employee_id": emp, "status": "approved", "period_start": "2026-06-01", "period_end": "2026-06-30"})
		for _, date := range []string{"2026-06-09", "2026-06-10", "2026-06-11"} {
			hours := 11.0
			if date == "2026-06-11" {
				hours = 7
			}
			repo.Seed("TimesheetEntry", map[string]any{"id": emp + date, "timesheet_id": "ts-" + emp, "employee_id": emp, "company_id": "c1", "tenant_id": "t1", "work_date": date, "hours": hours})
		}
	}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	off, err := approvedTimesheetHours(t.Context(), crud.NewCRUDPort(repo), "t1", "c1", period, staff, overtimeSettings(), nil)
	if err != nil || len(off.worked) != 0 || len(off.entries) != 0 {
		t.Fatalf("off: %+v (%v)", off, err)
	}
	settings := salariedOvertimeSettings()
	hours, err := approvedTimesheetHours(t.Context(), crud.NewCRUDPort(repo), "t1", "c1", period, staff, settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(hours.entries["s1"]) != 2 || len(hours.entries["s2"]) != 0 {
		t.Fatalf("the run takes the days from the 10th on, of staff paid overtime: %+v", hours.entries)
	}
	previews, _ := mustPreviews(t, staff, nil, payrollInputs{decimals: 2, settings: settings, worked: hours.worked}, period)
	// 3 h over 8 on the 10th, at 4,000 / 200 = 20 an hour, times 1.5.
	for i, want := range []float64{90, 0, 90} {
		if p := previews[i]; p.Base != 4000 || p.Earnings != want || p.Gross != 4000+want {
			t.Fatalf("%s: base %v earnings %v gross %v, want %v on top", p.EmployeeID, p.Base, p.Earnings, p.Gross, want)
		}
	}
	if name := previews[0].Lines[1].Name; name != "Overtime (3 h at 1.5×)" {
		t.Fatalf("line = %q", name)
	}
}

func TestSalariedOvertimeOfALeaverPaidElsewhere(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "s1", "salary": 4000.0, "employment_status": "terminated", "termination_date": "2026-06-20"}}
	comps := []map[string]any{{"id": "c", "name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 100.0, "is_active": true}}
	in := payrollInputs{decimals: 2, settings: salariedOvertimeSettings(), paidElsewhere: map[string]otherSalary{"s1": {run: "FP-1"}},
		worked: map[string][]workedHours{"s1": {{day: day(2026, 6, 15), hours: 8, multiplier: 1}, {day: day(2026, 6, 15), hours: 2, kind: overtimeHours, multiplier: 1.5}}}}
	previews, _ := mustPreviews(t, emps, comps, in, period)
	if len(previews) != 1 || previews[0].Gross != 60 {
		t.Fatalf("overtime approved after the final pay is paid alone: %+v", previews)
	}
	in.worked = map[string][]workedHours{"s1": {{day: day(2026, 6, 15), hours: 8, multiplier: 1}}}
	if previews, skipped := mustPreviews(t, emps, comps, in, period); len(previews) != 0 || len(skipped) != 1 {
		t.Fatalf("a normal day pays nothing more: %+v %+v", previews, skipped)
	}
}

func TestHourlyWorkOnADayOffAndAHoliday(t *testing.T) {
	s := overtimeSettings()
	s.OvertimeRestDayMultiplier, s.OvertimeHolidayMultiplier = 2, 3
	rules := rulesFor(s)
	worked := rules.classify(map[time.Time]daySheet{
		day(2026, 6, 2):  {hours: 10, limit: rules.limitOf(nil)},
		day(2026, 6, 5):  {hours: 4, limit: rules.limitOf(nil)},
		day(2026, 6, 17): {hours: 5, limit: rules.limitOf(nil)},
	}, nil)
	emps := []map[string]any{{"id": "h1", "salary_type": "hourly", "hourly_rate": 10.0, "employment_status": "active"}}
	previews, _ := mustPreviews(t, emps, nil, payrollInputs{decimals: 2, settings: s, worked: map[string][]workedHours{"h1": worked}}, mustPeriod(t, "2026-06-01", "2026-06-30"))
	p := previews[0]
	if p.Base != 80 || p.Earnings != 30+80+150 || p.Gross != 340 || len(p.Lines) != 4 {
		t.Fatalf("payslip = base %v earnings %v gross %v lines %+v", p.Base, p.Earnings, p.Gross, p.Lines)
	}
}
