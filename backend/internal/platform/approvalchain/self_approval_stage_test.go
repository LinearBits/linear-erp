package approvalchain

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// assignmentsTx answers the approver lookups of OtherApproverExists from a
// list of role assignments: no custom roles, and each user's role type.
type assignmentsTx struct {
	pgx.Tx
	staff companyStaff
}

func (tx assignmentsTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	var out [][]string
	if strings.Contains(sql, "FROM user_roles ur") {
		for id, roles := range tx.staff {
			for _, roleType := range roles {
				out = append(out, []string{id, roleType, ""})
			}
		}
	}
	return &stringRows{rows: out}, nil
}

// A stage that needs two approvals, in a company with two administrators of
// whom one asked: once the other approved, nobody else can give the second
// approval, so the requester may (and the decision says so) instead of the
// request waiting forever.
func TestCanSelfApprove_CountsNobodyWhoAlreadyApprovedTheStage(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	stage := roleStage("Admins", RoleCompanyAdmin)
	stage.RequiredApprovals = 2
	chain := Chain{ID: "c1", Name: "Spend", RecordType: RecordPurchaseOrder, Active: true, Stages: []Stage{stage}}
	row, err := NewRequest(chain, RecordPurchaseOrder, "po-1", []string{"u-req"}, now)
	if err != nil {
		t.Fatal(err)
	}
	staff := companyStaff{"u-req": {RoleCompanyAdmin}, "u-other": {RoleCompanyAdmin}}
	ctx := db.ContextWithTx(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), assignmentsTx{staff: staff})
	requester := Actor{UserID: "u-req", Role: RoleCompanyAdmin}

	if ok, err := CanSelfApprove(ctx, row, requester); ok || err != nil {
		t.Fatalf("another administrator can still approve: ok=%v err=%v", ok, err)
	}
	step, err := Decide(row, Actor{UserID: "u-other", Role: RoleCompanyAdmin}, StatusApproved, "", now)
	if err != nil || step.Closes() {
		t.Fatalf("first approval: step=%#v err=%v", step, err)
	}
	apply(row, step)

	ok, err := CanSelfApprove(ctx, row, requester)
	if err != nil || !ok {
		t.Fatalf("the only one left to approve is the requester: ok=%v err=%v", ok, err)
	}
	requester.SelfApproval = ok
	step, err = Decide(row, requester, StatusApproved, "", now)
	if err != nil || step.Status != StatusApproved || !SelfApproved(map[string]any{HistoryField: step.Patch[HistoryField]}) {
		t.Fatalf("second approval by the requester: step=%#v err=%v", step, err)
	}

	staff["u-third"] = []string{"owner"}
	row2, _ := NewRequest(chain, RecordPurchaseOrder, "po-2", []string{"u-req"}, now)
	step, _ = Decide(row2, Actor{UserID: "u-other", Role: RoleCompanyAdmin}, StatusApproved, "", now)
	apply(row2, step)
	if ok, err := CanSelfApprove(ctx, row2, Actor{UserID: "u-req", Role: RoleCompanyAdmin}); ok || err != nil {
		t.Fatalf("a third administrator can still approve: ok=%v err=%v", ok, err)
	}
}
