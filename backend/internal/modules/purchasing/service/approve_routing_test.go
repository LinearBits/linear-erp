package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (f *purchasingFixture) outcomes(t *testing.T, ctx context.Context, ids ...string) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"purchase_order_ids": ids})
	out, err := f.fns.Dispatch(ctx, "getPurchaseOrderApproveOutcomes", raw)
	if err != nil {
		t.Fatalf("getPurchaseOrderApproveOutcomes: %v", err)
	}
	outcomes, _ := out.(map[string]any)["outcomes"].(map[string]string)
	m := make(map[string]any, len(outcomes))
	for k, v := range outcomes {
		m[k] = v
	}
	return m
}

// A direct approve follows the routing a submission does: when another user
// can approve the order, approving submits it for their approval.
func TestApprove_SubmitsWhenSomeoneElseApproves(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.otherApprover = true
	if got := f.outcomes(t, adminCtx(), "po-1")["po-1"]; got != ApproveOutcomeSubmit {
		t.Fatalf("outcome = %v, want submit", got)
	}
	out, err := f.act(adminCtx(), "approve")
	if err != nil {
		t.Fatal(err)
	}
	if f.status(t) != "submitted" || out["message"] != "Purchase order sent for approval" || len(f.requests(t)) != 1 {
		t.Fatalf("approve = %#v, stored %q, requests %d", out, f.status(t), len(f.requests(t)))
	}
	if got := f.outcomes(t, adminCtx(), "po-1")["po-1"]; got != ApproveOutcomePending {
		t.Fatalf("outcome once submitted = %v, want pending", got)
	}
}

// A supervisor approving is not the company's administrator: the order goes
// to its approvers.
func TestApprove_SupervisorSubmits(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	sup := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "sup-1", Role: "supervisor"})
	if got := f.outcomes(t, sup, "po-1")["po-1"]; got != ApproveOutcomeSubmit {
		t.Fatalf("outcome = %v, want submit", got)
	}
	if _, err := f.act(sup, "approve"); err != nil {
		t.Fatal(err)
	}
	if f.status(t) != "submitted" {
		t.Fatalf("stored %q, want submitted", f.status(t))
	}
}

// The only administrator approves alone, also through a chain whose stages
// they satisfy.
func TestApprove_SoleAdminApprovesThroughAChain(t *testing.T) {
	f := newPurchasingFixture(t, "draft")
	f.seedChain(true)
	if got := f.outcomes(t, adminCtx(), "po-1")["po-1"]; got != ApproveOutcomeApprove {
		t.Fatalf("outcome = %v, want approve", got)
	}
	if _, err := f.act(adminCtx(), "approve"); err != nil {
		t.Fatal(err)
	}
	if f.status(t) != "approved" || len(f.requests(t)) != 0 {
		t.Fatalf("stored %q with %d requests, want approved and none", f.status(t), len(f.requests(t)))
	}
}

// Orders past approval have no outcome.
func TestApproveOutcome_LeavesOutDecidedOrders(t *testing.T) {
	f := newPurchasingFixture(t, "approved")
	if got := f.outcomes(t, adminCtx(), "po-1", "missing"); len(got) != 0 {
		t.Fatalf("outcomes = %#v, want none", got)
	}
}
