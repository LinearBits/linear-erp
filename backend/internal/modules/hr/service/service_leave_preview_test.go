package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPreviewLeaveRequest_CountsWorkingDaysAndBooksNothing(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)

	// Wed 30 Dec 2026 – Sun 3 Jan 2027 under the default Fri/Sat weekend.
	got, err := svc.PreviewLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 12, 30), EndDate: day(2027, 1, 3)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Days != 3 || got.DaysByYear["2026"] != 2 || got.DaysByYear["2027"] != 1 || got.StartDate != "2026-12-30" || got.EndDate != "2027-01-03" {
		t.Fatalf("preview = %+v", got)
	}
	rows, _, err := repo.List(ctx, "LeaveRequest", map[string]any{"employee_id": "e1"}, 10, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("preview booked %d requests (%v)", len(rows), err)
	}
}

func TestPreviewLeaveRequest_RefusesWhatCreateRefuses(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-approved", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "approved", "leave_type_id": "annual",
		"start_date": day(2026, 7, 6), "end_date": day(2026, 7, 10),
	})
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)
	for name, req := range map[string]types.CreateLeaveRequest{
		"overlap":       {EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 9), EndDate: day(2026, 7, 12)},
		"weekend only":  {EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 3), EndDate: day(2026, 7, 4)},
		"end before":    {EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2026, 7, 14), EndDate: day(2026, 7, 13)},
		"no leave type": {EmployeeID: "e1", StartDate: day(2026, 7, 14), EndDate: day(2026, 7, 14)},
	} {
		if _, err := svc.PreviewLeaveRequest(ctx, req); err == nil {
			t.Errorf("%s: preview accepted %+v", name, req)
		}
	}
}

// The preview says what the request leaves of the balance, and which of its
// days are unpaid, as the request form shows them.
func TestPreviewLeaveRequest_ShowsBalanceAfterAndUnpaidDays(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.Seed("LeaveType", map[string]any{"id": "unpaid", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Unpaid", "days_per_year": 0.0, "is_paid": false})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveBalance", map[string]any{"id": "b1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "leave_type_id": "annual", "year": 2030, "balance": 10.0, "used_days": 11.0})
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)

	// Sun 3 – Tue 5 March 2030: three working days.
	paid, err := svc.PreviewLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 5)})
	if err != nil {
		t.Fatal(err)
	}
	if paid.WorkingDays != 3 || paid.PaidDays != 3 || paid.UnpaidDays != 0 ||
		paid.BalanceBefore == nil || *paid.BalanceBefore != 10 || paid.BalanceAfter == nil || *paid.BalanceAfter != 7 {
		t.Fatalf("paid preview = %+v", paid)
	}
	unpaid, err := svc.PreviewLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "unpaid", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 5)})
	if err != nil {
		t.Fatal(err)
	}
	if unpaid.UnpaidDays != 3 || unpaid.PaidDays != 0 || unpaid.BalanceBefore != nil || unpaid.BalanceAfter != nil {
		t.Fatalf("unpaid preview = %+v", unpaid)
	}
}

func TestYearSpanningLeaveAccountsForCarryOverReduction(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{
		"id": "annual", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Annual", "days_per_year": 21.0, "carry_over_max_days": 5.0, "is_paid": true,
	})
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "tenant-test", "company_id": "company-test"})
	repo.Seed("LeaveBalance",
		map[string]any{"id": "b26", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "leave_type_id": "annual", "year": 2026, "balance": 10.0, "used_days": 11.0},
		map[string]any{"id": "b27", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "leave_type_id": "annual", "year": 2027, "balance": 26.0, "used_days": 0.0},
	)
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)
	lt, _ := repo.Get(ctx, "LeaveType", "annual")
	// Taking 8 days in 2026 leaves 2 (<5 carry cap), reducing 2027 from 26 -> 23.
	daysByYear := map[int]float64{2026: 8, 2027: 24}
	avail, err := svc.simulateLeaveAvailability(ctx, lt, "e1", daysByYear, day(2027, 2, 10))
	if err != nil {
		t.Fatal(err)
	}
	if avail[2026] != 10 || avail[2027] != 23 {
		t.Fatalf("simulated availability = %v, want {2026:10 2027:23}", avail)
	}
	if err := svc.refuseOverBalance(ctx, "e1", "annual", daysByYear, day(2027, 2, 10)); err == nil {
		t.Fatal("year-spanning leave exceeding reduced carry-over must be refused before approval")
	}
}
