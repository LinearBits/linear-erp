package hrsettings

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
)

type memStore struct{ rows []map[string]any }

func (m *memStore) List(_ context.Context, _ string, f map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, r := range m.rows {
		if r["category"] == f["category"] && r["company_id"] == f["company_id"] {
			out = append(out, r)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memStore) Create(_ context.Context, _ string, p map[string]any) (map[string]any, error) {
	m.rows = append(m.rows, p)
	return p, nil
}

func (m *memStore) Update(_ context.Context, _ string, id string, p map[string]any) (map[string]any, error) {
	for _, r := range m.rows {
		if r["id"] == id {
			for k, v := range p {
				r[k] = v
			}
			return r, nil
		}
	}
	return nil, nil
}

func TestLoad_NothingSavedIsTodaysBehaviour(t *testing.T) {
	got, err := Load(context.Background(), &memStore{}, "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	if !reflect.DeepEqual(got, want) || got.EmployeeNumberAuto || got.LeaveManagerHours != 48 || got.PayDay != 0 ||
		got.UnpaidLeaveDayBasis != DayBasisWorkingDays || got.StandardDailyHours != 8 || got.HourlyHolidayPay != HolidayPayOff || got.StaffLoanRequests || got.CommissionWithPayroll || !got.CommissionTaxable || got.OvertimeEnabled || got.WorkdayStart != "" {
		t.Fatalf("defaults = %+v", got)
	}
}

func TestSaveThenLoad_RoundTripsAndKeepsOneRowPerKey(t *testing.T) {
	ctx := context.Background()
	store := &memStore{}
	values := map[string]any{
		KeyEmployeeNumberAuto: true, KeyEmployeeNumberPrefix: " STAFF- ", KeyEmployeeNumberDigits: 5,
		KeyLeaveManagerHours: 24, KeyWorkdayStart: "09:00", KeyLateGraceMinutes: 10,
		KeyPayDay: 25, KeyUnpaidLeaveDayBasis: DayBasisCalendar30,
		KeyOvertimeEnabled: true, KeyOvertimeAfterHours: 9.0, KeyOvertimeMultiplier: 2.0,
		KeyCommissionWithPayroll: true, KeyCommissionPayName: " Shop commission ", KeyCommissionTaxable: false,
	}
	if err := Save(ctx, store, "t1", "c1", values); err != nil {
		t.Fatal(err)
	}
	if err := Save(ctx, store, "t1", "c1", map[string]any{KeyLeaveManagerHours: 12}); err != nil {
		t.Fatal(err)
	}
	if len(store.rows) != len(values) {
		t.Fatalf("rows = %d, want %d (an update must not add a row)", len(store.rows), len(values))
	}
	got, err := Load(ctx, store, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.EmployeeNumberAuto || got.EmployeeNumberPrefix != "STAFF-" || got.EmployeeNumberDigits != 5 ||
		got.LeaveManagerHours != 12 || got.WorkdayStart != "09:00" || got.LateGraceMinutes != 10 ||
		got.PayDay != 25 || got.UnpaidLeaveDayBasis != DayBasisCalendar30 ||
		!got.OvertimeEnabled || got.OvertimeAfterHours != 9 || got.OvertimeMultiplier != 2 ||
		got.CommissionPay != (CommissionPay{CommissionWithPayroll: true, CommissionPayName: "Shop commission"}) {
		t.Fatalf("loaded = %+v", got)
	}
	if other, _ := Load(ctx, store, "c2"); !reflect.DeepEqual(other, Defaults()) {
		t.Fatalf("another company read %+v", other)
	}
}

func TestSave_RefusesBadValuesAndWritesNothing(t *testing.T) {
	cases := map[string]any{
		KeyEmployeeNumberPrefix:  "EMP 1",
		KeyEmployeeNumberDigits:  0,
		KeyLeaveManagerHours:     0,
		KeyWorkdayStart:          "25:00",
		KeyLateGraceMinutes:      -1,
		KeyPayDay:                32,
		KeyUnpaidLeaveDayBasis:   "weekly",
		KeyOvertimeAfterHours:    0.5,
		KeyOvertimeMultiplier:    9.0,
		KeyOvertimeEnabled:       "yes",
		KeyCommissionWithPayroll: 1.0,
		KeyCommissionPayName:     "  ",
		"probation_days":         30,
	}
	for key, value := range cases {
		store := &memStore{}
		values := map[string]any{KeyLeaveManagerHours: 24}
		values[key] = value
		err := Save(context.Background(), store, "t1", "c1", values)
		if err == nil || len(store.rows) != 0 {
			t.Errorf("%s=%v: err=%v rows=%d", key, value, err, len(store.rows))
		}
	}
}

func TestLoad_GarbageRowKeepsTheDefault(t *testing.T) {
	store := &memStore{rows: []map[string]any{
		{"id": "1", "category": CategoryHR, "company_id": "c1", "setting_key": KeyLeaveManagerHours, "setting_value": `"soon"`},
		{"id": "2", "category": CategoryPayroll, "company_id": "c1", "setting_key": KeyOvertimeMultiplier, "setting_value": `-3`},
		// A payroll key stored under hr is not read.
		{"id": "3", "category": CategoryHR, "company_id": "c1", "setting_key": KeyPayDay, "setting_value": `15`},
		{"id": "4", "category": CategoryHR, "company_id": "c1", "setting_key": KeyEmployeeNumberPrefix, "setting_value": `"12"`},
	}}
	got, err := Load(context.Background(), store, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if got.LeaveManagerHours != 48 || got.OvertimeMultiplier != 1.5 || got.PayDay != 0 || got.EmployeeNumberPrefix != "12" {
		t.Fatalf("loaded = %+v", got)
	}
}

func TestValidateRow_OnlyKnownKeysOfTheirCategory(t *testing.T) {
	if err := ValidateRow("pos", "anything", "x"); err != nil {
		t.Fatalf("another category: %v", err)
	}
	if err := ValidateRow("hr", KeyPayDay, "10"); err == nil {
		t.Fatal("a payroll key was accepted under hr")
	}
	if err := ValidateRow("payroll", KeyPayDay, "10"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRow("hr", "weekend", `["friday"]`); err == nil || !strings.Contains(err.Error(), "not a hr setting") {
		t.Fatalf("unknown key: %v", err)
	}
}

func TestPayDate(t *testing.T) {
	end := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	if got := (Settings{}).PayDate(end); !got.Equal(end) {
		t.Fatalf("period end default = %v", got)
	}
	if got := (Settings{PayDay: 25}).PayDate(end); got.Day() != 25 || got.Month() != time.February {
		t.Fatalf("25th = %v", got)
	}
	if got := (Settings{PayDay: 31}).PayDate(end); got.Day() != 28 {
		t.Fatalf("31st in February = %v", got)
	}
}

func TestLateAfterAndEmployeeNumber(t *testing.T) {
	cairo := time.FixedZone("EET", 2*3600)
	day := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	if _, on := (Settings{}).LateAfter(day, cairo); on {
		t.Fatal("lateness on without a start time")
	}
	limit, on := Settings{WorkdayStart: "09:00", LateGraceMinutes: 15}.LateAfter(day, cairo)
	if !on || !limit.Equal(time.Date(2026, 10, 10, 7, 15, 0, 0, time.UTC)) {
		t.Fatalf("late after = %v", limit)
	}
	if got := (Settings{EmployeeNumberPrefix: "EMP-", EmployeeNumberDigits: 4}).EmployeeNumber(7); got != "EMP-0007" {
		t.Fatalf("number = %q", got)
	}
}

func TestValidateRow_DigitsOnlyPrefixSaves(t *testing.T) {
	// The settings page sends the JSON text of the typed prefix.
	if err := ValidateRow(CategoryHR, KeyEmployeeNumberPrefix, `"2024"`); err != nil {
		t.Fatalf("a digits-only prefix was refused: %v", err)
	}
	if err := ValidateRow(CategoryHR, KeyEmployeeNumberPrefix, `"EMP 1"`); err == nil {
		t.Fatal("a prefix with a space was accepted")
	}
}

// What a leaver is paid ships with no figures, and a stored list that does not
// hold together is refused.
func TestLeavingSettings(t *testing.T) {
	ctx := context.Background()
	if d := Defaults(); d.LeavingMonthDays != 0 || len(d.ServiceTiers) != 0 || len(d.ServiceResignedTiers) != 0 || d.ServiceMinYears != 0 || d.ServiceMaxMonths != 0 {
		t.Fatalf("defaults hold figures: %+v", d.Leaving)
	}
	store := &memStore{}
	tiers := []ServiceTier{{FromYears: 0, Amount: 10, Unit: "days"}, {FromYears: 3, Amount: 0.5, Unit: "months"}}
	if err := Save(ctx, store, "t1", "c1", map[string]any{KeyServiceTiers: tiers, KeyServiceResignedTiers: []ShareTier{{Percent: 25}}, KeyLeavingMonthDays: 26.0, KeyServiceTaxable: false}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(ctx, store, "c1")
	if err != nil || !reflect.DeepEqual(got.ServiceTiers, tiers) || got.ServiceResignedTiers[0].Percent != 25 || got.LeavingMonthDays != 26 || got.ServiceTaxable || !got.LeavingLeaveTaxable {
		t.Fatalf("loaded %+v, %v", got.Leaving, err)
	}
	for key, bad := range map[string]any{
		KeyServiceTiers:         []ServiceTier{{FromYears: 2, Amount: 1, Unit: "days"}, {FromYears: 2, Amount: 1, Unit: "days"}},
		KeyServiceResignedTiers: []ShareTier{{FromYears: 1, Percent: 50}},
		KeyLeavingMonthDays:     40.0,
		KeyServiceMaxMonths:     -1.0,
		KeyServiceWholeYears:    "yes",
	} {
		if Validate(key, bad) == nil {
			t.Errorf("%s accepted %v", key, bad)
		}
	}
	for _, bad := range []any{"x", 5.0, []any{map[string]any{"from_years": 0.0, "amount": 1.0, "unit": "weeks"}}, []any{map[string]any{"years": 1.0}}} {
		if Validate(KeyServiceTiers, bad) == nil {
			t.Errorf("tiers accepted %v", bad)
		}
	}
}
