package workflow

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A run's approval request names whoever caused the run's event as its
// requester, so the Approvals inbox shows "Requested by".
func TestRunApprovalRequestRecordsTheRequester(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := testutil.ScopedContext(t, "t1", "c1", "", "")
	id, err := runApprovals{crud: crud.NewCRUDPort(repo)}.RequestApproval(ctx, workflowsvc.RunApprovalRequest{
		ExecutionID: "exec-1", WorkflowID: "wf-1", WorkflowName: "New customer approval",
		Ask: nodes.ApprovalAsk{Title: "Approve", ApproverType: nodes.ApproverRole, Approver: "manager", RequesterIDs: []string{"user-amira"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "ApprovalWorkflow", id)
	if err != nil || row["created_by_id"] != "user-amira" {
		t.Fatalf("request = %v (%v), want created_by_id user-amira", row, err)
	}
}

// A step may name one of the company's custom roles (by id or name) when the
// role is based on one that can approve: the request then waits for that
// role, stored by id with its base. A role nobody could decide with is
// refused, so the run fails at the step instead of waiting forever.
func TestRunApprovalRequestResolvesCustomRoles(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := testutil.ScopedContext(t, "t1", "c1", "", "")
	repo.Seed("Role", map[string]any{"id": "role-lead", "tenant_id": "t1", "company_id": "c1", "name": "Shift lead",
		"base_role_type": "supervisor", "is_system_role": false, "is_active": true})
	repo.Seed("Role", map[string]any{"id": "role-greeter", "tenant_id": "t1", "company_id": "c1", "name": "Greeter",
		"base_role_type": "cashier", "is_system_role": false, "is_active": true})
	approvals := runApprovals{crud: crud.NewCRUDPort(repo)}

	id, err := approvals.RequestApproval(ctx, workflowsvc.RunApprovalRequest{
		ExecutionID: "exec-2", WorkflowID: "wf-1", WorkflowName: "Refund approval",
		Ask: nodes.ApprovalAsk{Title: "Approve refund", ApproverType: nodes.ApproverRole, Approver: "shift lead",
			EscalateAfterHours: 4, EscalateToRole: "manager"},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "ApprovalWorkflow", id)
	if err != nil {
		t.Fatal(err)
	}
	snap := approvalchain.SnapshotOf(row)
	if snap == nil || len(snap.Stages) != 1 {
		t.Fatalf("request = %v", row)
	}
	want := approvalchain.Approver{Type: approvalchain.ApproverRole, Role: "role-lead", BaseRole: "supervisor", Name: "Shift lead"}
	if snap.Stages[0].Approver != want || snap.Stages[0].EscalateTo == nil || snap.Stages[0].EscalateTo.Role != "manager" {
		t.Fatalf("stage = %#v, want approver %#v escalating to manager", snap.Stages[0], want)
	}

	for _, role := range []string{"greeter", "cashier", "finance"} {
		if _, err := approvals.RequestApproval(ctx, workflowsvc.RunApprovalRequest{
			ExecutionID: "exec-3", WorkflowID: "wf-1",
			Ask: nodes.ApprovalAsk{Title: "x", ApproverType: nodes.ApproverRole, Approver: role},
		}); !apperr.IsBadRequest(err) {
			t.Fatalf("role %q: err = %v, want a validation error", role, err)
		}
	}
}
