package service

import (
	"context"
	"strings"
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// countingAuthz is a manager port that also counts the company's other approvers.
type countingAuthz struct {
	fakeAuthz
	approvers int
	countErr  error
	calls     *int
}

func (a countingAuthz) CountCompanyApprovers(_ context.Context, req plugincaps.AuthorizeRequest, _ int) (int, error) {
	if a.calls != nil {
		*a.calls++
	}
	if req.TenantID != "t1" || req.CompanyID != "c1" || req.Resource != "commission_entries" || req.UserID == "" {
		return 1, nil
	}
	return a.approvers, a.countErr
}

func TestSoleApproverSelfApprovesManualAdjustment(t *testing.T) {
	cases := []struct {
		name       string
		role       string
		authz      plugincaps.AuthorizationPort
		reason     string
		row        map[string]any
		wantOK     bool
		wantErr    string
		wantCode   string
		wantReason string
	}{
		{name: "sole owner with a reason", role: "owner", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0}, reason: " missed bonus ",
			wantOK: true, wantReason: "missed bonus"},
		{name: "sole tenant admin with a reason", role: "tenant_admin", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0}, reason: "fix",
			wantOK: true, wantReason: "fix"},
		{name: "sole owner without a reason", role: "owner", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0},
			wantErr: "only approver", wantCode: "self_approval_reason_required"},
		{name: "sole owner with a too short reason", role: "owner", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0}, reason: "ok",
			wantErr: "at least 3", wantCode: "self_approval_reason_required"},
		{name: "owner with another approver keeps four eyes", role: "owner", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 1}, reason: "missed bonus",
			wantErr: "someone other than its author"},
		{name: "sole manager is not an owner", role: "manager", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0}, reason: "missed bonus",
			wantErr: "someone other than its author"},
		{name: "port that cannot count keeps four eyes", role: "owner", authz: fakeAuthz{manager: true}, reason: "missed bonus",
			wantErr: "someone other than its author"},
		{name: "own commission stays refused for the sole owner", role: "owner", authz: countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0}, reason: "missed bonus",
			row: scopedEntry("e1", "manual", "pending", 10, map[string]any{"created_by_id": "mgr", "employee_id": "emp-1"}), wantErr: "own commission"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := tc.row
			if row == nil {
				row = scopedEntry("e1", "manual", "pending", 10, map[string]any{"created_by_id": "mgr"})
			}
			f := newFakeCRUD()
			f.rows["Employee"] = employees()
			f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{row}
			fin := &fakeFinance{}
			svc := actionService(f, fin, true)
			svc.authz = tc.authz
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: tc.role})
			out, err := svc.ApproveCommissionEntries(ctx, CommissionEntriesInput{IDs: []string{"e1"}, Reason: tc.reason})
			if err != nil {
				t.Fatal(err)
			}
			res := out.Results[0]
			if res.OK != tc.wantOK || !strings.Contains(res.Error, tc.wantErr) || res.Code != tc.wantCode {
				t.Fatalf("result %+v, want ok=%v err~%q code=%q", res, tc.wantOK, tc.wantErr, tc.wantCode)
			}
			if !tc.wantOK {
				if row["status"] != "pending" || len(fin.posted) != 0 {
					t.Fatalf("refused approval changed the entry: %+v journals %d", row, len(fin.posted))
				}
				return
			}
			if row["status"] != "approved" || row["approved_by"] != "mgr" || row["self_approval_reason"] != tc.wantReason || len(fin.posted) != 1 {
				t.Fatalf("entry %+v journals %d", row, len(fin.posted))
			}
		})
	}
}

func TestSelfApprovalCountsApproversOncePerRequest(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		scopedEntry("e1", "manual", "pending", 10, map[string]any{"created_by_id": "mgr"}),
		scopedEntry("e2", "manual", "pending", 5, map[string]any{"created_by_id": "mgr"}),
		scopedEntry("e3", "sale", "pending", 7, nil),
	}
	calls := 0
	svc := actionService(f, &fakeFinance{}, true)
	svc.authz = countingAuthz{fakeAuthz: fakeAuthz{manager: true}, approvers: 0, calls: &calls}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr", Role: "owner"})
	out, err := svc.ApproveCommissionEntries(ctx, CommissionEntriesInput{IDs: []string{"e1", "e2", "e3"}, Reason: "month end fix"})
	if err != nil || out.Succeeded != 3 || calls != 1 {
		t.Fatalf("out %+v err %v count calls %d", out, err, calls)
	}
	if f.rows[commissionstypes.EntityCommissionEntry][2]["self_approval_reason"] != nil {
		t.Fatal("an entry of someone else's got a self-approval reason")
	}
}

func TestAuthorMayPayApprovedManualAdjustment(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	row := scopedEntry("e1", "manual", "approved", 10, map[string]any{"created_by_id": "mgr", "approved_at": "2026-09-24T10:00:00Z"})
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{row}
	out, err := actionService(f, &fakeFinance{}, true).MarkCommissionEntriesPaid(scopedCtx("mgr"), MarkCommissionEntriesPaidInput{IDs: []string{"e1"}, PaymentMethod: "cash"})
	if err != nil || out.Succeeded != 1 || row["status"] != "paid" {
		t.Fatalf("out %+v err %v row %+v", out, err, row)
	}
}
