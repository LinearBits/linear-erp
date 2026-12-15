package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seedLeaveChain stores an active chain for leave of 3 days or more, decided
// by supervisors.
func seedLeaveChain(repo *testutil.MockEntityRepository) {
	repo.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-leave", "name": "Long leave", "record_type": approvalchain.RecordLeaveRequest,
		"min_amount": 3.0, "is_active": true, "tenant_id": "tenant-test", "company_id": "company-test",
		"stages": []any{map[string]any{"name": "Supervisor", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1}},
	})
}

func leaveChainRequests(t *testing.T, repo *testutil.MockEntityRepository, leaveID string) []map[string]any {
	t.Helper()
	rows, err := crud.NewCRUDPort(repo).ListData(context.Background(), approvalchain.RequestEntity, map[string]any{"entity_id": leaveID}, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestLeaveChain_CoveredRequestIsDecidedOnlyByTheChain(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	seedLeaveChain(repo)
	svc := newLeaveTestService(repo)

	// Sun 3 – Tue 5 March 2030: three working days, inside the chain's range.
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 5)})
	if err != nil {
		t.Fatal(err)
	}
	requests := leaveChainRequests(t, repo, got.ID)
	if len(requests) != 1 || !approvalchain.IsChainRequest(requests[0]) || requests[0]["status"] != "pending" {
		t.Fatalf("approval requests = %#v", requests)
	}
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: got.ID}); !apperr.IsConflict(err) {
		t.Fatalf("approving around the chain: err = %v", err)
	}
	if _, err := svc.RejectLeaveRequest(ctx, types.RejectLeaveRequest{ID: got.ID, Reason: "no"}); !apperr.IsConflict(err) {
		t.Fatalf("rejecting around the chain: err = %v", err)
	}

	approver := testutil.ScopedContext(t, "tenant-test", "company-test", "sup-1", "supervisor")
	closed := map[string]any{"entity_type": approvalchain.RecordLeaveRequest, "entity_id": got.ID}
	if err := approvalchain.ApplyOutcome(approver, closed, approvalchain.StatusApproved); err != nil {
		t.Fatalf("chain approval: %v", err)
	}
	leave, _ := crud.NewCRUDPort(repo).Get(context.Background(), "LeaveRequest", got.ID)
	if leave["status"] != "approved" || leave["approved_by"] != "sup-1" {
		t.Fatalf("approved leave = %#v", leave)
	}
	balances, _, _ := repo.List(ctx, "LeaveBalance", map[string]any{"employee_id": "e1"}, 10, 0)
	if len(balances) != 1 || balances[0]["used_days"] != 3.0 {
		t.Fatalf("balance after the chain approved = %#v", balances)
	}
}

func TestLeaveChain_RejectionKeepsTheReasonAndWithdrawalCancelsTheRequest(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	seedLeaveChain(repo)
	svc := newLeaveTestService(repo)
	approver := testutil.ScopedContext(t, "tenant-test", "company-test", "sup-1", "supervisor")

	first, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 5)})
	if err != nil {
		t.Fatal(err)
	}
	closed := map[string]any{"entity_type": approvalchain.RecordLeaveRequest, "entity_id": first.ID,
		"approvals": []any{map[string]any{"decision": "rejected", "reason": "Stock count week"}}}
	if err := approvalchain.ApplyOutcome(approver, closed, approvalchain.StatusRejected); err != nil {
		t.Fatalf("chain rejection: %v", err)
	}
	leave, _ := crud.NewCRUDPort(repo).Get(context.Background(), "LeaveRequest", first.ID)
	if leave["status"] != "rejected" || leave["rejection_reason"] != "Stock count week" {
		t.Fatalf("rejected leave = %#v", leave)
	}

	second, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 10), EndDate: day(2030, 3, 12)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelLeaveRequest(ctx, types.CancelLeaveRequest{ID: second.ID}); err != nil {
		t.Fatal(err)
	}
	requests := leaveChainRequests(t, repo, second.ID)
	if len(requests) != 1 || requests[0]["status"] != approvalchain.StatusCancelled {
		t.Fatalf("approval request of a withdrawn leave = %#v", requests)
	}
}

func TestLeaveChain_UncoveredRequestGoesToTheCompanyAdmins(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	seedLeaveChain(repo)
	svc := newLeaveTestService(repo)
	// One working day: below the stored chain's range, and e1 has no manager.
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 3)})
	if err != nil {
		t.Fatal(err)
	}
	requests := leaveChainRequests(t, repo, got.ID)
	snap := approvalchain.SnapshotOf(requests[0])
	if len(requests) != 1 || snap == nil || snap.ID != defaultLeaveChainID ||
		snap.Stages[0].Approver != (approvalchain.Approver{Type: approvalchain.ApproverRole, Role: approvalchain.RoleCompanyAdmin}) {
		t.Fatalf("approval requests = %#v", requests)
	}
	if _, err := svc.ApproveLeaveRequest(ctx, types.ApproveLeaveRequest{ID: got.ID}); !apperr.IsConflict(err) {
		t.Fatalf("approving around the default chain: err = %v", err)
	}
}

func TestLeaveChain_UncoveredRequestGoesToTheManagerThenTheAdmins(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	repo.Seed("Employee", map[string]any{"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "manager-user"})
	if _, err := repo.Update(ctx, "Employee", "e1", map[string]any{"manager_id": "m1"}); err != nil {
		t.Fatal(err)
	}
	testRoleAssignments = [][2]string{{"manager-user", "manager"}}
	t.Cleanup(func() { testRoleAssignments = nil })
	svc := newLeaveTestService(repo)
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 3)})
	if err != nil {
		t.Fatal(err)
	}
	requests := leaveChainRequests(t, repo, got.ID)
	if len(requests) != 1 {
		t.Fatalf("approval requests = %#v", requests)
	}
	stage := approvalchain.SnapshotOf(requests[0]).Stages[0]
	if stage.Approver.UserID != "manager-user" || stage.EscalateTo == nil || stage.EscalateTo.Role != approvalchain.RoleCompanyAdmin || stage.SLAHours != hrsettings.Defaults().LeaveManagerHours {
		t.Fatalf("manager stage = %#v", stage)
	}
	// The manager decides; the company admins only once the stage escalates.
	manager := approvalchain.Actor{UserID: "manager-user", Role: "staff"}
	if err := approvalchain.Authorize(requests[0], manager); err != nil {
		t.Fatalf("manager refused: %v", err)
	}
	if err := approvalchain.Authorize(requests[0], approvalchain.Actor{UserID: "admin-2", Role: approvalchain.RoleCompanyAdmin}); err == nil {
		t.Fatal("an admin decided the manager stage before it escalated")
	}
}

// A manager who only works the till in this company (a cashier here) has no
// Approvals inbox in it: the company administrators decide instead.
func TestLeaveChain_ManagerWhoDoesNotSuperviseHereIsSkipped(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "cancelled", day(2030, 3, 3), day(2030, 3, 3))
	repo.Seed("Employee", map[string]any{"id": "m1", "tenant_id": "tenant-test", "company_id": "company-test", "user_id": "manager-user"})
	if _, err := repo.Update(ctx, "Employee", "e1", map[string]any{"manager_id": "m1"}); err != nil {
		t.Fatal(err)
	}
	testRoleAssignments = [][2]string{{"manager-user", "cashier"}}
	t.Cleanup(func() { testRoleAssignments = nil })
	svc := newLeaveTestService(repo)
	got, err := svc.CreateLeaveRequest(ctx, types.CreateLeaveRequest{EmployeeID: "e1", LeaveTypeID: "annual", StartDate: day(2030, 3, 3), EndDate: day(2030, 3, 3)})
	if err != nil {
		t.Fatal(err)
	}
	stage := approvalchain.SnapshotOf(leaveChainRequests(t, repo, got.ID)[0]).Stages[0]
	if stage.Approver != (approvalchain.Approver{Type: approvalchain.ApproverRole, Role: approvalchain.RoleCompanyAdmin}) {
		t.Fatalf("stage = %#v", stage)
	}
}

// A leave request's events name the employee and the leave type.
func TestLeaveEventNames(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 3))
	if _, err := repo.Update(testutil.AdminContext(t), "Employee", "e1", map[string]any{"full_name": "Mai Employee"}); err != nil {
		t.Fatal(err)
	}
	svc := newLeaveTestService(repo).(*DefaultService)
	payload := map[string]any{"employee_id": "e1", "leave_type_id": "annual"}
	svc.leaveEventNames(testutil.AdminContext(t), payload)
	if payload["employee_name"] != "Mai Employee" || payload["leave_type_name"] != "Annual" {
		t.Fatalf("payload = %v", payload)
	}
}
