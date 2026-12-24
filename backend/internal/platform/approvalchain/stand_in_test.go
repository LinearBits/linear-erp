package approvalchain

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func standInRequest(t *testing.T, history []map[string]any, requesters ...string) map[string]any {
	t.Helper()
	chain := Chain{ID: "c1", Name: "Orders", RecordType: RecordPurchaseOrder, Stages: []Stage{
		{Name: "Review", Approver: Approver{Type: ApproverRole, Role: "manager"}, RequiredApprovals: 2},
	}}
	row, err := NewRequest(chain, RecordPurchaseOrder, "po-1", requesters, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	row["id"], row["status"], row[HistoryField] = "r1", StatusPending, history
	return row
}

func TestAuthorizeStandIn(t *testing.T) {
	away := StandIn{ForUserID: "amal", Grants: []tenant.RoleGrant{{Role: "manager"}}}
	cashierAway := StandIn{ForUserID: "amal", Grants: []tenant.RoleGrant{{Role: "cashier"}}}
	decided := func(by, forWhom string) []map[string]any {
		return []map[string]any{{HistoryUserKey: by, HistoryOnBehalfKey: forWhom, HistoryDecisionKey: StatusApproved, HistoryStageKey: 1}}
	}
	for name, tc := range map[string]struct {
		row   map[string]any
		for_  StandIn
		allow bool
	}{
		"for the approver":                           {standInRequest(t, nil, "rami"), away, true},
		"the approver holds no role the stage wants": {standInRequest(t, nil, "rami"), cashierAway, false},
		"the stand-in asked":                         {standInRequest(t, nil, "omar"), away, false},
		"the approver asked":                         {standInRequest(t, nil, "amal"), away, false},
		"the approver decided it":                    {standInRequest(t, decided("amal", ""), "rami"), away, false},
		"the stand-in decided it themselves":         {standInRequest(t, decided("omar", ""), "rami"), away, false},
		"the stand-in decided it for another":        {standInRequest(t, decided("omar", "noha"), "rami"), away, false},
		"another stand-in decided it for them":       {standInRequest(t, decided("noha", "amal"), "rami"), away, false},
	} {
		err := Authorize(tc.row, Actor{UserID: "omar", Role: "supervisor", For: &tc.for_})
		if (err == nil) != tc.allow {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStandInCovers(t *testing.T) {
	all, orders, posOnly := StandIn{}, StandIn{RecordTypes: []string{RecordPurchaseOrder}}, StandIn{RecordTypes: []string{POSApprovalEntity}}
	if !all.Covers(RecordExpense) || !all.Covers(POSApprovalEntity) || !orders.Covers(RecordPurchaseOrder) || orders.Covers(RecordExpense) || orders.Covers(POSApprovalEntity) || !posOnly.Covers(POSApprovalEntity) || posOnly.Covers(RecordExpense) {
		t.Fatal("a stand-in covers the kinds it names, or all requests including remote till requests")
	}
}
