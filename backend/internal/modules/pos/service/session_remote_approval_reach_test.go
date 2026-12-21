package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// limitsByUser lets everybody approve till requests, each to their own limit.
type limitsByUser struct {
	plugincaps.AuthorizationPort
	limits map[string]plugincaps.RoleLimits
}

func (limitsByUser) CheckPermission(context.Context, string, string) error { return nil }

func (l limitsByUser) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return l.limits[req.UserID], nil
}

// A supervisor whose own limit does not cover the discount cannot approve it:
// the request keeps waiting for a manager whose limit does, and the cashier
// never gets an approval the sale would refuse.
func TestRemoteApproval_LeavesWhatIsOverTheApproversLimitToSomebodyElse(t *testing.T) {
	svc, store := newRemoteApprovalService(t)
	svc.authz = limitsByUser{limits: map[string]plugincaps.RoleLimits{
		"sup-1": {MaxDiscountPercent: 25, CanRefund: true, MaxRefundAmount: 500},
		"mgr-1": {MaxDiscountPercent: 50, CanRefund: true},
	}}
	cashier := remoteApprovalCtx("cashier-1", "cashier")
	amount, pct := 600.0, 50.0

	for _, action := range []string{approval.ActionApplyDiscount, approval.ActionProcessReturn} {
		created, err := svc.RequestRemoteApproval(cashier, RemoteApprovalRequestInput{
			ApprovalAction: action, ApprovalResourceID: "res-1", ApprovalAmount: &amount, ApprovalDiscountPct: &pct,
		})
		if err != nil {
			t.Fatal(err)
		}
		id := created["id"].(string)
		decide := func(user, role string) error {
			_, err := svc.DecideRemoteApproval(remoteApprovalCtx(user, role), RemoteApprovalDecisionInput{
				ID: id, Decision: "approve", ApprovalAction: action, ApprovalResourceID: "res-1", ApprovalAmount: &amount,
			})
			return err
		}
		err = decide("sup-1", "supervisor")
		if !isAppErr(err, apperr.IsForbidden) || !strings.Contains(err.Error(), "your limit") {
			t.Fatalf("%s: supervisor over their limit got %v", action, err)
		}
		if got := store.rows[id].Status; got != remoteApprovalPending {
			t.Fatalf("%s: request is %s after a refused approver, want it still waiting", action, got)
		}
		if err := decide("mgr-1", "manager"); err != nil {
			t.Fatalf("%s: manager within their limit: %v", action, err)
		}
	}
}
