package service

import (
	"testing"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
)

func date(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func salaryOf(amount float64) map[string]any {
	return map[string]any{"salary": amount, "salary_type": "monthly", "hourly_rate": nil}
}

func hourlyAt(rate float64) map[string]any {
	return map[string]any{"salary": nil, "salary_type": "hourly", "hourly_rate": rate}
}

func TestPaySegmentsWalkBackAndForward(t *testing.T) {
	// 1000, then 1200 from 1 March, 1500 from 16 June (planned: today is 1 June),
	// hourly at 9 from 1 July.
	now := salaryOf(1200)
	got := paySegments(now, []payChange{
		{from: date(t, "2026-03-01"), applied: true, changes: map[string]any{"salary": 1200.0}, previous: map[string]any{"salary": 1000.0}},
		{from: date(t, "2026-06-16"), changes: map[string]any{"salary": 1500.0}},
		{from: date(t, "2026-07-01"), changes: map[string]any{"salary_type": "hourly", "hourly_rate": 9.0}},
	})
	emp := map[string]any{"id": "e1", paySegmentsKey: got}
	for day, want := range map[string]float64{
		"2026-01-01": 1000, "2026-02-28": 1000, "2026-03-01": 1200, "2026-06-15": 1200, "2026-06-16": 1500, "2026-06-30": 1500,
	} {
		if pay := payOn(emp, date(t, day)); pay["salary"] != want || isHourly(pay) {
			t.Errorf("%s: %v, want %v", day, pay, want)
		}
	}
	if pay := payOn(emp, date(t, "2026-07-01")); !isHourly(pay) || pay["hourly_rate"] != 9.0 {
		t.Errorf("1 July: %v", pay)
	}
	if now["salary"] != 1200.0 || len(now) != 3 {
		t.Errorf("the pay in force was changed: %v", now)
	}
}

func segmentedEmployee(extra map[string]any, segments ...paySegment) map[string]any {
	emp := map[string]any{"id": "e1", "employment_status": "active"}
	for k, v := range extra {
		emp[k] = v
	}
	return map[string]any{"emp": emp, "segments": segments}
}

func previewDated(t *testing.T, emp map[string]any, inputs payrollInputs, period payrollPeriod) types.PayslipPreviewDTO {
	t.Helper()
	rows := withPaySegments([]map[string]any{emp["emp"].(map[string]any)}, map[string][]paySegment{"e1": emp["segments"].([]paySegment)}, period)
	previews, skipped := mustPreviews(t, rows, nil, inputs, period)
	if len(previews) != 1 {
		t.Fatalf("previews=%v skipped=%v", previews, skipped)
	}
	return previews[0]
}

func TestSalaryRaiseInsideThePeriodPaysEachDayAtItsOwnSalary(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	raise := []paySegment{{pay: salaryOf(3000)}, {from: date(t, "2026-06-16"), pay: salaryOf(3600)}}
	got := previewDated(t, segmentedEmployee(nil, raise...), payrollInputs{decimals: 2}, june)
	if got.Base != 1500+1800 || got.Gross != 3300 || got.HourlyRate != nil {
		t.Fatalf("base %v gross %v rate %v", got.Base, got.Gross, got.HourlyRate)
	}
	var bases []types.PayslipLineDTO
	for _, l := range got.Lines {
		if l.Type == "base" {
			bases = append(bases, l)
		}
	}
	if len(bases) != 2 || bases[0].Name != "Base pay (1 Jun to 15 Jun)" || bases[0].Amount != 1500 || bases[1].Name != "Base pay (16 Jun to 30 Jun)" || bases[1].Amount != 1800 {
		t.Fatalf("base lines = %+v", bases)
	}

	// The month before the raise and the one after it are paid at their own
	// salary, whenever they are calculated.
	if got := previewDated(t, segmentedEmployee(nil, raise...), payrollInputs{decimals: 2}, mustPeriod(t, "2026-05-01", "2026-05-31")); got.Base != 3000 {
		t.Fatalf("May = %v", got.Base)
	}
	if got := previewDated(t, segmentedEmployee(nil, raise...), payrollInputs{decimals: 2}, mustPeriod(t, "2026-07-01", "2026-07-31")); got.Base != 3600 {
		t.Fatalf("July = %v", got.Base)
	}
	// A leaver is paid to their last day: 5 days of it at the new salary.
	if got := previewDated(t, segmentedEmployee(map[string]any{"termination_date": "2026-06-20"}, raise...), payrollInputs{decimals: 2}, june); got.Base != 1500+600 {
		t.Fatalf("leaver = %v", got.Base)
	}
}

func TestDatedChangeOfNothingPaysAsBefore(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	got := previewDated(t, segmentedEmployee(nil, paySegment{pay: salaryOf(3333.33)}, paySegment{from: date(t, "2026-06-11"), pay: salaryOf(3333.33)}), payrollInputs{decimals: 2}, june)
	if got.Base != 3333.33 {
		t.Fatalf("base = %v", got.Base)
	}
}

func TestHourlyRaisePricesHoursByTheirDay(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	inputs := payrollInputs{
		decimals: 2, approvedHours: map[string]float64{"e1": 20}, overtimeHours: map[string]float64{"e1": 2},
		hoursByDay: map[string]map[time.Time]dayHours{"e1": {
			date(t, "2026-06-10"): {hours: 10, overtime: 2}, date(t, "2026-06-20"): {hours: 10},
		}},
	}
	inputs.settings.OvertimeMultiplier = 1.5
	got := previewDated(t, segmentedEmployee(nil, paySegment{pay: hourlyAt(10)}, paySegment{from: date(t, "2026-06-16"), pay: hourlyAt(12)}), inputs, june)
	// 8 h at 10, 2 h of overtime at 15, 10 h at 12.
	if got.Base != 80+120 || got.Gross != 80+30+120 || got.HourlyRate != nil {
		t.Fatalf("base %v gross %v rate %v", got.Base, got.Gross, got.HourlyRate)
	}
}

func TestMoveFromHoursToASalaryPaysBothParts(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	inputs := payrollInputs{
		decimals: 2, approvedHours: map[string]float64{"e1": 30},
		hoursByDay: map[string]map[time.Time]dayHours{"e1": {date(t, "2026-06-10"): {hours: 30}}},
	}
	got := previewDated(t, segmentedEmployee(nil, paySegment{pay: hourlyAt(10)}, paySegment{from: date(t, "2026-06-16"), pay: salaryOf(3000)}), inputs, june)
	if got.Base != 300+1500 {
		t.Fatalf("base = %v", got.Base)
	}
}

func TestUnpaidLeaveCostsTheSalaryOfItsDay(t *testing.T) {
	june := mustPeriod(t, "2026-06-01", "2026-06-30")
	inputs := payrollInputs{decimals: 2, unpaidLeave: approvedLeave{
		approved: map[string]map[time.Time]string{"e1": {date(t, "2026-06-10"): "l1", date(t, "2026-06-18"): "l1"}},
	}}
	inputs.settings.UnpaidLeaveDayBasis = hrsettings.DayBasisCalendar30
	got := previewDated(t, segmentedEmployee(nil, paySegment{pay: salaryOf(3000)}, paySegment{from: date(t, "2026-06-16"), pay: salaryOf(3600)}), inputs, june)
	if got.UnpaidLeaveDeduction != 100+120 {
		t.Fatalf("unpaid leave = %v, want 220", got.UnpaidLeaveDeduction)
	}
}
