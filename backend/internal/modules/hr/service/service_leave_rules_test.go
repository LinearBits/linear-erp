package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func newLeaveTestService(repo *testutil.MockEntityRepository) Service {
	r := pluginkit.NewServiceRegistry()
	r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: r, TxMgr: testTxManager{}}))
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestLeaveDaysByYear_SplitsAtYearEndAndIgnoresClockTime(t *testing.T) {
	loc := time.FixedZone("EET", 2*3600)
	// Wed 30 Dec 2026 – Sat 2 Jan 2027; Saturday is a weekend day.
	satSun := map[time.Weekday]bool{time.Saturday: true, time.Sunday: true}
	total, byYear := leaveDaysByYear(time.Date(2026, 12, 30, 23, 0, 0, 0, loc), time.Date(2027, 1, 2, 1, 0, 0, 0, time.UTC), workCalendar{weekend: satSun})
	if total != 3 || byYear[2026] != 2 || byYear[2027] != 1 {
		t.Fatalf("total=%v byYear=%v", total, byYear)
	}
}

func TestLeaveDaysByYear_ExcludesCompanyWeekend(t *testing.T) {
	// Fri 3 Jul – Mon 6 Jul 2026.
	if !defaultWeekend[time.Friday] || !defaultWeekend[time.Saturday] || defaultWeekend[time.Sunday] {
		t.Fatalf("default weekend = %v, want Friday+Saturday", defaultWeekend)
	}
	satSun, ok := parseWeekendDays(map[string]any{"weekend_days": []any{"saturday", "sunday"}})
	if !ok {
		t.Fatal("weekend_days not parsed")
	}
	if total, _ := leaveDaysByYear(day(2026, 7, 3), day(2026, 7, 6), workCalendar{weekend: satSun}); total != 2 {
		t.Fatalf("Sat/Sun weekend: %v working days, want 2", total)
	}
	friSat, ok := parseWeekendDays(map[string]any{"weekend_days": []any{"friday", "Sat"}})
	if !ok {
		t.Fatal("weekend_days not parsed")
	}
	if total, _ := leaveDaysByYear(day(2026, 7, 3), day(2026, 7, 6), workCalendar{weekend: friSat}); total != 2 {
		t.Fatalf("Fri/Sat weekend: %v working days, want 2 (Sun, Mon)", total)
	}
	if w, ok := parseWeekendDays(`{"weekend_days":[5,6]}`); !ok || !w[time.Friday] || !w[time.Saturday] || w[time.Sunday] {
		t.Fatalf("numeric weekend_days = %v ok=%v", w, ok)
	}
	for _, bad := range []any{nil, map[string]any{}, map[string]any{"weekend_days": []any{"funday"}}, map[string]any{"weekend_days": []any{7.0}}, map[string]any{"weekend_days": []any{0.0, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0}}} {
		if _, ok := parseWeekendDays(bad); ok {
			t.Fatalf("parsed invalid settings %v", bad)
		}
	}
}

func TestCreateLeaveRequest_RejectsWeekendOnlyRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	svc := newLeaveTestService(repo)
	_, err := svc.CreateLeaveRequest(testutil.AdminContext(t), types.CreateLeaveRequest{
		EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 3), EndDate: day(2026, 7, 4),
	})
	if err == nil {
		t.Fatal("a Friday–Saturday request was accepted under the default weekend")
	}
}

func TestCreateLeaveRequest_RejectsOverlap(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-approved", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "approved", "leave_type_id": "annual",
		"start_date": day(2026, 7, 6), "end_date": day(2026, 7, 10),
	})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-rejected", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "rejected", "leave_type_id": "annual",
		"start_date": day(2026, 7, 13), "end_date": day(2026, 7, 14),
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 10), EndDate: day(2026, 7, 11)}); err == nil {
		t.Fatal("overlapping leave request was accepted")
	}
	// Days covered only by a rejected request are free.
	if _, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 13), EndDate: day(2026, 7, 14)}); err != nil {
		t.Fatalf("non-overlapping request rejected: %v", err)
	}
}

func TestApproveLeaveRequest_SplitsBalanceAcrossYears(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "annual",
		"start_date": day(2026, 12, 30), "end_date": day(2027, 1, 3),
	})
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	for _, y := range []int{2026, 2027} {
		repo.Seed("LeaveBalance", map[string]any{
			"id": "lb" + time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006"), "tenant_id": "tenant-test", "company_id": "company-test",
			"employee_id": "e1", "leave_type_id": "annual", "year": y, "balance": 10.0, "used_days": 0.0,
		})
	}
	svc := newLeaveTestService(repo)
	ctx := testutil.AdminContext(t)
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: "lr1"}); err != nil {
		t.Fatal(err)
	}
	// Wed 30 Dec – Sun 3 Jan under the default Fri/Sat weekend: two working
	// days in 2026, one (Sunday) in 2027.
	for id, want := range map[string]float64{"lb2026": 8, "lb2027": 9} {
		row, err := repo.Get(ctx, "LeaveBalance", id)
		if err != nil || row["balance"] != want {
			t.Fatalf("%s balance = %v (%v), want %v", id, row["balance"], err, want)
		}
	}
}

func TestApproveLeaveRequest_UnpaidLeaveNeedsNoBalance(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveType", map[string]any{"id": "unpaid", "tenant_id": "tenant-test", "company_id": "company-test", "is_paid": false})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr1", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "unpaid",
		"start_date": day(2026, 3, 1), "end_date": day(2026, 3, 3),
	})
	svc := newLeaveTestService(repo)
	got, err := svc.ApproveLeaveRequest(testutil.AdminContext(t), types.ApproveLeaveRequest{ID: "lr1"})
	if err != nil || got.Status != "approved" {
		t.Fatalf("unpaid leave approval: %v %v", got, err)
	}
}
