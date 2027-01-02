package service

import (
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Staff without HR access see their own leave: the active leave types, their
// balance for the year and their requests, never a colleague's.
func TestGetMyLeave_ShowsOnlyTheCallersLeave(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
	repo.Seed("LeaveType", map[string]any{"id": "retired", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Retired", "is_active": false})
	repo.Seed("LeaveBalance", map[string]any{"id": "b1", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e1", "leave_type_id": "annual", "year": 2030, "balance": 18.0, "used_days": 3.0})
	repo.Seed("Employee", map[string]any{"id": "e2", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "other-user"})
	repo.Seed("LeaveRequest", map[string]any{"id": "lr2", "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": "e2", "status": "pending", "leave_type_id": "annual", "start_date": day(2030, 4, 1), "end_date": day(2030, 4, 2)})
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "staff")

	got, err := svc.GetMyLeave(ctx, types.MyLeaveRequest{Year: 2030})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.LeaveTypes) != 1 || got.LeaveTypes[0].ID != "annual" {
		t.Fatalf("leave types = %+v, want only the active one", got.LeaveTypes)
	}
	if len(got.Balances) != 1 || got.Balances[0].Balance != 18 {
		t.Fatalf("balances = %+v", got.Balances)
	}
	if len(got.Requests) != 1 || got.Requests[0].ID != "lr1" {
		t.Fatalf("requests = %+v, want only the caller's", got.Requests)
	}
}

// My Leave lists the newest requests: a long history must not push the
// latest (here the pending one) off the list.
func TestGetMyLeave_ListsTheNewestRequests(t *testing.T) {
	repo := leaveFixture(t, "approved", day(2020, 1, 5), day(2020, 1, 6))
	for i := 0; i < myLeaveRequestLimit+30; i++ {
		repo.Seed("LeaveRequest", map[string]any{
			"id": fmt.Sprintf("lr-a-%03d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"employee_id": "e1", "status": "approved", "leave_type_id": "annual",
			"start_date": day(2021, 1, 1).AddDate(0, 0, i), "end_date": day(2021, 1, 1).AddDate(0, 0, i),
		})
	}
	repo.Seed("LeaveRequest", map[string]any{
		"id": "lr-z-newest", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "status": "pending", "leave_type_id": "annual",
		"start_date": day(2030, 6, 1), "end_date": day(2030, 6, 2),
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "staff")

	got, err := svc.GetMyLeave(ctx, types.MyLeaveRequest{Year: 2030})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Requests) != myLeaveRequestLimit || got.Requests[0].ID != "lr-z-newest" {
		t.Fatalf("requests = %d, first %q; want %d newest first", len(got.Requests), got.Requests[0].ID, myLeaveRequestLimit)
	}
}

func TestGetMyLeave_ComputesAccruedAvailableForDeactivatedMonthlyType(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2099, 3, 3), day(2099, 3, 5))
	repo.Seed("LeaveType", map[string]any{
		"id": "retired-monthly", "tenant_id": "tenant-test", "company_id": "company-test",
		"name": "Retired Monthly", "is_active": false, "is_paid": true,
		"days_per_year": 12.0, "accrual_method": "monthly",
	})
	repo.Seed("LeaveBalance", map[string]any{
		"id": "b-ret", "tenant_id": "tenant-test", "company_id": "company-test",
		"employee_id": "e1", "leave_type_id": "retired-monthly", "year": 2099,
		"balance": 12.0, "used_days": 0.0,
	})
	svc := newLeaveTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "staff")

	got, err := svc.GetMyLeave(ctx, types.MyLeaveRequest{Year: 2099})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.LeaveTypes) != 1 || got.LeaveTypes[0].ID != "annual" {
		t.Fatalf("inactive type should stay hidden from LeaveTypes: %+v", got.LeaveTypes)
	}
	var retAvail float64 = -1
	for _, b := range got.Balances {
		if b.LeaveTypeID == "retired-monthly" {
			retAvail = b.Available
		}
	}
	if retAvail != 0.0 {
		t.Fatalf("deactivated monthly balance available = %v, want 0.0 for future year (balances=%+v)", retAvail, got.Balances)
	}
}
