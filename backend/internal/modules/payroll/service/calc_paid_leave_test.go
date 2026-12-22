package service

import (
	"context"
	"strings"
	"testing"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func paidDaysSettings(holidayPay string) hrsettings.Settings {
	s := hrsettings.Defaults()
	s.HourlyHolidayPay = holidayPay
	return s
}

func TestHourlyDaysOff(t *testing.T) {
	june := payrollPeriod{start: day(2026, 6, 1), end: day(2026, 6, 30)}
	cal := workCalendar{Weekend: defaultWeekend, Holidays: map[time.Time]bool{day(2026, 6, 17): true, day(2026, 6, 19): true}}
	hourly := map[string]any{"id": "e1", "salary_type": "hourly", "hire_date": "2025-01-01", "termination_date": "2026-06-24"}
	salaried := map[string]any{"id": "e2", "salary_type": "monthly", "salary": 3000.0}
	leave := map[string]map[time.Time]string{
		"e1": {day(2026, 5, 20): "old", day(2026, 5, 27): "late", day(2026, 6, 8): "l1", day(2026, 6, 9): "l1", day(2026, 6, 10): "l1", day(2026, 6, 29): "after-leaving"},
		"e2": {day(2026, 6, 8): "s1"},
	}
	setup := func(t *testing.T, holidayPay string, seed func(put func(string, map[string]any))) map[string]float64 {
		t.Helper()
		repo := testutil.NewMockEntityRepository()
		repo.ListFilterFunc = equalityListFilter
		put := func(entity string, row map[string]any) {
			row["tenant_id"], row["company_id"], row["employee_id"] = "t1", "c1", "e1"
			repo.Seed(entity, row)
		}
		if seed != nil {
			seed(put)
		}
		got, err := hourlyDaysOff(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", []map[string]any{hourly, salaried}, leave, day(2026, 5, 25), june,
			payrollInputs{calendar: cal, settings: paidDaysSettings(holidayPay)})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.pay["e2"]) != 0 {
			t.Fatalf("a salary already covers leave: %+v", got.pay["e2"])
		}
		hours := map[string]float64{}
		for _, d := range got.pay["e1"] {
			hours[d.day.Format("01-02")+" "+d.kind] = d.hours
			if d.late != d.day.Before(june.start) {
				t.Fatalf("late is wrong on %+v", d)
			}
		}
		for _, d := range got.recover["e1"] {
			hours[d.day.Format("01-02")+" taken back"] = d.amount
		}
		return hours
	}
	same := func(t *testing.T, got, want map[string]float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("days = %v, want %v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("days = %v, want %v", got, want)
			}
		}
	}

	t.Run("leave since the first run that pays it, while employed", func(t *testing.T) {
		same(t, setup(t, hrsettings.HolidayPayOff, nil), map[string]float64{
			"05-27 paid_leave": 8, "06-08 paid_leave": 8, "06-09 paid_leave": 8, "06-10 paid_leave": 8,
		})
	})
	t.Run("hours already in a timesheet are not paid twice", func(t *testing.T) {
		same(t, setup(t, hrsettings.HolidayPayWhenNotWorked, func(put func(string, map[string]any)) {
			put("TimesheetEntry", map[string]any{"id": "a", "work_date": "2026-06-08", "hours": 8.0, "source": "manual"})
			put("TimesheetEntry", map[string]any{"id": "b", "work_date": "2026-06-09", "hours": 3.0, "source": "attendance"})
			put("TimesheetEntry", map[string]any{"id": "c", "work_date": "2026-06-10", "hours": 5.0, "source": "manual"})
			put("TimesheetEntry", map[string]any{"id": "d", "work_date": "2026-06-10", "hours": 8.0, "source": "attendance"})
			put("TimesheetEntry", map[string]any{"id": "e", "work_date": "2026-05-27", "hours": 8.0, "source": "manual", "voided": true})
			put("TimesheetEntry", map[string]any{"id": "f", "work_date": "2026-06-17", "hours": 6.0, "source": "attendance"})
		}), map[string]float64{
			"05-27 paid_leave": 8, "06-09 paid_leave": 5, "06-10 paid_leave": 3, "06-17 holiday": 2,
		})
	})
	t.Run("a holiday always paid is paid on top of the hours worked", func(t *testing.T) {
		got := setup(t, hrsettings.HolidayPayAlways, func(put func(string, map[string]any)) {
			put("TimesheetEntry", map[string]any{"id": "f", "work_date": "2026-06-17", "hours": 6.0, "source": "attendance"})
		})
		// 19 June is a weekend day: nobody works or is paid for it.
		if got["06-17 holiday"] != 8 || len(got) != 5 {
			t.Fatalf("days = %v, want 17 June paid in full", got)
		}
	})
	t.Run("days paid before, a salary back then, and cancelled leave", func(t *testing.T) {
		same(t, setup(t, hrsettings.HolidayPayOff, func(put func(string, map[string]any)) {
			put(types.EntityPayrollPaidDay, map[string]any{"id": "p1", "paid_day": "2026-06-08", "amount": 80.0, "status": "paid", "kind": "paid_leave"})
			put(types.EntityPayrollPaidDay, map[string]any{"id": "p2", "paid_day": "2026-05-28", "amount": 75.0, "status": "paid", "kind": "paid_leave"})
			put(types.EntityPayrollPaidDay, map[string]any{"id": "p3", "paid_day": "2026-05-29", "amount": 75.0, "status": "recovered", "kind": "paid_leave"})
			put(types.EntityPayrollPaidDay, map[string]any{"id": "p4", "paid_day": "2026-05-26", "amount": 75.0, "status": "paid", "kind": "holiday"})
			put("Payslip", map[string]any{"id": "s", "period_start": "2026-05-01", "period_end": "2026-05-31", "status": "paid", "is_hourly": false})
		}), map[string]float64{"06-09 paid_leave": 8, "06-10 paid_leave": 8, "05-28 taken back": 75})
	})
}

func TestPayslip_HourlyDaysOff(t *testing.T) {
	period := payrollPeriod{start: day(2026, 6, 1), end: day(2026, 6, 30)}
	emps := []map[string]any{{"id": "e1", "full_name": "Hana", "employment_status": "active", "salary_type": "hourly", "hourly_rate": 10.0}}
	comps := []map[string]any{{"id": "ins", "name": "Insurance", "component_type": "deduction", "calculation_type": "percentage", "rate": 10.0, "is_active": true, "applies_to": "all"}}
	in := payrollInputs{decimals: 2, settings: hrsettings.Defaults(), approvedHours: map[string]float64{}, daysOff: daysOff{pay: map[string][]dayOff{"e1": {
		{kind: paidDayLeave, requestID: "l1", day: day(2026, 6, 8), hours: 8},
		{kind: paidDayLeave, requestID: "l1", day: day(2026, 6, 9), hours: 5.5},
		{kind: paidDayHoliday, day: day(2026, 6, 17), hours: 8},
		{kind: paidDayLeave, requestID: "l0", day: day(2026, 5, 27), hours: 8, late: true},
	}}}}

	previews, skipped := mustPreviews(t, emps, comps, in, period)
	if len(previews) != 1 {
		t.Fatalf("a period of leave alone is paid; skipped = %v", skipped)
	}
	p := previews[0]
	if p.Base != 0 || p.Gross != 295 || p.Deductions != 29.5 || p.Net != 265.5 || p.TaxablePay != 295 || len(p.PaidDays) != 4 || p.Hourly == nil || !*p.Hourly {
		t.Fatalf("payslip = %+v", p)
	}
	var names []string
	for _, l := range p.Lines {
		names = append(names, l.Name)
	}
	want := "Paid leave (2 days, 13.5 h)|Paid leave of earlier periods (1 day, 8 h)|Public holiday (1 day, 8 h)|Insurance"
	if got := strings.Join(names, "|"); got != want {
		t.Fatalf("lines = %s\nwant    %s", got, want)
	}

	// Cancelled leave comes off while the pay covers it; the rest waits.
	in.daysOff = daysOff{recover: map[string][]paidDay{"e1": {{id: "p1", amount: 80}, {id: "p2", amount: 80}, {id: "p3", amount: 80}}}}
	in.approvedHours = map[string]float64{"e1": 20}
	previews, _ = mustPreviews(t, emps, nil, in, period)
	p = previews[0]
	if p.Base != 200 || p.Gross != 40 || p.Net != 40 || p.UnpaidLeaveDays != 2 || p.UnpaidLeaveDeduction != 160 || len(p.TakenBackDays) != 2 {
		t.Fatalf("payslip with leave taken back = %+v", p)
	}
	if l := p.Lines[1]; l.Type != "unpaid_leave" || l.Name != "Cancelled paid leave (2 days)" || l.Amount != 160 {
		t.Fatalf("lines = %+v", p.Lines)
	}
}
