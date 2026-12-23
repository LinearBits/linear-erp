package service

import (
	"math"
	"testing"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestServiceYears(t *testing.T) {
	for _, tc := range []struct {
		start, last time.Time
		whole       bool
		want        float64
	}{
		{day(2020, 1, 1), day(2025, 12, 31), false, 6},
		{day(2020, 1, 1), day(2025, 12, 30), true, 5},
		{day(2020, 1, 1), day(2025, 12, 30), false, 5 + 364.0/365},
		{day(2024, 2, 29), day(2025, 2, 28), false, 1},
		{day(2026, 6, 1), day(2026, 6, 1), false, 1.0 / 365},
		{day(2026, 6, 1), day(2026, 5, 1), false, 0},
	} {
		if got := serviceYears(tc.start, tc.last, tc.whole); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("serviceYears(%s, %s, %v) = %v, want %v", tc.start.Format(time.DateOnly), tc.last.Format(time.DateOnly), tc.whole, got, tc.want)
		}
	}
}

// The figures of these steps are made up for the test; the product ships none.
func TestEndOfService(t *testing.T) {
	pay := leavingPay{month: 3000, day: 100}
	steps := []hrsettings.ServiceTier{{FromYears: 0, Amount: 20, Unit: "days"}, {FromYears: 5, Amount: 1, Unit: "months"}}
	kept := []hrsettings.ShareTier{{FromYears: 0, Percent: 0}, {FromYears: 2, Percent: 50}, {FromYears: 10, Percent: 100}}
	for name, tc := range map[string]struct {
		settings hrsettings.Leaving
		years    float64
		resigned bool
		want     float64
	}{
		"nothing is set":                {hrsettings.Leaving{}, 8, false, 0},
		"inside the first step":         {hrsettings.Leaving{ServiceTiers: steps}, 2.5, false, 5000},
		"each step for its own years":   {hrsettings.Leaving{ServiceTiers: steps}, 7, false, 10000 + 6000},
		"less than the shortest":        {hrsettings.Leaving{ServiceTiers: steps, ServiceMinYears: 1}, 0.9, false, 0},
		"service before the first step": {hrsettings.Leaving{ServiceTiers: steps[1:]}, 6, false, 3000},
		"at most so many months":        {hrsettings.Leaving{ServiceTiers: steps, ServiceMaxMonths: 4}, 7, false, 12000},
		"resigned too early":            {hrsettings.Leaving{ServiceTiers: steps, ServiceResignedTiers: kept}, 1, true, 0},
		"resigned, half of it":          {hrsettings.Leaving{ServiceTiers: steps, ServiceResignedTiers: kept}, 7, true, 8000},
		"resigned, no rule about it":    {hrsettings.Leaving{ServiceTiers: steps}, 7, true, 16000},
		"dismissed keeps all":           {hrsettings.Leaving{ServiceTiers: steps, ServiceResignedTiers: kept}, 7, false, 16000},
	} {
		if got, how := endOfService(tc.settings, tc.years, pay, tc.resigned, 2); got != tc.want || (got > 0 && how == "") {
			t.Errorf("%s: %v (%s), want %v", name, got, how, tc.want)
		}
	}
}

func TestLeavingPayCountsMarkedEarningsOnly(t *testing.T) {
	settings := hrsettings.Defaults()
	settings.LeavingMonthDays = 30
	last := day(2026, 6, 10)
	components := []map[string]any{
		{"id": "c1", "name": "Housing", "component_type": "earning", "calculation_type": "percentage", "rate": 10.0, "counts_for_leaving": true},
		{"id": "c2", "name": "Travel", "component_type": "earning", "calculation_type": "fixed", "amount": 500.0},
		{"id": "c3", "name": "Fund", "component_type": "deduction", "calculation_type": "fixed", "amount": 50.0, "counts_for_leaving": true},
		{"id": "c4", "name": "Old", "component_type": "earning", "calculation_type": "fixed", "amount": 700.0, "counts_for_leaving": true, "ends_on": "2026-05-31"},
	}
	emp := map[string]any{"id": "e1", "salary": 36000.0, "salary_type": "annual", "hire_date": "2020-01-01", "termination_date": "2026-06-10"}
	got, err := leavingPayOf(emp, components, nil, last, settings, 2)
	if err != nil || got.month != 3300 || got.day != 110 {
		t.Fatalf("annual salary: %+v, %v", got, err)
	}
	hourly := map[string]any{"id": "e2", "salary_type": "hourly", "hourly_rate": 10.0}
	if got, err = leavingPayOf(hourly, nil, nil, last, settings, 2); err != nil || got.month != 2400 || got.day != 80 {
		t.Fatalf("hourly: %+v, %v", got, err)
	}
	settings.LeavingMonthDays = 0
	if got, _ = leavingPayOf(emp, nil, nil, last, settings, 2); got.month != 3000 || got.day != 0 {
		t.Fatalf("a day has no worth until the company says so: %+v", got)
	}
	leave := []plugincaps.LeavePayout{{LeaveTypeID: "l1", Days: 2}}
	if !needsDayPay(settings, leave, false) || needsDayPay(settings, nil, false) {
		t.Fatal("needsDayPay does not follow the leave")
	}
	settings.ServiceTiers = []hrsettings.ServiceTier{{Amount: 1, Unit: "months"}}
	if needsDayPay(settings, nil, false) || !needsDayPay(settings, nil, true) {
		t.Fatal("a month of hourly pay needs the days of a month")
	}
}

func TestTypedSettlementLines(t *testing.T) {
	no := false
	lines, err := typedSettlementLines([]types.SettlementLineInput{
		{Type: "other_pay", Name: " Notice ", Amount: 100, Taxable: &no}, {Type: "equipment", Name: "Laptop", Amount: 40.5},
	}, 2)
	if err != nil || lines[0].Name != "Notice" || lines[0].Taxable || lines[0].Deduction || !lines[1].Deduction || lines[1].Taxable {
		t.Fatalf("lines = %+v, %v", lines, err)
	}
	if pay, deductions := settlementTotals(lines, 2); pay != 100 || deductions != 40.5 {
		t.Fatalf("totals = %v, %v", pay, deductions)
	}
	for _, bad := range []types.SettlementLineInput{
		{Type: "end_of_service", Name: "Mine", Amount: 5}, {Type: "other_pay", Amount: 5}, {Type: "equipment", Name: "x", Amount: -1}, {Type: "other_pay", Name: "x", Amount: 1.005},
	} {
		if _, err := typedSettlementLines([]types.SettlementLineInput{bad}, 2); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
