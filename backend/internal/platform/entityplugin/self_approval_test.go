package entityplugin

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRejectSelfApproval(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", UserID: "u1", EmployeeID: "e1", Role: "manager"})
	if err := RejectSelfApproval(ctx, Reviewers{}, map[string]any{"employee_id": "e1"}, "timesheet"); err == nil {
		t.Fatal("own employee record approved")
	}
	if err := RejectSelfApproval(ctx, Reviewers{}, map[string]any{"created_by": "u1"}, "expense report"); err == nil {
		t.Fatal("own created record approved")
	}
	if err := RejectSelfApproval(ctx, Reviewers{}, map[string]any{"employee_id": "e2", "created_by": "u2"}, "timesheet"); err != nil {
		t.Fatalf("someone else's record rejected: %v", err)
	}
}

// The refusal says why: the reviewer's own record, or one they entered for
// someone else (another reviewer must decide it).
func TestRejectSelfApprovalNamesTheReason(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", UserID: "u1", EmployeeID: "e1", Role: "manager"})
	for data, want := range map[string]string{
		"e1": "you cannot approve your own timesheet",
		"u1": "you cannot approve a timesheet you entered; another approver must review it",
	} {
		rec := map[string]any{"employee_id": data}
		if data == "u1" {
			rec = map[string]any{"employee_id": "e2", "created_by_id": "u1"}
		}
		err := RejectSelfApproval(ctx, Reviewers{}, rec, "timesheet")
		if got := apperr.ClientMessage(err); got != want {
			t.Errorf("message = %q, want %q", got, want)
		}
	}
}
