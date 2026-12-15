package service

import (
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func leaveFixture(t *testing.T, status string, start, end time.Time) *testutil.MockEntityRepository {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "staff-user"})
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": status, "leave_type_id": "annual",
		"start_date": start, "end_date": end,
	})
	return repo
}

func TestApproveLeaveRequest_ProvisionsBalanceFromLeaveType(t *testing.T) {
	year := time.Now().Year() + 1
	// The expected day count uses the same Fri/Sat calendar as the service.
	start, end := day(year, 3, 1), day(year, 3, 3)
	repo := leaveFixture(t, "pending", start, end)
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	want, _ := leaveDaysByYear(start, end, workCalendar{weekend: defaultWeekend})
	rows, _, err := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("balances = %v (%v)", rows, err)
	}
	if rows[0]["balance"] != 21-want || rows[0]["used_days"] != want {
		t.Fatalf("balance row = %v, want %v used of 21", rows[0], want)
	}
}

func TestApproveLeaveRequest_RejectsNewCompanyHoliday(t *testing.T) {
	start := day(2027, time.January, 4)
	repo := leaveFixture(t, "pending", start, start)
	repo.ListFilterFunc = equalityListFilter
	seedHoliday(repo, "h1", "company-test", "2027-01-04")
	ctx := testutil.AdminContext(t)
	if _, err := newLeaveTestService(repo).ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("a pending request must not be approved after its only working day becomes a holiday")
	}
	row, err := repo.Get(ctx, "LeaveRequest", "lr1")
	if err != nil || row["status"] != "pending" {
		t.Fatalf("request after refused approval = %v, %v", row, err)
	}
}

func TestLeaveRequestUsesEmployeeHireAndTerminationDates(t *testing.T) {
	repo := leaveFixture(t, "rejected", day(2027, 1, 11), day(2027, 1, 11))
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employment_status": "active", "hire_date": "2027-01-11", "termination_date": "2027-01-14",
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	for _, tc := range []struct {
		date time.Time
		want string
	}{
		{day(2027, 1, 10), "before the employee's hire date"},
		{day(2027, 1, 17), "beyond the employee's termination date"},
	} {
		req := types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: tc.date, EndDate: tc.date}
		if _, err := svc.PreviewLeaveRequest(ctx, req); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("preview error = %v, want %s", err, tc.want)
		}
		if _, err := svc.CreateLeaveRequest(ctx, req); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("request error = %v, want %s", err, tc.want)
		}
	}
}

func TestApproveLeaveRechecksTerminationAndHRCanWithdrawPendingLeave(t *testing.T) {
	start := day(2027, time.January, 4)
	repo := leaveFixture(t, "pending", start, start)
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employment_status": "terminated", "termination_date": "2027-01-03",
	})
	ctx := testutil.AdminContext(t)
	svc := newLeaveTestService(repo)
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err == nil ||
		!strings.Contains(err.Error(), "beyond the employee's termination date") {
		t.Fatalf("approving leave outside employment: %v", err)
	}
	balances, _, err := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 10, 0)
	if err != nil || len(balances) != 0 {
		t.Fatalf("refused approval drew a balance: %v, %v", balances, err)
	}
	cancelled, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"})
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("withdrawing a former employee's invalid request: %v, %v", cancelled, err)
	}
}

func TestLeaveReview_RefusesTheEmployeesOwnUser(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 4))
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "manager")
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err == nil {
		t.Fatal("the employee's own user approved their leave")
	}
	if _, err := svc.RejectLeaveRequest(ctx, types.RejectLeaveRequest{ID: "lr1", Reason: "no"}); err == nil {
		t.Fatal("the employee's own user rejected their leave")
	}
	if _, err := svc.RejectLeaveRequest(testutil.AdminContext(t), types.RejectLeaveRequest{ID: "lr1", Reason: "  "}); err == nil {
		t.Fatal("rejected without a reason")
	}
}

func TestCancelLeaveRequest(t *testing.T) {
	ctx := testutil.AdminContext(t)
	t.Run("pending is withdrawn", func(t *testing.T) {
		repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 4))
		got, err := newLeaveTestService(repo).CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"})
		if err != nil || got.Status != "cancelled" {
			t.Fatalf("got %v err %v", got, err)
		}
	})
	t.Run("future approved leave returns its days", func(t *testing.T) {
		start, end := day(2030, 3, 3), day(2030, 3, 5)
		repo := leaveFixture(t, "approved", start, end)
		days, _ := leaveDaysByYear(start, end, workCalendar{weekend: defaultWeekend})
		lr, _ := repo.Get(ctx, "LeaveRequest", "lr1")
		lr["deducted_days"] = map[string]any{"2030": days}
		repo.Seed("LeaveRequest", lr)
		repo.Seed("LeaveBalance", map[string]any{
			"id": "lb", "tenant_id": "tenant-test", "company_id": "company-test",
			"employee_id": "e1", "leave_type_id": "annual", "year": 2030, "balance": 21 - days, "used_days": days,
		})
		if _, err := newLeaveTestService(repo).CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err != nil {
			t.Fatal(err)
		}
		row, _ := repo.Get(ctx, "LeaveBalance", "lb")
		if row["balance"] != 21.0 || row["used_days"] != 0.0 {
			t.Fatalf("balance not restored: %v", row)
		}
	})
	t.Run("started or decided leave stays", func(t *testing.T) {
		for _, tc := range []struct {
			status     string
			start, end time.Time
		}{
			{"approved", day(2020, 3, 3), day(2020, 3, 4)},
			{"rejected", day(2030, 3, 3), day(2030, 3, 4)},
			{"cancelled", day(2030, 3, 3), day(2030, 3, 4)},
		} {
			repo := leaveFixture(t, tc.status, tc.start, tc.end)
			if _, err := newLeaveTestService(repo).CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: "lr1"}); err == nil {
				t.Fatalf("%s leave from %s was cancelled", tc.status, tc.start.Format("2006-01-02"))
			}
		}
	})
}

func TestCompanyCalendar_InvalidWeekendSettingFails(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "settings": map[string]any{"weekend_days": []any{"funday"}}})
	svc := newLeaveTestService(repo).(*DefaultService)
	if _, err := svc.callerCompanyCalendar(testutil.AdminContext(t), day(2030, 1, 1), day(2030, 1, 31)); err == nil {
		t.Fatal("an invalid weekend setting was silently replaced by the default")
	}
}

func TestEmployeeSaveKeepsThePersonAndTheJob(t *testing.T) {
	data := map[string]any{
		"full_name": "  Ada Lovelace ", "email": "ada@example.com",
		"job_title": "Engineer", "employment_status": "Active", "salary": 3000.0,
	}
	if err := employeeBeforeCreate(testutil.AdminContext(t), data); err != nil {
		t.Fatal(err)
	}
	if data["employment_status"] != "active" || data["salary"] != 3000.0 {
		t.Fatalf("person and pay = %v", data)
	}
	if err := employeeBeforeCreate(testutil.AdminContext(t), map[string]any{"status": "paid"}); err == nil {
		t.Fatal("a payroll status must be refused")
	}
	if err := employeeBeforeCreate(testutil.AdminContext(t), map[string]any{"full_name": "A", "is_tenant_admin": true}); err == nil {
		t.Fatal("an employee save must not grant tenant-admin rights")
	}
	// An edit form echoes the stored flags: they are dropped, never written.
	echoed := map[string]any{"job_title": "Lead", "is_tenant_admin": true, "is_system_user": false, "is_system": nil}
	if err := employeeBeforeUpdate(testutil.AdminContext(t), "e1", echoed); err != nil {
		t.Fatalf("an edit that echoes the stored flags: %v", err)
	}
	if len(echoed) != 1 || echoed["job_title"] != "Lead" {
		t.Fatalf("system flags were kept in the update: %v", echoed)
	}
	if err := employeeBeforeUpdate(testutil.AdminContext(t), "e1", map[string]any{"job_title": "Lead"}); err != nil {
		t.Fatalf("job title: %v", err)
	}
}

func TestNormalizeEmployee(t *testing.T) {
	cases := []struct {
		name   string
		data   map[string]any
		create bool
		ok     bool
	}{
		{"defaults on create", map[string]any{"full_name": "A"}, true, true},
		{"unknown status", map[string]any{"employment_status": "suspended"}, false, false},
		{"unknown salary type", map[string]any{"salary_type": "weekly"}, false, false},
		{"negative salary", map[string]any{"salary": -1.0}, false, false},
		{"hourly needs a rate", map[string]any{"salary_type": "hourly"}, true, false},
		{"hourly with rate", map[string]any{"salary_type": "hourly", "hourly_rate": "12.5"}, true, true},
		{"termination before hire", map[string]any{"hire_date": "2026-05-01", "termination_date": "2026-04-30"}, false, false},
		{"known employment type", map[string]any{"employment_type": "Part_Time"}, false, true},
		{"unknown employment type", map[string]any{"employment_type": "seasonal"}, false, false},
		{"cleared employment type", map[string]any{"employment_type": ""}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.create {
				err = employeeBeforeCreate(testutil.AdminContext(t), tc.data)
			} else {
				err = employeeBeforeUpdate(testutil.AdminContext(t), "e1", tc.data)
			}
			if (err == nil) != tc.ok {
				t.Fatalf("err=%v want ok=%v", err, tc.ok)
			}
		})
	}
	data := map[string]any{"full_name": "A", "salary": 3000.0}
	_ = employeeBeforeCreate(testutil.AdminContext(t), data)
	if data["employment_status"] != "active" || data["salary_type"] != salaryTypeMonthly || data["salary"] != 3000.0 {
		t.Fatalf("create defaults = %v", data)
	}
}

func TestNormalizeEmployee_DatesAreCalendarDays(t *testing.T) {
	data := map[string]any{"hire_date": "2026-05-01T00:00:00Z", "termination_date": "", "date_of_birth": "1990-02-03"}
	if err := employeeBeforeUpdate(testutil.AdminContext(t), "e1", data); err != nil {
		t.Fatal(err)
	}
	if data["hire_date"] != "2026-05-01" || data["termination_date"] != nil || data["date_of_birth"] != "1990-02-03" {
		t.Fatalf("dates = %v", data)
	}
	if err := employeeBeforeUpdate(testutil.AdminContext(t), "e1", map[string]any{"hire_date": "May 1st"}); err == nil {
		t.Fatal("an unparseable hire_date was accepted")
	}
}
