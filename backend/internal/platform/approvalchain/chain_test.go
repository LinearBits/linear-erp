package approvalchain

import (
	"encoding/json"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func amount(v float64) *float64 { return &v }

func roleStage(name, role string) Stage {
	return Stage{Name: name, Approver: Approver{Type: ApproverRole, Role: role}, RequiredApprovals: 1}
}

func TestSelectPicksTheMostSpecificActiveChain(t *testing.T) {
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	stages := []Stage{roleStage("Manager", "manager")}
	chains := []Chain{
		{ID: "open", RecordType: RecordPurchaseOrder, Active: true, Stages: stages, CreatedAt: created},
		{ID: "over-1000", RecordType: RecordPurchaseOrder, MinAmount: amount(1000), Active: true, Stages: stages, CreatedAt: created},
		{ID: "over-5000", RecordType: RecordPurchaseOrder, MinAmount: amount(5000), Active: true, Stages: stages, CreatedAt: created},
		{ID: "band", RecordType: RecordPurchaseOrder, MinAmount: amount(1000), MaxAmount: amount(10000), Active: true, Stages: stages, CreatedAt: created},
		{ID: "off", RecordType: RecordPurchaseOrder, MinAmount: amount(6000), MaxAmount: amount(7000), Active: false, Stages: stages, CreatedAt: created},
		{ID: "expense", RecordType: RecordExpense, Active: true, Stages: stages, CreatedAt: created},
	}
	cases := []struct {
		amount float64
		want   string
	}{
		{500, "open"},          // only the open chain covers it
		{1000, "band"},         // both ends are inclusive; a closed range beats open ones
		{6500, "band"},         // the inactive narrower chain is skipped
		{20000, "over-5000"},   // of two floors the higher one is more specific
		{10000.5, "over-5000"}, // just past the band
	}
	for _, tc := range cases {
		got := Select(chains, RecordPurchaseOrder, tc.amount)
		if got == nil || got.ID != tc.want {
			t.Fatalf("Select(%v) = %v, want %s", tc.amount, got, tc.want)
		}
	}
	if got := Select(chains, "invoice", 100); got != nil {
		t.Fatalf("no chain routes invoices, got %s", got.ID)
	}
}

func TestSelectBreaksTiesByAgeThenID(t *testing.T) {
	stages := []Stage{roleStage("Manager", "manager")}
	older := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	chains := []Chain{
		{ID: "b", RecordType: RecordExpense, Active: true, Stages: stages, CreatedAt: older.Add(time.Hour)},
		{ID: "c", RecordType: RecordExpense, Active: true, Stages: stages, CreatedAt: older},
		{ID: "a", RecordType: RecordExpense, Active: true, Stages: stages, CreatedAt: older},
	}
	if got := Select(chains, RecordExpense, 1); got.ID != "a" {
		t.Fatalf("tie-break picked %s, want the oldest with the lowest id (a)", got.ID)
	}
}

func TestNormalizeChecksAndCanonicalizesAChain(t *testing.T) {
	doc := map[string]any{
		"name":        "  Big orders ",
		"record_type": "Purchase_Order",
		"min_amount":  "1000",
		"max_amount":  nil,
		"stages": []any{
			map[string]any{"name": " Supervisor ", "approver": map[string]any{"type": "role", "role": "Supervisor"}, "required_approvals": 0},
			map[string]any{"name": "Owner", "approver": map[string]any{"type": "user", "user_id": "u-1"}, "sla_hours": 24,
				"escalate_to": map[string]any{"type": "role", "role": "company_admin"}},
		},
	}
	if err := Normalize(doc, nil); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if doc["name"] != "Big orders" || doc["record_type"] != RecordPurchaseOrder || doc["min_amount"] != 1000.0 || doc["is_active"] != true {
		t.Fatalf("canonical doc = %#v", doc)
	}
	var stages []Stage
	if err := json.Unmarshal(doc["stages"].(json.RawMessage), &stages); err != nil {
		t.Fatal(err)
	}
	if stages[0].Name != "Supervisor" || stages[0].Approver.Role != "supervisor" || stages[0].RequiredApprovals != 1 {
		t.Fatalf("stage 1 = %#v", stages[0])
	}
	if stages[1].EscalateTo == nil || stages[1].EscalateTo.Role != "company_admin" {
		t.Fatalf("stage 2 = %#v", stages[1])
	}

	bad := []map[string]any{
		{"name": "", "record_type": "expense", "stages": []any{}},
		{"name": "x", "record_type": "invoice", "stages": []any{map[string]any{"name": "a", "approver": map[string]any{"type": "role", "role": "r"}}}},
		{"name": "x", "record_type": "expense", "stages": []any{}},
		{"name": "x", "record_type": "expense", "min_amount": 10, "max_amount": 5, "stages": []any{map[string]any{"name": "a", "approver": map[string]any{"type": "role", "role": "r"}}}},
		{"name": "x", "record_type": "expense", "stages": []any{map[string]any{"name": "a", "approver": map[string]any{"type": "role"}}}},
		{"name": "x", "record_type": "expense", "stages": []any{map[string]any{"name": "a", "approver": map[string]any{"type": "user", "user_id": "u"}, "required_approvals": 2}}},
	}
	for i, doc := range bad {
		if err := Normalize(doc, nil); !apperr.IsBadRequest(err) {
			t.Fatalf("bad chain %d: err = %v, want a validation error", i, err)
		}
	}
}

func twoStageRequest(t *testing.T, now time.Time) map[string]any {
	t.Helper()
	chain := Chain{ID: "c-1", Name: "Big orders", Stages: []Stage{
		{Name: "Supervisor", Approver: Approver{Type: ApproverRole, Role: "supervisor"}, RequiredApprovals: 2, SLAHours: 4,
			EscalateTo: &Approver{Type: ApproverUser, UserID: "u-boss"}},
		{Name: "Owner", Approver: Approver{Type: ApproverRole, Role: "company_admin"}, RequiredApprovals: 1},
	}}
	row, err := NewRequest(chain, RecordPurchaseOrder, "po-1", []string{"u-buyer", ""}, now)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// apply merges a step into the row the way the request service stores it.
func apply(row map[string]any, step Step) {
	for k, v := range step.Patch {
		row[k] = v
	}
	row["status"] = step.Status
}

func TestDecideMovesThroughStagesAndApprovesAfterTheLast(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	if got := string(row["required_approvers"].(json.RawMessage)); got != `["supervisor"]` {
		t.Fatalf("stage 1 approvers = %s", got)
	}

	sup1 := Actor{UserID: "u-sup1", Role: "supervisor"}
	step, err := Decide(row, sup1, StatusApproved, "", now)
	if err != nil || step.Closes() || step.Stage != 1 || step.Patch["current_level"] != nil {
		t.Fatalf("first of two approvals: step=%#v err=%v", step, err)
	}
	apply(row, step)
	if _, err := Decide(row, sup1, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the same approver twice: err = %v", err)
	}
	if _, err := Decide(row, Actor{UserID: "u-acct", Role: "accountant"}, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("a role outside the stage's line: err = %v", err)
	}

	later := now.Add(time.Hour)
	step, err = Decide(row, Actor{UserID: "u-sup2", Role: "custom", BaseRole: "supervisor"}, StatusApproved, "", later)
	if err != nil || step.Closes() || step.Patch["current_level"] != 2 {
		t.Fatalf("second approval: step=%#v err=%v", step, err)
	}
	apply(row, step)
	row["current_level"] = 2
	snap := SnapshotOf(row)
	if !snap.StageStartedAt.Equal(later) || snap.StageDueAt != nil {
		t.Fatalf("stage 2 timing = %#v", snap)
	}
	if got := string(row["required_approvers"].(json.RawMessage)); got != `["company_admin"]` {
		t.Fatalf("stage 2 approvers = %s", got)
	}

	if _, err := Decide(row, Actor{UserID: "u-buyer", Role: "company_admin"}, StatusApproved, "", later); !apperr.IsForbidden(err) {
		t.Fatalf("the requester: err = %v", err)
	}
	step, err = Decide(row, Actor{UserID: "u-admin", Role: "company_admin"}, StatusApproved, "", later)
	if err != nil || step.Status != StatusApproved || step.Stage != 2 {
		t.Fatalf("last stage: step=%#v err=%v", step, err)
	}
	apply(row, step)
	if len(History(row)) != 3 {
		t.Fatalf("history = %#v", History(row))
	}
	if _, err := Decide(row, Actor{UserID: "u-x", Role: "company_admin"}, StatusApproved, "", later); !apperr.IsConflict(err) {
		t.Fatalf("a closed request: err = %v", err)
	}
}

func TestDecideRejectionClosesTheRequestWithItsReason(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	step, err := Decide(row, Actor{UserID: "u-sup1", Role: "supervisor"}, StatusRejected, " Over budget ", now)
	if err != nil || step.Status != StatusRejected {
		t.Fatalf("reject: step=%#v err=%v", step, err)
	}
	apply(row, step)
	if ClosingReason(row) != "Over budget" {
		t.Fatalf("closing reason = %q", ClosingReason(row))
	}
	if _, err := Decide(twoStageRequest(t, now), Actor{UserID: "u-sup1", Role: "supervisor"}, StatusCancelled, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("cancelling through a decision: err = %v", err)
	}
}

func TestEscalateAddsTheTargetOnceTheStageIsOverdue(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	if _, ok, _ := Escalate(row, now.Add(3*time.Hour)); ok || Overdue(row, now.Add(3*time.Hour)) {
		t.Fatal("a stage inside its time limit must not escalate")
	}
	boss := Actor{UserID: "u-boss", Role: "accountant"}
	if _, err := Decide(row, boss, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the escalation target before escalation: err = %v", err)
	}
	patch, ok, err := Escalate(row, now.Add(5*time.Hour))
	if err != nil || !ok || !Overdue(row, now.Add(5*time.Hour)) {
		t.Fatalf("overdue stage: ok=%v err=%v", ok, err)
	}
	for k, v := range patch {
		row[k] = v
	}
	if got := string(row["required_approvers"].(json.RawMessage)); got != `["supervisor","user:u-boss"]` {
		t.Fatalf("escalated approvers = %s", got)
	}
	if _, ok, _ := Escalate(row, now.Add(6*time.Hour)); ok {
		t.Fatal("a stage is escalated once")
	}
	if _, err := Decide(row, boss, StatusApproved, "", now.Add(5*time.Hour)); err != nil {
		t.Fatalf("the escalation target after escalation: %v", err)
	}
}

func TestDecideSelfApprovalOnlyWhenAllowed(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	chain := Chain{ID: "c1", Name: "Payroll", RecordType: RecordPayrollRun, Active: true, Stages: []Stage{roleStage("Owner", RoleCompanyAdmin)}}
	row, err := NewRequest(chain, RecordPayrollRun, "run-1", []string{"u-owner"}, now)
	if err != nil {
		t.Fatal(err)
	}
	owner := Actor{UserID: "u-owner", Role: "tenant_admin"}
	if _, err := Decide(row, owner, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the requester without self-approval: err = %v", err)
	}
	owner.SelfApproval = true
	step, err := Decide(row, owner, StatusApproved, "", now)
	if err != nil || step.Status != StatusApproved {
		t.Fatalf("self-approval: step=%#v err=%v", step, err)
	}
	apply(row, step)
	if !SelfApproved(row) || EventPayload(row)[SelfApprovedKey] != true {
		t.Fatalf("the decision is not marked self-approved: %#v", History(row))
	}
}

// Stages are for different people, but a request must not wait for nobody:
// whoever approved an earlier stage decides a later one when the caller found
// that nobody else can (ApproveAgain), and the decision says so. Within one
// stage nobody ever counts twice.
func TestDecideApproveAgainOnlyAcrossStagesAndOnlyWhenAllowed(t *testing.T) {
	now := time.Date(2026, 10, 9, 8, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	owner := Actor{UserID: "u-owner", Role: "company_admin"}

	// The owner approves the supervisors' stage as their superior.
	step, err := Decide(row, owner, StatusApproved, "", now)
	if err != nil {
		t.Fatal(err)
	}
	apply(row, step)
	// Not twice within the stage, whatever the caller found.
	again := owner
	again.ApproveAgain = true
	if _, err := Decide(row, again, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("the same approver twice in one stage: err = %v", err)
	}
	step, err = Decide(row, Actor{UserID: "u-sup", Role: "supervisor"}, StatusApproved, "", now)
	if err != nil || step.Patch["current_level"] != 2 {
		t.Fatalf("second approval of stage 1: step=%#v err=%v", step, err)
	}
	apply(row, step)
	row["current_level"] = 2

	// At the owner's own stage: refused while someone else can decide it...
	if _, err := Decide(row, owner, StatusApproved, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("an earlier approver at a later stage: err = %v", err)
	}
	// ...and let through, marked, once nobody else can.
	step, err = Decide(row, again, StatusApproved, "", now)
	if err != nil || step.Status != StatusApproved {
		t.Fatalf("the only approver left: step=%#v err=%v", step, err)
	}
	apply(row, step)
	history := History(row)
	if last := history[len(history)-1]; last[ApprovedAgainKey] != true || last[HistoryUserKey] != "u-owner" {
		t.Fatalf("the decision is not marked as approved again: %#v", last)
	}
	if history[0][ApprovedAgainKey] != nil {
		t.Fatalf("a first approval was marked: %#v", history[0])
	}
}
