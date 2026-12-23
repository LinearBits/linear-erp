package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
)

func TestMinutesLate(t *testing.T) {
	s := hrsettings.Defaults()
	s.WorkdayStart, s.LateGraceMinutes = "09:00", 10
	cairo := time.FixedZone("Cairo", 3*3600)
	at := func(h, m int) time.Time { return time.Date(2026, 6, 2, h, m, 0, 0, cairo) }
	shift := at(14, 0)
	for name, c := range map[string]struct {
		in    time.Time
		shift *time.Time
		want  int
	}{
		"within the grace":             {at(9, 10), nil, 0},
		"after it, from the start":     {at(9, 25), nil, 25},
		"on time for a later shift":    {at(14, 5), &shift, 0},
		"late for a later shift":       {at(14, 40), &shift, 40},
		"early":                        {at(8, 30), nil, 0},
		"part of a minute is not one":  {at(9, 25).Add(40 * time.Second), nil, 25},
		"a clock-in in another zone":   {at(9, 25).UTC(), nil, 25},
		"before the shift of that day": {at(9, 25), &shift, 0},
	} {
		if got := minutesLate(day(2026, 6, 2), c.in, c.shift, cairo, s); got != c.want {
			t.Errorf("%s: %d minutes, want %d", name, got, c.want)
		}
	}
	s.WorkdayStart = ""
	if got := minutesLate(day(2026, 6, 2), at(12, 0), nil, cairo, s); got != 0 {
		t.Errorf("no start of the day: %d", got)
	}
}

func TestLatePay(t *testing.T) {
	s := hrsettings.Defaults()
	s.StandardDailyHours = 8
	if got := latePay(160, 30, s); got != 10 {
		t.Errorf("30 of 480 minutes of 160 = %v, want 10", got)
	}
	if got := latePay(160, 700, s); got != 160 {
		t.Errorf("never more than the day: %v", got)
	}
	s.LateDeductionSteps = []hrsettings.LateStep{{FromMinutes: 15, DayPercent: 25}, {FromMinutes: 60, DayPercent: 50}}
	for minutes, want := range map[int]float64{10: 0, 15: 40, 59: 40, 60: 80, 500: 80} {
		if got := latePay(160, minutes, s); got != want {
			t.Errorf("%d minutes = %v, want %v", minutes, got, want)
		}
	}
}

// June 2026 has 22 working days with Friday and Saturday off: a salary of
// 4,400 is 200 a day.
func attendanceInputs(s hrsettings.Settings, leave approvedLeave, missed map[time.Time]missedDay) payrollInputs {
	cal := workCalendar{Weekend: defaultWeekend}
	leave.addMissedTime(map[string]map[time.Time]missedDay{"e1": missed}, s, cal)
	return payrollInputs{decimals: 2, settings: s, calendar: cal, unpaidLeave: leave}
}

func TestAbsenceAndLatenessOfSalariedStaff(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "e1", "salary": 4400.0, "employment_status": "active"}}
	missed := map[time.Time]missedDay{
		day(2026, 6, 2):  {absent: true}, // before the setting starts
		day(2026, 6, 9):  {absent: true},
		day(2026, 6, 10): {absent: true},            // on paid leave
		day(2026, 6, 11): {absent: true},            // on unpaid leave
		day(2026, 6, 12): {absent: true},            // a Friday
		day(2026, 6, 14): {late: true, minutes: 30}, // 200 × 30 / 480
		day(2026, 6, 15): {late: true},              // within the grace
	}
	leave := func() approvedLeave {
		return approvedLeave{
			from:     day(2026, 6, 1),
			paid:     map[string]map[time.Time]string{"e1": unpaidDays(day(2026, 6, 10))},
			approved: map[string]map[time.Time]string{"e1": unpaidDays(day(2026, 6, 11))},
		}
	}
	off, _ := mustPreviews(t, emps, nil, attendanceInputs(hrsettings.Defaults(), leave(), missed), june)
	if off[0].UnpaidLeaveDeduction != 200 || len(off[0].LeaveDays) != 1 {
		t.Fatalf("off: only the unpaid leave counts: %+v", off[0])
	}
	s := hrsettings.Defaults()
	s.AbsenceDeductionFrom, s.LateDeductionFrom, s.StandardDailyHours = day(2026, 6, 5), day(2026, 6, 5), 8
	on, _ := mustPreviews(t, emps, nil, attendanceInputs(s, leave(), missed), june)
	p := on[0]
	if p.UnpaidLeaveDeduction != 412.5 || p.UnpaidLeaveDays != 2 || p.Gross != 4400-412.5 || len(p.LeaveDays) != 3 {
		t.Fatalf("payslip = %+v", p)
	}
	reasons := map[string]string{}
	for _, d := range p.LeaveDays {
		reasons[d.Day] = d.Reason
	}
	if reasons["2026-06-09"] != dayAbsent || reasons["2026-06-11"] != dayUnpaidLeave || reasons["2026-06-14"] != dayLate {
		t.Fatalf("reasons = %v", reasons)
	}
	names := ""
	for _, l := range p.Lines[1:] {
		names += l.Name + "|"
	}
	if names != "Unpaid leave (1 day)|Absent (1 day)|Late (once, 30 min)|" {
		t.Fatalf("lines = %s", names)
	}
}

func TestHourlyStaffAreNotDockedForAbsence(t *testing.T) {
	s := hrsettings.Defaults()
	s.AbsenceDeductionFrom, s.LateDeductionFrom = day(2026, 6, 1), day(2026, 6, 1)
	in := attendanceInputs(s, approvedLeave{from: day(2026, 6, 1)}, map[time.Time]missedDay{day(2026, 6, 9): {absent: true}, day(2026, 6, 10): {late: true, minutes: 60}})
	in.worked = normalDays(map[string]float64{"e1": 100})
	got, _ := mustPreviews(t, []map[string]any{{"id": "e1", "salary_type": "hourly", "hourly_rate": 10.0, "employment_status": "active"}}, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if got[0].Gross != 1000 || len(got[0].LeaveDays) != 0 {
		t.Fatalf("payslip = %+v", got[0])
	}
}

// A day that no longer costs a day comes back at what it cost; one that still
// does is not taken again, and turning the settings off changes nothing past.
func TestCorrectedAbsenceComesBack(t *testing.T) {
	july := mustPeriod(t, "2026-07-01", "2026-07-31")
	emps := []map[string]any{{"id": "e1", "salary": 4600.0, "employment_status": "active"}}
	leave := approvedLeave{
		from: day(2026, 6, 1),
		paid: map[string]map[time.Time]string{"e1": unpaidDays(day(2026, 6, 9))}, // sick leave approved afterwards
		deducted: map[string]map[time.Time]deductedLeaveDay{"e1": {
			day(2026, 6, 9):  {id: "sick", amount: 200, reason: dayAbsent},
			day(2026, 6, 10): {id: "gone", amount: 200, reason: dayAbsent},
			day(2026, 6, 14): {id: "late", amount: 12.5, reason: dayLate},
			day(2026, 6, 15): {id: "worked", amount: 12.5, reason: dayLate},
			day(2026, 6, 16): {id: "was-late", amount: 12.5, reason: dayLate},
		}},
	}
	missed := map[time.Time]missedDay{
		day(2026, 6, 9): {absent: true}, day(2026, 6, 10): {absent: true},
		day(2026, 6, 14): {late: true}, // still late; the start of the day has moved
		day(2026, 6, 16): {absent: true},
	}
	in := attendanceInputs(hrsettings.Defaults(), leave, missed)
	got, _ := mustPreviews(t, emps, nil, in, july)
	p := got[0]
	if p.UnpaidLeaveDeduction != 0 || p.Earnings != 225 || len(p.RefundedLeaveDays) != 3 {
		t.Fatalf("payslip = %+v, want 200 + 12.50 + 12.50 back", p)
	}
	if !in.unpaidLeave.attendanceCounts(hrsettings.Defaults(), july.end) {
		t.Fatal("days taken off for attendance are still checked with the settings off")
	}
	in.unpaidLeave.deducted = nil
	if in.unpaidLeave.attendanceCounts(hrsettings.Defaults(), july.end) {
		t.Fatal("nothing to check with the settings off")
	}
}

func TestLatenessNeverTakesMoreThanThePay(t *testing.T) {
	s := hrsettings.Defaults()
	s.LateDeductionFrom, s.LateDeductionSteps = day(2026, 6, 1), []hrsettings.LateStep{{FromMinutes: 1, DayPercent: 100}}
	missed := map[time.Time]missedDay{}
	approved := map[time.Time]string{}
	for d := day(2026, 6, 1); d.Before(day(2026, 7, 1)); d = d.AddDate(0, 0, 1) {
		if d.Day() < 29 {
			approved[d] = "lr"
		}
		missed[d] = missedDay{late: true, minutes: 5}
	}
	for d := range approved {
		if defaultWeekend[d.Weekday()] {
			delete(approved, d)
		}
	}
	in := attendanceInputs(s, approvedLeave{from: day(2026, 6, 1), approved: map[string]map[time.Time]string{"e1": approved}}, missed)
	got, _ := mustPreviews(t, []map[string]any{{"id": "e1", "salary": 4400.0, "employment_status": "active"}}, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if p := got[0]; p.Gross != 0 || p.Net != 0 || p.UnpaidLeaveDeduction != 4400 {
		t.Fatalf("payslip = %+v", p)
	}
}
