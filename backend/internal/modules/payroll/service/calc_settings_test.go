package service

import (
	"context"
	"testing"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// On the 30-day basis a day of unpaid leave costs a month's salary over 30,
// whatever the month's working days: 4,500 / 30 = 150 a day.
func TestBuildPayrollPreviews_UnpaidLeaveOnThe30DayBasis(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "full", "salary": 4500.0, "employment_status": "active"}}
	in := payrollInputs{decimals: 2,
		taxBrackets: testBrackets,
		calendar:    workCalendar{Weekend: defaultWeekend},
		unpaidLeave: approvedLeave{approved: map[string]map[time.Time]string{
			"full": unpaidDays(day(2026, 6, 2), day(2026, 6, 3)),
		}},
	}
	working, _ := mustPreviews(t, emps, nil, in, period)
	in.settings = hrsettings.Settings{UnpaidLeaveDayBasis: hrsettings.DayBasisCalendar30}
	calendar30, _ := mustPreviews(t, emps, nil, in, period)
	// June 2026 has 22 working days under Fri/Sat: 4,500 / 22 × 2 = 409.09.
	if working[0].UnpaidLeaveDeduction != 409.09 {
		t.Fatalf("working-day basis deducted %v", working[0].UnpaidLeaveDeduction)
	}
	if calendar30[0].UnpaidLeaveDeduction != 300 {
		t.Fatalf("30-day basis deducted %v, want 300", calendar30[0].UnpaidLeaveDeduction)
	}
}

// Somebody on unpaid leave on every working day they are employed earns no
// salary, whichever basis prices a single day.
func TestBuildPayrollPreviews_AWholePeriodOfUnpaidLeavePaysNoSalary(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	calendar := workCalendar{Weekend: defaultWeekend}
	leave := func(from int) map[time.Time]string {
		var days []time.Time
		for d := from; d <= 30; d++ {
			if calendar.IsWorkingDay(day(2026, 6, d)) {
				days = append(days, day(2026, 6, d))
			}
		}
		return unpaidDays(days...)
	}
	almost := leave(1)
	delete(almost, day(2026, 6, 30))
	emps := []map[string]any{
		{"id": "whole", "salary": 4500.0, "employment_status": "active"},
		{"id": "hired", "salary": 4500.0, "employment_status": "active", "hire_date": "2026-06-21"},
		{"id": "almost", "salary": 4500.0, "employment_status": "active"},
	}
	for basis, almostCosts := range map[string]float64{hrsettings.DayBasisCalendar30: 3150, hrsettings.DayBasisWorkingDays: 4295.45} {
		in := payrollInputs{decimals: 2, taxBrackets: testBrackets, calendar: calendar,
			settings:    hrsettings.Settings{UnpaidLeaveDayBasis: basis},
			unpaidLeave: approvedLeave{approved: map[string]map[time.Time]string{"whole": leave(1), "hired": leave(21), "almost": almost}},
		}
		previews, _ := mustPreviews(t, emps, nil, in, period)
		costs := map[string]float64{}
		for _, p := range previews {
			costs[p.EmployeeID] = p.UnpaidLeaveDeduction
		}
		if costs["whole"] != 4500 || costs["hired"] != 1500 || costs["almost"] != almostCosts {
			t.Errorf("%s basis deducted %v, want 4500, 1500 and %v", basis, costs, almostCosts)
		}
	}
}

// Hours over the daily threshold are split off and paid at the overtime rate.
func TestApprovedTimesheetHours_SplitsDailyOvertime(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = inListFilter
	repo.Seed("Timesheet", map[string]any{"id": "ts1", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1", "status": "approved", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	for i, e := range []map[string]any{
		{"work_date": "2026-06-02", "hours": 10.0},
		{"work_date": "2026-06-03", "hours": 6.0},
		{"work_date": "2026-06-04", "hours": 5.0},
		{"work_date": "2026-06-04", "hours": 4.5}, // two entries the same day: 9.5 h
	} {
		e["id"] = "te" + string(rune('a'+i))
		e["timesheet_id"], e["company_id"], e["tenant_id"], e["employee_id"] = "ts1", "c1", "t1", "h1"
		repo.Seed("TimesheetEntry", e)
	}
	emps := []map[string]any{{"id": "h1", "salary_type": "hourly"}}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	settings := hrsettings.Defaults()
	off, err := approvedTimesheetHours(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", period, emps, settings, nil)
	if err != nil || workedDays(off.worked["h1"]).hours() != 25.5 || workedDays(off.worked["h1"]).overtime() {
		t.Fatalf("overtime off: %+v (%v)", off, err)
	}
	settings.OvertimeEnabled, settings.OvertimeAfterHours, settings.OvertimeMultiplier = true, 8, 1.5
	on, err := approvedTimesheetHours(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", period, emps, settings, nil)
	if err != nil || workedDays(on.worked["h1"]).hours() != 25.5 || !workedDays(on.worked["h1"]).overtime() {
		t.Fatalf("overtime after 8 h: %+v (%v)", on, err)
	}

	in := payrollInputs{decimals: 2, taxBrackets: testBrackets,
		worked: on.worked, settings: settings}
	previews, _ := mustPreviews(t, []map[string]any{{"id": "h1", "salary_type": "hourly", "hourly_rate": 20.0, "employment_status": "active"}}, nil, in, period)
	p := previews[0]
	// 22 regular hours at 20 = 440; 3.5 h at 30 = 105.
	if p.Base != 440 || p.Earnings != 105 || p.Gross != 545 {
		t.Fatalf("payslip = base %v earnings %v gross %v", p.Base, p.Earnings, p.Gross)
	}
	found := false
	for _, line := range p.Lines {
		found = found || (line.Type == "earning" && line.Amount == 105 && line.Taxable && line.Name == "Overtime (3.5 h at 1.5×)")
	}
	if !found {
		t.Fatalf("no overtime line in %+v", p.Lines)
	}
}

// A run started without a pay date is paid on the company's pay day: the
// period's last day by default, else that day of the month.
func TestProcessPayroll_DefaultPayDateIsTheCompanyPayDay(t *testing.T) {
	for _, tc := range []struct {
		payDay int
		want   string
	}{{0, "2026-06-30"}, {25, "2026-06-25"}} {
		repo := testutil.NewMockEntityRepository()
		seedTestCompanies(repo)
		repo.Seed(payrollTaxBracketEntity, map[string]any{"id": "tb1", "tenant_id": "t1", "company_id": "c1", "name": "All", "rate": 0.0, "up_to": nil, "is_active": true})
		port := crud.NewCRUDPort(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
		if tc.payDay > 0 {
			if err := hrsettings.Save(ctx, port, "t1", "c1", map[string]any{hrsettings.KeyPayDay: tc.payDay}); err != nil {
				t.Fatal(err)
			}
		}
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: r, TxMgr: testTxManager{}, Outbox: &payrollTestOutbox{}}))
		res, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{CompanyID: "c1", PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30"})
		if err != nil {
			t.Fatal(err)
		}
		run, err := repo.Get(ctx, "PayrollRun", res.PayrollRunID)
		if err != nil {
			t.Fatal(err)
		}
		if got := mapString(run, "pay_date"); got[:min(10, len(got))] != tc.want {
			t.Fatalf("pay day %d: pay_date = %v, want %s", tc.payDay, run["pay_date"], tc.want)
		}
	}
}

// With "runs must match the pay period" on, a run over part of a month (the
// test calendar's pay period) is refused; off, it runs as before.
func TestProcessPayroll_EnforcedPayPeriod(t *testing.T) {
	for _, enforce := range []bool{false, true} {
		repo := testutil.NewMockEntityRepository()
		seedTestCompanies(repo)
		repo.Seed(payrollTaxBracketEntity, map[string]any{"id": "tb1", "tenant_id": "t1", "company_id": "c1", "name": "All", "rate": 0.0, "up_to": nil, "is_active": true})
		port := crud.NewCRUDPort(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
		if enforce {
			if err := hrsettings.Save(ctx, port, "t1", "c1", map[string]any{hrsettings.KeyEnforcePayPeriod: true}); err != nil {
				t.Fatal(err)
			}
		}
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: r, TxMgr: testTxManager{}, Outbox: &payrollTestOutbox{}}))
		_, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{CompanyID: "c1", PeriodStart: "2026-06-01", PeriodEnd: "2026-06-20"})
		if enforce && err == nil {
			t.Fatal("a run over part of the pay period was accepted")
		}
		if !enforce && err != nil {
			t.Fatalf("rule off: %v", err)
		}
		if enforce {
			if _, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{CompanyID: "c1", PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30"}); err != nil {
				t.Fatalf("a run over exactly the pay period: %v", err)
			}
		}
	}
}

// A ceiling caps the pay a percentage component is worked out on, scaled to
// the period: 11% of min(20,000, 14,500) = 1,595 a month.
func TestComponentLines_InsuranceCeiling(t *testing.T) {
	comps := []dueComponent{
		{row: map[string]any{"id": "si", "name": "Social insurance", "calculation_type": "percentage", "rate": 11.0, "max_base": 14500.0}, share: 1},
		{row: map[string]any{"id": "nocap", "name": "Union", "calculation_type": "percentage", "rate": 1.0, "max_base": nil}, share: 1},
	}
	lines, err := componentLines(comps, "deduction", 1, 20000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if lines[0].Amount != 1595 || lines[1].Amount != 200 {
		t.Fatalf("lines = %+v", lines)
	}
	half, _ := componentLines(comps[:1], "deduction", 0.5, 10000, 2)
	if half[0].Amount != 797.5 {
		t.Fatalf("half period = %+v, want 11%% of 7,250", half)
	}
	withFixed := []dueComponent{
		comps[0],
		{row: map[string]any{"id": "fx", "name": "Fixed", "calculation_type": "fixed", "amount": 500.0}, share: 1},
	}
	elsewhere, err := componentLinesWithCap(withFixed, "deduction", 0, 1, 20000, 2)
	if err != nil || len(elsewhere) != 1 || elsewhere[0].Amount != 1595 {
		t.Fatalf("elsewhere capped percentage = %+v, err=%v", elsewhere, err)
	}
	for _, bad := range []any{-5.0, "much"} {
		if err := NormalizeSalaryComponentCreate(context.Background(), map[string]any{"name": "SI", "max_base": bad}); err == nil {
			t.Errorf("max_base %v accepted", bad)
		}
	}
	blank := map[string]any{"name": "SI", "max_base": ""}
	if err := NormalizeSalaryComponentCreate(context.Background(), blank); err != nil || blank["max_base"] != nil {
		t.Fatalf("blank ceiling: %v %v", blank["max_base"], err)
	}
}
