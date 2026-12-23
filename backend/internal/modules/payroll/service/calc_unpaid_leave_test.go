package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func unpaidDays(days ...time.Time) map[time.Time]string {
	out := map[time.Time]string{}
	for _, d := range days {
		out[d] = "lr"
	}
	return out
}

func TestBuildPayrollPreviews_DeductsUnpaidLeaveProRata(t *testing.T) {
	// June 2026 under the default Fri/Sat weekend has 22 working days, so a
	// 4,400 salary earns 200 a working day.
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{
		{"id": "full", "salary": 4400.0, "employment_status": "active"},
		{"id": "hired", "salary": 4400.0, "employment_status": "active", "hire_date": "2026-06-16"},
		{"id": "hourly", "salary_type": "hourly", "hourly_rate": 20.0, "employment_status": "active"},
		{"id": "none", "salary": 4400.0, "employment_status": "active"},
	}
	in := payrollInputs{decimals: 2,
		taxBrackets: testBrackets,
		calendar:    workCalendar{Weekend: defaultWeekend},
		unpaidLeave: approvedLeave{approved: map[string]map[time.Time]string{
			"full":   unpaidDays(day(2026, 6, 2), day(2026, 6, 3)),
			"hired":  unpaidDays(day(2026, 6, 10), day(2026, 6, 17)), // 10 June is before the hire date
			"hourly": unpaidDays(day(2026, 6, 2)),
		}},
		worked: normalDays(map[string]float64{"hourly": 10}),
	}
	previews, skipped := mustPreviews(t, emps, nil, in, period)
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v", skipped)
	}
	got := map[string]struct{ base, days, ded, gross, net float64 }{}
	for _, p := range previews {
		if p.Gross != p.Base-p.UnpaidLeaveDeduction+p.Earnings || p.Net != p.Gross-p.Deductions-p.Tax {
			t.Fatalf("%s: inconsistent payslip %+v", p.EmployeeID, p)
		}
		got[p.EmployeeID] = struct{ base, days, ded, gross, net float64 }{p.Base, p.UnpaidLeaveDays, p.UnpaidLeaveDeduction, p.Gross, p.Net}
	}
	if g := got["full"]; g.base != 4400 || g.days != 2 || g.ded != 400 || g.gross != 4000 || g.net != 3637.5 {
		t.Fatalf("full = %+v, want 2 days / 400 deducted, tax on 4,000", g)
	}
	if g := got["hired"]; g.base != 2200 || g.days != 1 || g.ded != 200 || g.gross != 2000 {
		t.Fatalf("hired = %+v, want only the day after hire deducted", g)
	}
	if g := got["hourly"]; g.days != 0 || g.ded != 0 || g.gross != 200 {
		t.Fatalf("hourly staff are paid by hours, not docked: %+v", g)
	}
	if g := got["none"]; g.ded != 0 || g.gross != 4400 {
		t.Fatalf("no leave = %+v", g)
	}
}

func TestBuildPayrollPreviews_UnpaidLeaveNeverExceedsPeriodPay(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	all := map[time.Time]string{}
	for d := period.start; !d.After(period.end); d = d.AddDate(0, 0, 1) {
		if !defaultWeekend[d.Weekday()] {
			all[d] = "lr"
		}
	}
	emps := []map[string]any{{"id": "e1", "salary": 3000.0, "employment_status": "active"}}
	previews, _ := mustPreviews(t, emps, nil, payrollInputs{decimals: 2, calendar: workCalendar{Weekend: defaultWeekend}, unpaidLeave: approvedLeave{approved: map[string]map[time.Time]string{"e1": all}}}, period)
	if len(previews) != 1 || previews[0].UnpaidLeaveDeduction != 3000 || previews[0].Gross != 0 || previews[0].Net != 0 || len(previews[0].LeaveDays) != 22 {
		t.Fatalf("a whole period of unpaid leave = %+v, want zero pay and 22 days recorded", previews)
	}
	var sum float64
	for _, d := range previews[0].LeaveDays {
		sum += d.Amount
	}
	if math.Abs(sum-3000) > 0.001 {
		t.Fatalf("recorded days sum to %v, want exactly the 3,000 deducted", sum)
	}
}

func TestBuildPayrollPreviews_CarriesLeaveChangesAfterARun(t *testing.T) {
	// July 2026 has 22 working days under the Fri/Sat weekend: 4,400 is 200 a day.
	period := mustPeriod(t, "2026-07-01", "2026-07-31")
	emps := []map[string]any{{"id": "e1", "salary": 4400.0, "employment_status": "active"}}
	in := payrollInputs{decimals: 2,
		calendar: workCalendar{Weekend: defaultWeekend},
		unpaidLeave: approvedLeave{
			// 10 June was approved after June's run; 2 July is this period's.
			approved: map[string]map[time.Time]string{"e1": unpaidDays(day(2026, 6, 10), day(2026, 7, 2))},
			// June's run deducted 3 June (since cancelled) and 10 June is not deducted yet.
			deducted: map[string]map[time.Time]deductedLeaveDay{"e1": {day(2026, 6, 3): {id: "d-3", amount: 190.48, reason: dayUnpaidLeave}}},
		},
	}
	previews, skipped := mustPreviews(t, emps, nil, in, period)
	if len(skipped) != 0 || len(previews) != 1 {
		t.Fatalf("previews = %v, skipped = %v", previews, skipped)
	}
	p := previews[0]
	if p.UnpaidLeaveDays != 2 || p.UnpaidLeaveDeduction != 400 || p.Earnings != 190.48 || p.Gross != 4190.48 {
		t.Fatalf("payslip = %+v, want 2 days (400) deducted, the 190.48 refunded", p)
	}
	if len(p.LeaveDays) != 2 || p.LeaveDays[0].Day != "2026-07-02" || p.LeaveDays[1].Day != "2026-06-10" {
		t.Fatalf("recorded days = %+v, want 2 July then 10 June", p.LeaveDays)
	}
	if len(p.RefundedLeaveDays) != 1 || p.RefundedLeaveDays[0] != "d-3" {
		t.Fatalf("refunded = %v, want d-3", p.RefundedLeaveDays)
	}
	types := map[string]float64{}
	for _, l := range p.Lines {
		types[l.Type] += l.Amount
	}
	if types["unpaid_leave"] != 400 || types["unpaid_leave_refund"] != 190.48 {
		t.Fatalf("lines = %+v", p.Lines)
	}

	// A day already deducted is not deducted again.
	in.unpaidLeave.deducted["e1"][day(2026, 6, 10)] = deductedLeaveDay{id: "d-10", amount: 190.48, reason: dayUnpaidLeave}
	previews, _ = mustPreviews(t, emps, nil, in, period)
	if previews[0].UnpaidLeaveDays != 1 || len(previews[0].RefundedLeaveDays) != 1 {
		t.Fatalf("second calculation = %+v, want only 2 July deducted", previews[0])
	}
}

func TestPayrollApprovedLeave_CountsApprovedUnpaidWorkingDaysInPeriod(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	seed := func(entity string, row map[string]any) {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		repo.Seed(entity, row)
	}
	seed("LeaveType", map[string]any{"id": "unpaid", "is_paid": false})
	seed("LeaveType", map[string]any{"id": "annual", "is_paid": true})
	// 28 May – 3 June: only 1–3 June are in the period (Mon–Wed).
	seed("LeaveRequest", map[string]any{"id": "a", "employee_id": "e1", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-05-28", "end_date": "2026-06-03"})
	// Thu 4 – Sun 7 June: Fri and Sat are the weekend, and 3 June is not counted twice.
	seed("LeaveRequest", map[string]any{"id": "b", "employee_id": "e1", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-06-03", "end_date": "2026-06-07"})
	seed("LeaveRequest", map[string]any{"id": "c", "employee_id": "e1", "leave_type_id": "unpaid", "status": "pending", "start_date": "2026-06-10", "end_date": "2026-06-10"})
	seed("LeaveRequest", map[string]any{"id": "d", "employee_id": "e1", "leave_type_id": "annual", "status": "approved", "start_date": "2026-06-15", "end_date": "2026-06-15"})
	seed("LeaveRequest", map[string]any{"id": "e", "employee_id": "e2", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-07-01", "end_date": "2026-07-02"})
	// The leave policy decided these when they were sent: paid annual leave
	// that deducts pay (8 June), unpaid leave that does not (9 June).
	seed("LeaveRequest", map[string]any{"id": "f", "employee_id": "e1", "leave_type_id": "annual", "status": "approved", "start_date": "2026-06-08", "end_date": "2026-06-08", "raw_payload": map[string]any{"deduct_pay": true}})
	seed("LeaveRequest", map[string]any{"id": "g", "employee_id": "e1", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-06-09", "end_date": "2026-06-09", "raw_payload": map[string]any{"deduct_pay": false}})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	got, err := payrollApprovedLeave(ctx, crud.NewCRUDPort(repo), "t1", "c1", day(2026, 6, 1), day(2026, 6, 30), workCalendar{Weekend: defaultWeekend})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.paid) != 1 || len(got.paid["e1"]) != 2 || got.paid["e1"][day(2026, 6, 9)] != "g" || got.paid["e1"][day(2026, 6, 15)] != "d" {
		t.Fatalf("paid leave days = %v, want 9 and 15 June of e1", got.paid)
	}
	want := unpaidDays(day(2026, 6, 1), day(2026, 6, 2), day(2026, 6, 3), day(2026, 6, 4), day(2026, 6, 7), day(2026, 6, 8))
	if len(got.approved) != 1 || len(got.approved["e1"]) != len(want) {
		t.Fatalf("unpaid days = %v, want e1: %v", got.approved, want)
	}
	for d := range want {
		if got.approved["e1"][d] == "" {
			t.Fatalf("missing %s in %v", d.Format("2006-01-02"), got.approved["e1"])
		}
	}
}

func TestHandlePayrollRunCreated_WritesUnpaidLeaveLine(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter // the mock has no range operators
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 4400.0, "employment_status": "active"})
	repo.Seed("LeaveType", map[string]any{"id": "unpaid", "tenant_id": "t1", "company_id": "c1", "is_paid": false})
	repo.Seed("LeaveRequest", map[string]any{"id": "lr", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "leave_type_id": "unpaid", "status": "approved", "start_date": "2026-06-02", "end_date": "2026-06-02"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	slips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": res.PayrollRunID}, 100, 0)
	if err != nil || len(slips) != 1 {
		t.Fatalf("payslips = %v (%v)", slips, err)
	}
	if slips[0]["unpaid_leave_days"] != 1.0 || slips[0]["unpaid_leave_deduction"] != 200.0 || slips[0]["gross_pay"] != 4200.0 {
		t.Fatalf("payslip = %v, want 1 unpaid day, 200 deducted, gross 4,200", slips[0])
	}
	days, _, err := repo.List(ctx, "PayrollLeaveDay", map[string]any{"payroll_run_id": res.PayrollRunID}, 100, 0)
	if err != nil || len(days) != 1 || days[0]["leave_day"] != "2026-06-02" || days[0]["leave_request_id"] != "lr" || days[0]["status"] != "deducted" {
		t.Fatalf("recorded leave days = %v (%v), want 2 June of lr", days, err)
	}
}

func TestLeaveDeductsPayReadsEveryPayloadForm(t *testing.T) {
	for name, raw := range map[string]any{
		"map":         map[string]any{"deduct_pay": true},
		"text":        `{"deduct_pay":true}`,
		"raw message": json.RawMessage(`{"deduct_pay":true}`),
	} {
		if deducts, ok := leaveDeductsPay(map[string]any{"raw_payload": raw}); !deducts || !ok {
			t.Errorf("%s: deducts=%v ok=%v, want the policy's decision", name, deducts, ok)
		}
	}
	if _, ok := leaveDeductsPay(map[string]any{"raw_payload": json.RawMessage(`[]`)}); ok {
		t.Error("a payload that is not an object has no decision")
	}
}
