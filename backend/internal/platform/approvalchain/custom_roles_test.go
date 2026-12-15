package approvalchain

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var shopRoles = Roles{
	{ID: "role-shift-lead", Name: "Shift lead", Base: "supervisor"},
	{ID: "role-greeter", Name: "Greeter", Base: "cashier"},
	{ID: "role-acct", Name: "Accountant", Code: "accountant", Base: "accountant"},
}

// A stage may name a custom role of the company (by id, name or code) when
// it is based on a role that can approve; the chain stores it by id with its
// base role and name. Any other role would leave the request waiting forever.
func TestNormalizeResolvesCustomRolesAgainstTheCompanysRoles(t *testing.T) {
	doc := map[string]any{
		"name": "Shift approvals", "record_type": "expense",
		"stages": []any{
			map[string]any{"name": "Lead", "approver": map[string]any{"type": "role", "role": "shift lead"}},
			map[string]any{"name": "Owner", "approver": map[string]any{"type": "role", "role": "Company_Admin"}, "sla_hours": 8,
				"escalate_to": map[string]any{"type": "role", "role": "ROLE-SHIFT-LEAD"}},
		},
	}
	if err := Normalize(doc, shopRoles); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	var stages []Stage
	if err := json.Unmarshal(doc["stages"].(json.RawMessage), &stages); err != nil {
		t.Fatal(err)
	}
	want := Approver{Type: ApproverRole, Role: "role-shift-lead", BaseRole: "supervisor", Name: "Shift lead"}
	if stages[0].Approver != want {
		t.Fatalf("stage 1 approver = %#v, want %#v", stages[0].Approver, want)
	}
	if stages[1].Approver != (Approver{Type: ApproverRole, Role: "company_admin"}) || stages[1].EscalateTo == nil || *stages[1].EscalateTo != want {
		t.Fatalf("stage 2 = %#v", stages[1])
	}

	for _, role := range []string{"greeter", "accountant", "cashier", "finance_manager", "nope"} {
		bad := map[string]any{"name": "x", "record_type": "expense", "stages": []any{
			map[string]any{"name": "a", "approver": map[string]any{"type": "role", "role": role}},
		}}
		if err := Normalize(bad, shopRoles); !apperr.IsBadRequest(err) {
			t.Fatalf("role %q: err = %v, want a validation error", role, err)
		}
	}
}

// A custom-role stage is decided by the role's holders (matched by the role
// id their assignment carries) and by whoever is above its base role, as a
// built-in stage is; a plain holder of the base role is not one of them.
func TestCustomRoleStageIsDecidedByItsHoldersAndTheLineAboveItsBase(t *testing.T) {
	approver := Approver{Type: ApproverRole, Role: "role-shift-lead", BaseRole: "supervisor", Name: "Shift lead"}
	cases := []struct {
		actor Actor
		want  bool
	}{
		{Actor{UserID: "u1", Role: "supervisor", RoleID: "role-shift-lead"}, true},
		{Actor{UserID: "u2", Role: "supervisor", RoleID: "ROLE-SHIFT-LEAD"}, true},
		{Actor{UserID: "u3", Role: "supervisor"}, false},
		{Actor{UserID: "u4", Role: "supervisor", RoleID: "role-other"}, false},
		{Actor{UserID: "u5", Role: "manager"}, true},
		{Actor{UserID: "u6", Role: "company_admin"}, true},
		{Actor{UserID: "u7", Role: "cashier", BaseRole: "tenant_admin"}, true},
		{Actor{UserID: "u8", Role: "cashier"}, false},
	}
	for _, c := range cases {
		if got := c.actor.matches(approver); got != c.want {
			t.Errorf("actor %+v matches = %v, want %v", c.actor, got, c.want)
		}
	}
	// A custom role holder still decides what their base role decides.
	if !(Actor{Role: "supervisor", RoleID: "role-shift-lead"}).matches(Approver{Type: ApproverRole, Role: "supervisor"}) {
		t.Fatal("a shift lead (a supervisor) must decide a supervisor stage")
	}
}

// An administrator may cancel a pending chain request: nobody will decide
// it, the cancellation is recorded, and the request closes as cancelled. An
// approver who is not an administrator still cannot.
func TestDecideLetsAnAdministratorCancelARequest(t *testing.T) {
	now := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	row := twoStageRequest(t, now)
	if _, err := Decide(row, Actor{UserID: "u-sup", Role: "supervisor"}, StatusCancelled, "", now); !apperr.IsForbidden(err) {
		t.Fatalf("supervisor cancelling: err = %v, want forbidden", err)
	}
	step, err := Decide(row, Actor{UserID: "u-admin", Role: "company_admin"}, StatusCancelled, "Supplier closed down", now)
	if err != nil {
		t.Fatalf("admin cancelling: %v", err)
	}
	if step.Status != StatusCancelled || !step.Closes() || step.Stage != 1 {
		t.Fatalf("step = %+v, want a closing cancellation at stage 1", step)
	}
	apply(row, step)
	history := History(row)
	if len(history) != 1 || history[0][HistoryDecisionKey] != StatusCancelled || history[0][HistoryUserKey] != "u-admin" || ClosingReason(row) != "Supplier closed down" {
		t.Fatalf("history = %v", history)
	}
	if _, err := Decide(row, Actor{UserID: "u-admin", Role: "company_admin"}, StatusCancelled, "", now); !apperr.IsConflict(err) {
		t.Fatalf("cancelling twice: err = %v, want conflict", err)
	}
}

// A cancelled request moves its record like a rejection, with the
// cancellation as the reason, unless the record's outcome takes cancellations
// itself (a workflow run fails rather than continuing on "rejected").
func TestApplyOutcomeHandsCancellationsToOutcomesThatTakeThem(t *testing.T) {
	type call struct{ decision, reason string }
	var plain, aware []call
	RegisterOutcome("plain_record", func(_ context.Context, _, decision, reason string) error {
		plain = append(plain, call{decision, reason})
		return nil
	})
	RegisterOutcome("aware_record", func(_ context.Context, _, decision, reason string) error {
		aware = append(aware, call{decision, reason})
		return nil
	}, HandlesCancellation())
	history, _ := json.Marshal([]map[string]any{{HistoryDecisionKey: StatusCancelled, HistoryReasonKey: "No longer needed"}})
	row := func(recordType string) map[string]any {
		return map[string]any{"entity_type": recordType, "entity_id": "rec", "status": StatusCancelled, HistoryField: json.RawMessage(history)}
	}
	if err := ApplyOutcome(context.Background(), row("plain_record"), StatusCancelled); err != nil {
		t.Fatal(err)
	}
	if want := (call{StatusRejected, "The approval request was cancelled. No longer needed"}); len(plain) != 1 || plain[0] != want {
		t.Fatalf("plain outcome got %+v, want %+v", plain, want)
	}
	if err := ApplyOutcome(context.Background(), row("aware_record"), StatusCancelled); err != nil {
		t.Fatal(err)
	}
	if want := (call{StatusCancelled, "No longer needed"}); len(aware) != 1 || aware[0] != want {
		t.Fatalf("cancellation-aware outcome got %+v, want %+v", aware, want)
	}
	if !HasOutcome("aware_record") || HasOutcome("unknown_record") {
		t.Fatal("HasOutcome must follow the registrations")
	}
}
