package service

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// branchesByUser lets everybody approve till requests, each in their branches.
type branchesByUser struct {
	limitsByUser
	branches map[string][]string
}

func (b branchesByUser) BranchLimit(ctx context.Context, _, _ string) ([]string, bool) {
	branches := b.branches[tenant.FromContext(ctx).UserID]
	return branches, len(branches) > 0
}

func (branchesByUser) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

// A manager of one branch does not answer the till of another, nor a request
// that does not say which till asked.
func TestRemoteApproval_ABranchManagerAnswersOnlyTheirTills(t *testing.T) {
	approval.SetSigningSecret("pos-remote-approval-test")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register",
		map[string]any{"id": "reg-a", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "wh-a"},
		map[string]any{"id": "reg-b", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "wh-b"},
	)
	svc := newPOSTestService(repo).(*DefaultService)
	store := &fakeRemoteApprovalStore{rows: map[string]types.RemoteApproval{}}
	svc.posRepo = store
	limits := plugincaps.RoleLimits{MaxDiscountPercent: 50, CanRefund: true}
	svc.authz = branchesByUser{
		limitsByUser: limitsByUser{limits: map[string]plugincaps.RoleLimits{"mgr-a": limits, "mgr-all": limits}},
		branches:     map[string][]string{"mgr-a": {"wh-a"}},
	}
	for _, tc := range []struct {
		register string
		approver string
		allowed  bool
	}{
		{"reg-a", "mgr-a", true},
		{"reg-b", "mgr-a", false},
		{"", "mgr-a", false},
		{"reg-gone", "mgr-a", false},
		{"reg-b", "mgr-all", true},
		{"", "mgr-all", true},
	} {
		meta := map[string]any{}
		if tc.register != "" {
			meta["register_id"] = tc.register
		}
		created, err := svc.RequestRemoteApproval(remoteApprovalCtx("cashier-1", "cashier"), RemoteApprovalRequestInput{
			ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1", Metadata: meta,
		})
		if err != nil {
			t.Fatal(err)
		}
		id := created["id"].(string)
		_, err = svc.DecideRemoteApproval(remoteApprovalCtx(tc.approver, "manager"), RemoteApprovalDecisionInput{
			ID: id, Decision: "approve", ApprovalAction: approval.ActionVoidSale, ApprovalResourceID: "sale-1",
		})
		if tc.allowed && err != nil {
			t.Errorf("till %q, %s: %v", tc.register, tc.approver, err)
		}
		if !tc.allowed {
			if !isAppErr(err, apperr.IsForbidden) {
				t.Errorf("till %q, %s got %v, want a refusal", tc.register, tc.approver, err)
			}
			if got := store.rows[id].Status; got != remoteApprovalPending {
				t.Errorf("till %q: request is %s after a refused approver, want it still waiting", tc.register, got)
			}
		}
	}
	if !slices.Contains(remoteApprovalDisplayFields[:], "register_id") {
		t.Error("the till is no longer kept with a request")
	}
}
