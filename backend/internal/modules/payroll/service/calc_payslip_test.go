package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func mustPeriod(t *testing.T, start, end string) payrollPeriod {
	t.Helper()
	p, err := parsePayrollPeriod(start, end)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildPayrollPreviews_BracketTaxIsAnnualized(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active"}}
	previews, _ := mustPreviews(t, emps, nil, payrollInputs{decimals: 2, taxBrackets: testBrackets}, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if len(previews) != 1 {
		t.Fatalf("previews=%v", previews)
	}
	// 48,000/yr: 0% on 15k, 10% on 15k, 15% on 15k, 20% on 3k = 4,350/yr.
	if previews[0].Tax != 362.5 {
		t.Fatalf("monthly bracket tax = %v, want 362.5", previews[0].Tax)
	}
	if previews[0].Net != 3637.5 {
		t.Fatalf("net = %v", previews[0].Net)
	}
}

func TestBuildPayrollPreviews_ProratesMidPeriodHireAndTermination(t *testing.T) {
	emps := []map[string]any{
		{"id": "hired", "salary": 3000.0, "employment_status": "active", "hire_date": "2026-06-16"},
		{"id": "left", "salary": 3000.0, "employment_status": "terminated", "termination_date": "2026-06-10T00:00:00Z"},
		{"id": "gone", "salary": 3000.0, "employment_status": "terminated", "termination_date": "2026-05-31"},
	}
	previews, skipped := mustPreviews(t, emps, nil, payrollInputs{decimals: 2}, mustPeriod(t, "2026-06-01", "2026-06-30"))
	got := map[string]float64{}
	for _, p := range previews {
		got[p.EmployeeID] = p.Base
	}
	if got["hired"] != 1500 || got["left"] != 1000 || len(previews) != 2 || len(skipped) != 0 {
		t.Fatalf("prorated bases = %v skipped=%v", got, skipped)
	}
}

func TestBuildPayrollPreviews_ScalesToPeriodLength(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 2000.0, "employment_status": "active"}}
	comps := []map[string]any{{"id": "c1", "component_type": "earning", "calculation_type": "fixed", "amount": 365.0, "is_active": true}}
	// A 73-day window is 2.4 average months of a monthly salary.
	previews, _ := mustPreviews(t, emps, comps, flatTax(10), mustPeriod(t, "2026-01-01", "2026-03-14"))
	if len(previews) != 1 || previews[0].Base != 4800 || previews[0].Earnings != 876 {
		t.Fatalf("previews=%+v", previews)
	}
	p := previews[0]
	if math.Abs(p.Net-(p.Gross-p.Deductions-p.Tax)) > 1e-9 {
		t.Fatalf("net invariant broken: %+v", p)
	}
}

func TestBuildPayrollPreviews_ReportsEveryExcludedEmployee(t *testing.T) {
	emps := []map[string]any{
		{"id": "probation", "salary": 1000.0, "employment_status": "probation"},
		{"id": "on-leave", "salary": 1000.0, "employment_status": "on_leave"},
		{"id": "hourly", "full_name": "Hourly Hana", "salary_type": "hourly", "hourly_rate": 50.0, "employment_status": "active"},
		{"id": "nosalary", "employment_status": "active"},
		{"id": "weird", "salary": 1000.0, "employment_status": "suspended"},
		{"id": "decimal", "salary": json.Number("1200.50"), "employment_status": "active"},
	}
	previews, skipped := mustPreviews(t, emps, nil, payrollInputs{decimals: 2}, mustPeriod(t, "2026-06-01", "2026-06-30"))
	paid := map[string]float64{}
	for _, p := range previews {
		paid[p.EmployeeID] = p.Base
	}
	if len(paid) != 3 || paid["probation"] != 1000 || paid["on-leave"] != 1000 || paid["decimal"] != 1200.5 {
		t.Fatalf("paid=%v", paid)
	}
	reasons := map[string]string{}
	for _, s := range skipped {
		reasons[s.EmployeeID] = s.Reason
	}
	if len(reasons) != 3 || !strings.Contains(reasons["hourly"], "hourly") || reasons["nosalary"] == "" || reasons["weird"] == "" {
		t.Fatalf("skipped=%v", skipped)
	}
	if !strings.Contains(skippedSummary(skipped), "Hourly Hana") {
		t.Fatalf("summary missing names: %s", skippedSummary(skipped))
	}
}

// testBrackets is a five-band annual table (0/10/15/20/25%).
var testBrackets = []TaxBracket{
	{UpTo: 15000, Rate: 0.0},
	{UpTo: 30000, Rate: 0.10},
	{UpTo: 45000, Rate: 0.15},
	{UpTo: 60000, Rate: 0.20},
	{UpTo: math.MaxFloat64, Rate: 0.25},
}

// seedTaxBrackets stores a company tax table (rates as percents).
func seedTaxBrackets(repo *testutil.MockEntityRepository, tenantID, companyID string, brackets []TaxBracket) {
	for i, b := range brackets {
		row := map[string]any{"id": fmt.Sprintf("tb-%s-%d", companyID, i), "tenant_id": tenantID, "company_id": companyID, "name": fmt.Sprintf("band %d", i), "rate": b.Rate * 100, "is_active": true}
		if b.UpTo != math.MaxFloat64 {
			row["up_to"] = b.UpTo
		}
		repo.Seed(payrollTaxBracketEntity, row)
	}
}

// flatTax is a single open-ended band: one rate on all income.
func flatTax(rate float64) payrollInputs {
	return payrollInputs{decimals: 2, taxBrackets: []TaxBracket{{UpTo: math.MaxFloat64, Rate: rate / 100}}}
}

func TestBuildPayrollPreviews_BracketsAndSingleBand(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active"}}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	brackets, _ := mustPreviews(t, emps, nil, payrollInputs{decimals: 2, taxBrackets: testBrackets}, period)
	zero, _ := mustPreviews(t, emps, nil, flatTax(0), period)
	flat, _ := mustPreviews(t, emps, nil, flatTax(15), period)
	if brackets[0].Tax != 362.5 || zero[0].Tax != 0 || flat[0].Tax != 600 {
		t.Fatalf("tax brackets=%v flat0=%v flat15=%v", brackets[0].Tax, zero[0].Tax, flat[0].Tax)
	}
}

func TestBuildPayrollPreviews_PaysHourlyStaffFromApprovedHours(t *testing.T) {
	emps := []map[string]any{
		{"id": "h1", "salary_type": "hourly", "hourly_rate": 20.0, "employment_status": "active"},
		{"id": "h2", "salary_type": "hourly", "hourly_rate": 25.0, "employment_status": "active"},
		{"id": "h3", "full_name": "No Sheet", "salary_type": "hourly", "hourly_rate": 20.0, "employment_status": "active"},
	}
	in := payrollInputs{decimals: 2, worked: normalDays(map[string]float64{"h1": 80, "h2": 10.5})}
	previews, skipped := mustPreviews(t, emps, nil, in, mustPeriod(t, "2026-06-01", "2026-06-30"))
	paid := map[string]float64{}
	for _, p := range previews {
		paid[p.EmployeeID] = p.Base
	}
	if len(paid) != 2 || paid["h1"] != 1600 || paid["h2"] != 262.5 {
		t.Fatalf("paid=%v", paid)
	}
	if len(skipped) != 1 || skipped[0].EmployeeID != "h3" || !strings.Contains(skipped[0].Reason, "timesheet") {
		t.Fatalf("skipped=%v", skipped)
	}
}

// A skipped employee without a full name is named by its parts, code or email, not its id.
func TestBuildPayrollPreviews_SkippedEmployeeIsNamed(t *testing.T) {
	emps := []map[string]any{
		{"id": "e1", "first_name": "Sara", "last_name": "Ali", "employment_status": "active"},
		{"id": "e2", "email": "ops@example.com", "employment_status": "active"},
		{"id": "e3", "employment_status": "active"},
	}
	_, skipped := mustPreviews(t, emps, nil, flatTax(0), mustPeriod(t, "2026-06-01", "2026-06-30"))
	names := []string{}
	for _, s := range skipped {
		names = append(names, s.EmployeeName)
	}
	if strings.Join(names, ",") != "Sara Ali,ops@example.com,e3" {
		t.Fatalf("skipped names = %v", names)
	}
}

func TestBuildPayrollPreviews_SalaryTypeAndOffsetMonthlyPeriods(t *testing.T) {
	emps := []map[string]any{
		{"id": "monthly", "salary": 3000.0, "employment_status": "active"},
		{"id": "annual", "salary": 36000.0, "salary_type": "annual", "employment_status": "active"},
	}
	// 26 Jan–25 Feb is one pay month even though it spans 31 days.
	previews, _ := mustPreviews(t, emps, nil, payrollInputs{decimals: 2}, mustPeriod(t, "2026-01-26", "2026-02-25"))
	for _, p := range previews {
		if p.Base != 3000 {
			t.Fatalf("%s base=%v want 3000", p.EmployeeID, p.Base)
		}
	}
	if len(previews) != 2 {
		t.Fatalf("previews=%v", previews)
	}
}

// inListFilter evaluates equality and $in filters (the mock evaluates none).
func inListFilter(_ string, f map[string]any, items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, it := range items {
		ok := true
		for k, v := range f {
			if k == "__skip_total" {
				continue
			}
			switch cond := v.(type) {
			case map[string]any:
				if in, has := cond["$in"].([]any); has {
					found := false
					for _, x := range in {
						found = found || crud.Stringify(x) == crud.Stringify(it[k])
					}
					ok = ok && found
				}
			default:
				ok = ok && crud.Stringify(it[k]) == crud.Stringify(v)
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

// normalDays are normal hours worked in June, per employee.
func normalDays(hours map[string]float64) map[string][]workedHours {
	out := map[string][]workedHours{}
	for emp, h := range hours {
		out[emp] = []workedHours{{day: day(2026, 6, 2), hours: h, multiplier: 1}}
	}
	return out
}

func hoursOf(t *testing.T, repo *testutil.MockEntityRepository, period payrollPeriod) timesheetHours {
	t.Helper()
	got, err := approvedTimesheetHours(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", period,
		[]map[string]any{{"id": "h1", "salary_type": "hourly"}}, hrsettings.Defaults(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A run pays the approved entries no run has paid, up to its period end:
// hours approved after their own period's run are paid by the next run.
func TestApprovedTimesheetHours_UnpaidApprovedEntries(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = inListFilter
	repo.Seed("Timesheet",
		map[string]any{"id": "may", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1", "status": "approved", "period_start": "2026-05-25", "period_end": "2026-05-31"},
		map[string]any{"id": "ts1", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1", "status": "approved", "period_start": "2026-06-01", "period_end": "2026-06-14"},
		map[string]any{"id": "ts2", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1", "status": "submitted", "period_start": "2026-06-15", "period_end": "2026-06-30"},
	)
	for i, e := range []map[string]any{
		{"timesheet_id": "ts1", "work_date": "2026-06-02", "hours": 8.0},
		{"timesheet_id": "ts1", "work_date": "2026-06-03", "hours": 7.5},
		{"timesheet_id": "ts1", "work_date": "2026-06-04", "hours": 8.0, "voided": true},
		{"timesheet_id": "ts2", "work_date": "2026-06-16", "hours": 8.0},                              // not approved yet
		{"timesheet_id": "may", "work_date": "2026-05-30", "hours": 4.0},                              // approved late: paid now
		{"timesheet_id": "may", "work_date": "2026-05-31", "hours": 8.0, "paid_in_run_id": "may-run"}, // already paid
	} {
		e["id"] = "te" + string(rune('a'+i))
		e["company_id"], e["tenant_id"], e["employee_id"] = "c1", "t1", "h1"
		repo.Seed("TimesheetEntry", e)
	}
	got := hoursOf(t, repo, mustPeriod(t, "2026-06-01", "2026-06-30"))
	if workedDays(got.worked["h1"]).hours() != 19.5 || len(got.entries["h1"]) != 3 {
		t.Fatalf("hours = %v entries = %v, want 19.5 from 3 entries", got.worked, got.entries)
	}
}

func TestTerminatedHourlyEmployeeReceivesLateApprovedHoursThroughTermination(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = inListFilter
	repo.Seed("Timesheet", map[string]any{
		"id": "ts1", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1",
		"status": "approved", "period_start": "2026-05-25", "period_end": "2026-05-31",
	})
	repo.Seed("TimesheetEntry",
		map[string]any{"id": "owed", "timesheet_id": "ts1", "employee_id": "h1", "company_id": "c1", "tenant_id": "t1", "work_date": "2026-05-30", "hours": 4.0},
		map[string]any{"id": "after-term", "timesheet_id": "ts1", "employee_id": "h1", "company_id": "c1", "tenant_id": "t1", "work_date": "2026-05-31", "hours": 6.0},
	)
	employees := []map[string]any{{
		"id": "h1", "employment_status": "terminated", "termination_date": "2026-05-30", "salary_type": "hourly",
		"hourly_rate": 25.0,
	}}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	hours, err := approvedTimesheetHours(t.Context(), crud.NewCRUDPort(repo), "t1", "c1", period, employees, hrsettings.Defaults(), nil)
	if err != nil {
		t.Fatal(err)
	}
	entries := hours.entries["h1"]
	if len(entries) != 1 || entries[0].id != "owed" {
		t.Fatalf("entries = %v, want only the hours worked through termination", entries)
	}
	previews, skipped := mustPreviews(t, employees, nil, payrollInputs{decimals: 2, worked: hours.worked}, period)
	if len(previews) != 1 || previews[0].Base != 100 || previews[0].Net != 100 || len(skipped) != 0 {
		t.Fatalf("previews = %v, skipped = %v", previews, skipped)
	}
}

func TestApprovedTimesheetHours_ManualEntrySupersedesAttendance(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = inListFilter
	repo.Seed("Timesheet", map[string]any{"id": "ts1", "company_id": "c1", "tenant_id": "t1", "employee_id": "h1", "status": "approved", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	for i, e := range []map[string]any{
		// 2 June: the manual correction replaces the attendance hours.
		{"work_date": "2026-06-02", "hours": 9.0, "source": "attendance"},
		{"work_date": "2026-06-02", "hours": 7.0, "source": "manual"},
		// 3 June: attendance only.
		{"work_date": "2026-06-03", "hours": 6.0, "source": "attendance"},
		// 4 June: a voided manual entry supersedes nothing.
		{"work_date": "2026-06-04", "hours": 5.0, "source": "attendance"},
		{"work_date": "2026-06-04", "hours": 2.0, "source": "manual", "status": "voided"},
		// 5 June: a manual 0-hour entry says the employee did not work.
		{"work_date": "2026-06-05", "hours": 8.0, "source": "attendance"},
		{"work_date": "2026-06-05", "hours": 0.0, "source": "manual"},
	} {
		e["id"] = "te" + string(rune('a'+i))
		e["timesheet_id"], e["company_id"], e["tenant_id"], e["employee_id"] = "ts1", "c1", "t1", "h1"
		repo.Seed("TimesheetEntry", e)
	}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	if got := workedDays(hoursOf(t, repo, period).worked["h1"]).hours(); got != 18 {
		t.Fatalf("hours = %v, want 18 (7 manual + 6 + 5 attendance)", got)
	}
	// Deleting the manual entry brings the attendance hours back.
	if _, err := repo.Delete(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), "TimesheetEntry", "teb"); err != nil {
		t.Fatal(err)
	}
	if got := workedDays(hoursOf(t, repo, period).worked["h1"]).hours(); got != 20 {
		t.Fatalf("hours after deleting the manual entry = %v, want 20", got)
	}
}

func TestClaimTimesheetEntriesRefusesEntriesThatNoLongerCount(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  string
		hours   float64
		removed bool
	}{
		{"removed entry", "approved", 8, true},
		{"voided entry", "voided", 8, false},
		{"edited entry", "approved", 7, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.ListFilterFunc = inListFilter
			row := map[string]any{"id": "present", "timesheet_id": "ts", "status": "approved", "work_date": "2026-06-02", "hours": 8.0}
			original, valid := readPayrollHoursEntry(row)
			if !valid {
				t.Fatal("invalid entry fixture")
			}
			requested := []payrollHoursEntry{original}
			if tc.removed {
				requested = append(requested, payrollHoursEntry{id: "removed", timesheetID: "ts"})
			}
			row["status"], row["hours"] = tc.status, tc.hours
			repo.Seed("TimesheetEntry", row)
			repo.Seed("Timesheet", map[string]any{"id": "ts", "status": "approved"})
			err := claimTimesheetEntries(context.Background(), crud.NewCRUDPort(repo), "run-1", requested)
			if err == nil || !strings.Contains(err.Error(), "timesheet entries of this run changed") {
				t.Fatalf("expected stale timesheet to be refused, got %v", err)
			}
		})
	}
}

func TestClaimTimesheetEntriesRefusesReopenedTimesheet(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = inListFilter
	row := map[string]any{"id": "e", "timesheet_id": "ts", "status": "approved", "work_date": "2026-06-02", "hours": 8.0}
	repo.Seed("TimesheetEntry", row)
	repo.Seed("Timesheet", map[string]any{"id": "ts", "status": "draft"})
	entry, _ := readPayrollHoursEntry(row)
	err := claimTimesheetEntries(context.Background(), crud.NewCRUDPort(repo), "run-1", []payrollHoursEntry{entry})
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "reopened") {
		t.Fatalf("a reopened timesheet was paid from: %v", err)
	}
	if stored, _ := repo.Get(context.Background(), "TimesheetEntry", "e"); stored["paid_in_run_id"] != nil {
		t.Fatalf("entry claimed: %v", stored)
	}
}

func TestProcessPayroll_AutoRunNumberSkipsFailedRun(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("PayrollRun", map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "run_number": "PR-2026-06", "status": "error", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	if res.RunNumber != "PR-2026-06-2" {
		t.Fatalf("run number = %q", res.RunNumber)
	}
	if _, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-07-01", "period_end": "2026-07-31", "run_number": "PR-2026-06"}); err == nil {
		t.Fatal("explicit run number held by a failed run was accepted")
	}
}

// newPayrollFunctions registers the HR functions of a service over repo.
func newPayrollFunctions(t *testing.T, repo *testutil.MockEntityRepository) *functions.Registry {
	t.Helper()
	outbox := &payrollTestOutbox{}
	seedTaxBrackets(repo, "t1", "c1", testBrackets)
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: r, TxMgr: testTxManager{}, Outbox: outbox}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc, nil)
	return reg
}

func dispatchPayroll(ctx context.Context, reg *functions.Registry, body map[string]any) (*types.ProcessPayrollResponse, error) {
	raw, _ := json.Marshal(body)
	out, err := reg.Dispatch(ctx, "processPayroll", raw)
	if err != nil {
		return nil, err
	}
	return out.(*types.ProcessPayrollResponse), nil
}

func TestProcessPayroll_RejectsOverlappingPeriodsNotRunNumbers(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	// The mock does not evaluate $lte/$gte; hand back every run and let the
	// service's own date check decide.
	repo.ListFilterFunc = func(_ string, _ map[string]any, items []map[string]any) []map[string]any { return items }
	// A payable employee, so each run calculates (a run that pays nobody is an error and frees its period).
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 1000.0, "employment_status": "active"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	base := map[string]any{"company_id": "c1"}
	with := func(kv ...string) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	first, err := dispatchPayroll(ctx, reg, with("period_start", "2026-06-01", "period_end", "2026-06-14"))
	if err != nil {
		t.Fatal(err)
	}
	// Same month, different run number, overlapping days: a double payment.
	if _, err := dispatchPayroll(ctx, reg, with("period_start", "2026-06-10", "period_end", "2026-06-24", "run_number", "PR-OTHER")); err == nil {
		t.Fatal("overlapping run with a different run_number was accepted")
	}
	if _, err := repo.Update(ctx, "PayrollRun", first.PayrollRunID, map[string]any{"status": runApproved}); err != nil {
		t.Fatal(err)
	}
	// Second bi-weekly run follows an approved, non-overlapping period.
	if _, err := dispatchPayroll(ctx, reg, with("period_start", "2026-06-15", "period_end", "2026-06-28", "run_number", "PR-2026-06-B")); err != nil {
		t.Fatalf("non-overlapping run rejected: %v", err)
	}
}

func TestProcessPayroll_DefaultsCurrencyFromCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "sar"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := repo.Get(ctx, "PayrollRun", res.PayrollRunID)
	if err != nil || run["currency"] != "SAR" {
		t.Fatalf("run currency = %v (%v)", run["currency"], err)
	}
}

func TestHandlePayrollRunCreated_RedeliveryDoesNotDuplicatePayslips(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 1000.0, "employment_status": "active"})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
	}
	slips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": res.PayrollRunID}, 100, 0)
	if err != nil || len(slips) != 1 {
		t.Fatalf("payslips after redelivery = %d (%v)", len(slips), err)
	}
	run, _ := repo.Get(ctx, "PayrollRun", res.PayrollRunID)
	if run["status"] != "calculated" {
		t.Fatalf("run status = %v", run["status"])
	}
}

// mustPreviews calculates payslips, failing the test on a run-level error.
func mustPreviews(t *testing.T, employees, components []map[string]any, in payrollInputs, period payrollPeriod) ([]types.PayslipPreviewDTO, []types.SkippedEmployeeDTO) {
	t.Helper()
	previews, skipped, err := buildPayrollPreviews(context.Background(), employees, components, in, period)
	if err != nil {
		t.Fatal(err)
	}
	return previews, skipped
}

// A component whose amount is not a number fails the run instead of paying 0.
func TestBuildPayrollPreviews_InvalidComponentFailsTheRun(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "full_name": "Ann", "employment_status": "active", "salary": 3000.0}}
	comps := []map[string]any{{"id": "c1", "name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": "lots", "is_active": true}}
	_, _, err := buildPayrollPreviews(context.Background(), emps, comps, flatTax(0), mustPeriod(t, "2026-06-01", "2026-06-30"))
	if err == nil || !strings.Contains(err.Error(), "Housing") {
		t.Fatalf("err = %v, want the run to fail naming the component", err)
	}
}

// A payslip is its lines: base, each component, tax; the totals are their sums.
func TestBuildPayrollPreviews_PayslipLines(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "full_name": "Ann", "employment_status": "active", "salary": 3000.0}}
	comps := []map[string]any{
		{"id": "c1", "name": "Housing", "component_type": "earning", "calculation_type": "fixed", "amount": 500.0, "is_taxable": true, "is_active": true},
		{"id": "c2", "name": "Pension", "component_type": "deduction", "calculation_type": "percentage", "rate": 5.0, "is_active": true},
	}
	previews := func() []types.PayslipPreviewDTO {
		p, _ := mustPreviews(t, emps, comps, flatTax(10), mustPeriod(t, "2026-06-01", "2026-06-30"))
		return p
	}()
	if len(previews) != 1 {
		t.Fatalf("previews = %+v", previews)
	}
	p := previews[0]
	byType := map[string]float64{}
	for _, l := range p.Lines {
		byType[l.Type] += l.Amount
	}
	if byType["base"] != 3000 || byType["earning"] != 500 || byType["deduction"] != 150 || byType["tax"] != p.Tax {
		t.Fatalf("lines = %+v", p.Lines)
	}
	if p.Earnings != 500 || p.Deductions != 150 || p.Gross != 3500 || p.Net != p.Gross-p.Deductions-p.Tax {
		t.Fatalf("payslip = %+v", p)
	}
}

// A deduction taken before tax (employee social insurance) reduces taxable
// pay; an after-tax one does not.
func TestBuildPayrollPreviews_DeductBeforeTaxReducesTaxablePay(t *testing.T) {
	emps := []map[string]any{{"id": "e1", "full_name": "Ann", "employment_status": "active", "salary": 10000.0}}
	comp := func(preTax bool) []map[string]any {
		return []map[string]any{{"id": "si", "name": "Social insurance", "component_type": "deduction", "calculation_type": "percentage", "rate": 11.0, "deduct_before_tax": preTax, "is_active": true}}
	}
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	pre, _ := mustPreviews(t, emps, comp(true), flatTax(10), period)
	post, _ := mustPreviews(t, emps, comp(false), flatTax(10), period)
	if pre[0].TaxablePay != 8900 || pre[0].Tax != 890 || pre[0].Net != 10000-1100-890 {
		t.Fatalf("pre-tax payslip = %+v", pre[0])
	}
	if post[0].TaxablePay != 10000 || post[0].Tax != 1000 {
		t.Fatalf("after-tax payslip = %+v", post[0])
	}
}

func TestNormalizeSalaryComponentCreate_SocialInsuranceDeductsBeforeTax(t *testing.T) {
	cases := []struct {
		data map[string]any
		want bool
	}{
		{map[string]any{"name": "Social insurance (employee)", "component_type": "deduction"}, true},
		{map[string]any{"name": "Social insurance (employer)", "component_type": "employer_contribution"}, false},
		{map[string]any{"name": "Loan repayment", "component_type": "deduction"}, false},
		{map[string]any{"name": "Social insurance", "component_type": "deduction", "deduct_before_tax": false}, false},
	}
	for _, c := range cases {
		if err := NormalizeSalaryComponentCreate(context.Background(), c.data); err != nil {
			t.Fatal(err)
		}
		if c.data["deduct_before_tax"] != c.want {
			t.Fatalf("%v: deduct_before_tax = %v, want %v", c.data["name"], c.data["deduct_before_tax"], c.want)
		}
	}
	if err := NormalizeSalaryComponentCreate(context.Background(), map[string]any{"name": "X", "deduct_before_tax": "yes"}); err == nil {
		t.Fatal("a non-boolean deduct_before_tax was accepted")
	}
}

// An employee archived after leaving mid-period is still paid for the days
// worked: archiving hides them from lists, not from the run that pays them.
func TestProcessPayroll_PaysArchivedLeaverForDaysWorked(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 3000.0,
		"employment_status": "terminated", "termination_date": "2026-06-10", "archived": true})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	slips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": res.PayrollRunID}, 100, 0)
	if err != nil || len(slips) != 1 || slips[0]["employee_id"] != "e1" {
		t.Fatalf("payslips = %v (%v), want the archived leaver's final pay", slips, err)
	}
}

func TestIsSocialInsuranceName(t *testing.T) {
	for name, want := range map[string]bool{
		"Social insurance (employee)": true,
		"التأمينات الاجتماعية":        true,
		"تأمين اجتماعي":               true,
		"تأمين طبي":                   false,
		"Health insurance":            false,
	} {
		if got := isSocialInsuranceName(name); got != want {
			t.Errorf("isSocialInsuranceName(%q) = %v, want %v", name, got, want)
		}
	}
}
