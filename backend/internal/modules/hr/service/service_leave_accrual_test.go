package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestLeaveAccrual_MonthlyProRatesTheHireYear(t *testing.T) {
	monthly := map[string]any{"days_per_year": 21.0, "accrual_method": "monthly"}
	for _, tc := range []struct {
		name, hire string
		year       int
		asOf       string
		wantYear   float64
		wantByAsOf float64
	}{
		// Hired on or before the 15th: the hire month counts (Jul–Dec).
		{"hired 10 July", "2026-07-10", 2026, "2026-09-15", 10.5, 5.25},
		// Hired after the 15th: earning starts the next month (Aug–Dec).
		{"hired 20 July", "2026-07-20", 2026, "2026-09-15", 8.75, 3.5},
		// The year after hiring: the whole allowance, a twelfth a month.
		{"second year", "2026-07-10", 2027, "2027-03-01", 21, 5.25},
		{"before hire", "2026-07-10", 2025, "2025-12-31", 0, 0},
		{"no hire date", "", 2026, "2026-01-01", 21, 1.75},
	} {
		t.Run(tc.name, func(t *testing.T) {
			acc := newLeaveAccrual(monthly, map[string]any{"hire_date": tc.hire})
			asOf, _ := mapDate(map[string]any{"d": tc.asOf}, "d")
			if got := acc.entitlement(tc.year); got != tc.wantYear {
				t.Errorf("entitlement(%d) = %v, want %v", tc.year, got, tc.wantYear)
			}
			if got := acc.accrued(tc.year, asOf); got != tc.wantByAsOf {
				t.Errorf("accrued(%d, %s) = %v, want %v", tc.year, tc.asOf, got, tc.wantByAsOf)
			}
		})
	}
}

func TestLeaveAccrual_NoneGrantsTheAllowanceUpFront(t *testing.T) {
	acc := newLeaveAccrual(map[string]any{"days_per_year": 21.0, "accrual_method": "none"}, map[string]any{"hire_date": "2026-07-20"})
	if acc.entitlement(2026) != 21 || acc.accrued(2026, day(2026, 1, 1)) != 21 || acc.unaccrued(2026, day(2026, 1, 1)) != 0 {
		t.Fatalf("entitlement=%v accrued=%v", acc.entitlement(2026), acc.accrued(2026, day(2026, 1, 1)))
	}
}

func accrualFixture(t *testing.T, hire string) (*testutil.MockEntityRepository, Service) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test", "hire_date": hire})
	repo.Seed("LeaveType", map[string]any{
		"id": "monthly", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual",
		"days_per_year": 12.0, "is_paid": true, "accrual_method": "monthly",
	})
	return repo, newLeaveTestService(repo)
}

// One day a month: by Thursday 5 March 2026 three days are earned.
func TestCreateLeaveRequest_RefusesDaysNotAccruedByThen(t *testing.T) {
	_, svc := accrualFixture(t, "2026-01-01")
	ctx := testutil.AdminContext(t)
	// Sun 1 – Thu 5 March: five working days (Fri+Sat weekend).
	_, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "monthly", StartDate: day(2026, 3, 1), EndDate: day(2026, 3, 5)})
	if err == nil || !(apperr.ToCode(err) == apperr.CodeValidation) || !strings.Contains(err.Error(), "3 Annual day(s) accrued") {
		t.Fatalf("err = %v, want an accrued-balance refusal", err)
	}
	// Three days fit what is earned by then; December leave fits the year.
	for _, r := range []types.CreateLeaveRequest{
		{EmployeeID: "e1", LeaveTypeID: "monthly", StartDate: day(2026, 3, 1), EndDate: day(2026, 3, 3)},
		{EmployeeID: "e1", LeaveTypeID: "monthly", StartDate: day(2026, 12, 6), EndDate: day(2026, 12, 10)},
	} {
		if _, err := svc.CreateLeaveRequest(ctx, r); err != nil {
			t.Fatalf("%v–%v: %v", r.StartDate, r.EndDate, err)
		}
	}
}

// Hired 20 July: earning starts in August, so the first week of August has
// one day earned.
func TestApproveLeaveRequest_ProRatesFromHireDate(t *testing.T) {
	repo, svc := accrualFixture(t, "2026-07-20")
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
		"status": "pending", "leave_type_id": "monthly", "start_date": day(2026, 8, 2), "end_date": day(2026, 8, 4),
	})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr2", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1",
		"status": "pending", "leave_type_id": "monthly", "start_date": day(2026, 8, 2), "end_date": day(2026, 8, 2),
	})
	ctx := testutil.AdminContext(t)
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("three days approved with one earned")
	}
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr2"}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("balances = %v (%v)", rows, err)
	}
	// The year's entitlement is Aug–Dec (5 days); one is used.
	if rows[0]["balance"] != 4.0 || rows[0]["used_days"] != 1.0 {
		t.Fatalf("balance row = %v, want balance 4 used 1", rows[0])
	}
}

func TestCompanyCalendar_RepeatingHolidayFallsInLaterYears(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	// Wed 10 June every year from 2024; 9 June only in 2024; a repeating
	// holiday first dated 2027 does not reach back into 2026.
	repo.Seed("CompanyHoliday",
		map[string]any{"id": "h1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Founding day", "holiday_date": "2024-06-10", "repeats_yearly": true},
		map[string]any{"id": "h2", "tenant_id": "tenant-test", "company_id": "company-test", "name": "One-off", "holiday_date": "2024-06-09"},
		map[string]any{"id": "h3", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Later", "holiday_date": "2027-06-11", "repeats_yearly": true},
	)
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)
	cal, err := svc.companyCalendar(ctx, "tenant-test", "company-test", day(2026, 6, 9), day(2026, 6, 14))
	if err != nil {
		t.Fatal(err)
	}
	// Tue 9, Wed 10 (holiday), Thu 11, Fri 12 + Sat 13 (weekend), Sun 14.
	total, _ := leaveDaysByYear(day(2026, 6, 9), day(2026, 6, 14), cal)
	if total != 3 {
		t.Fatalf("working days = %v, want 3 (Tue, Thu, Sun)", total)
	}
}

func TestNormalizeCompanyHoliday_RefusesRepeating29February(t *testing.T) {
	err := normalizeCompanyHoliday(map[string]any{"name": "Leap", "holiday_date": "2028-02-29", "repeats_yearly": true}, true)
	if err == nil || !(apperr.ToCode(err) == apperr.CodeValidation) {
		t.Fatalf("err = %v", err)
	}
	if err := normalizeCompanyHoliday(map[string]any{"name": "Leap", "holiday_date": "2028-02-29", "repeats_yearly": false}, true); err != nil {
		t.Fatal(err)
	}
}

func TestEmployeeArchivable_OnlyOnceEmploymentEnded(t *testing.T) {
	for status, ok := range map[string]bool{"active": false, "probation": false, "on_leave": false, "inactive": false, "terminated": true, "resigned": true} {
		err := employeeArchivable(map[string]any{"employment_status": status})
		if (err == nil) != ok {
			t.Errorf("%s: err = %v", status, err)
		}
		if err != nil && !apperr.IsConflict(err) {
			t.Errorf("%s: err = %v, want a conflict", status, err)
		}
	}
}

func TestArchivedEmployeeStaysLeaver(t *testing.T) {
	if err := archivedEmployeeStaysLeaver(map[string]any{"archived": true, "employment_status": "active"}); !apperr.IsConflict(err) {
		t.Fatalf("reactivating an archived employee: %v, want a conflict", err)
	}
	for _, row := range []map[string]any{
		{"archived": true, "employment_status": "resigned"},
		{"archived": false, "employment_status": "active"},
	} {
		if err := archivedEmployeeStaysLeaver(row); err != nil {
			t.Fatalf("%v: %v", row, err)
		}
	}
}

func TestNormalizeEmployee_KeepsAGivenTerminationDate(t *testing.T) {
	given := map[string]any{"employment_status": "terminated", "termination_date": "2026-09-30"}
	if err := normalizeEmployee(given, true); err != nil || given["termination_date"] != "2026-09-30" {
		t.Fatalf("given date: %v (%v)", given["termination_date"], err)
	}
	active := map[string]any{"employment_status": "active"}
	if err := normalizeEmployee(active, true); err != nil || active["termination_date"] != nil {
		t.Fatalf("active: %v (%v)", active["termination_date"], err)
	}
}

func TestNormalizeEmployee_WorkEmailTrimmedLowerCase(t *testing.T) {
	data := map[string]any{"email": "  Sara.Ali@Example.COM "}
	if err := normalizeEmployee(data, false); err != nil || data["email"] != "sara.ali@example.com" {
		t.Fatalf("email = %v (%v)", data["email"], err)
	}
	if err := normalizeEmployee(map[string]any{"email": "not an email"}, false); err == nil || !(apperr.ToCode(err) == apperr.CodeValidation) {
		t.Fatalf("err = %v", err)
	}
}
