package hrsettings

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestTimePaySettings(t *testing.T) {
	ctx := context.Background()
	june := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if d := Defaults(); !reflect.DeepEqual(d.TimePay, TimePay{}) || d.SalariedOvertime(june) || d.DeductsAbsence(june) || d.DeductsLate(june) {
		t.Fatalf("defaults change pay: %+v", d.TimePay)
	}
	steps := []LateStep{{FromMinutes: 15, DayPercent: 25}, {FromMinutes: 60, DayPercent: 50}}
	store := &memStore{}
	if err := Save(ctx, store, "t1", "c1", map[string]any{
		KeyOvertimeWeeklyAfter: 40.0, KeyOvertimeRestDayMultiplier: 2.0, KeyOvertimeHolidayMultiplier: 3.0, KeyOvertimeSalariedFrom: "2026-06-01",
		KeyOvertimeMonthHours: 200.0, KeyOvertimeTimesheetRule: true, KeyAbsenceDeductionFrom: "2026-06-01", KeyLateDeductionFrom: "", KeyLateDeductionSteps: steps,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(ctx, store, "c1")
	want := TimePay{
		OvertimeWeeklyAfter: 40, OvertimeRestDayMultiplier: 2, OvertimeHolidayMultiplier: 3, OvertimeSalariedFrom: june,
		OvertimeMonthHours: 200, OvertimeTimesheetRule: true, AbsenceDeductionFrom: june, LateDeductionSteps: steps,
	}
	if err != nil || !reflect.DeepEqual(got.TimePay, want) {
		t.Fatalf("loaded %+v, %v", got.TimePay, err)
	}
	if !got.SalariedOvertime(june) || got.SalariedOvertime(june.AddDate(0, 0, -1)) || !got.DeductsAbsence(june) || got.DeductsLate(june) {
		t.Fatal("each starts on its day")
	}
	if got.Complete() != nil {
		t.Fatal("nothing is missing")
	}
	got.OvertimeMonthHours = 0
	if got.Complete() == nil {
		t.Fatal("salaried overtime needs the hours in a month")
	}
	for key, bad := range map[string]any{
		KeyOvertimeWeeklyAfter: 200.0, KeyOvertimeRestDayMultiplier: 0.5, KeyOvertimeHolidayMultiplier: "x", KeyOvertimeMonthHours: -1.0,
		KeyOvertimeSalariedFrom: "June", KeyAbsenceDeductionFrom: "2026-13-01", KeyLateDeductionFrom: 5.0, KeyOvertimeTimesheetRule: "yes",
		KeyLateDeductionSteps: []LateStep{{FromMinutes: 30, DayPercent: 10}, {FromMinutes: 30, DayPercent: 20}},
	} {
		if Validate(key, bad) == nil {
			t.Errorf("%s accepted %v", key, bad)
		}
	}
	if Validate(KeyLateDeductionSteps, []LateStep{{FromMinutes: 0, DayPercent: 101}}) == nil {
		t.Error("a step took more than the day")
	}
}
