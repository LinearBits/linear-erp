package route

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// The decision history is written by the entity service and by the modules
// that close a request themselves, and read back when the decision is
// delivered. Every writer must leave the same entry, and it must be readable
// from a row whether the store decoded its JSON columns or not.
func TestApprovalHistory_AppendsTheClosingDecisionAndReadsItBack(t *testing.T) {
	decidedAt := time.Date(2026, 10, 5, 12, 30, 0, 0, time.FixedZone("EEST", 3*60*60))
	earlier := map[string]any{"decision": "cancelled", "approver_user_id": "user-1", "approver_role": "employee", "decided_at": "2026-10-01T08:00:00Z"}
	earlierJSON, err := json.Marshal([]any{earlier})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		stored any
		before []any
	}{
		{"no history yet", nil, nil},
		{"decoded history", []any{earlier}, []any{earlier}},
		{"history as JSON text", string(earlierJSON), []any{earlier}},
		{"history as raw JSON", json.RawMessage(earlierJSON), []any{earlier}},
		{"unreadable history", "not json", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			approval := map[string]any{"id": "apr-1", "status": "rejected", ApprovalHistoryField: tc.stored}
			decision := ApprovalDecision{Status: ApprovalRejected, Reason: " over budget ", DecidedBy: "user-9", DecidedByRole: "finance_manager"}

			encoded, err := ApprovalHistoryWith(approval, decision, decidedAt)
			if err != nil {
				t.Fatalf("ApprovalHistoryWith: %v", err)
			}
			approval[ApprovalHistoryField] = encoded

			want := append(tc.before, map[string]any{
				"decision": "rejected", "approver_user_id": "user-9", "approver_role": "finance_manager",
				"decided_at": "2026-10-05T09:30:00Z", "reason": "over budget",
			})
			if got := ApprovalHistoryOf(approval); !reflect.DeepEqual(got, want) {
				t.Fatalf("history = %v, want %v", got, want)
			}
			wantClosing := ApprovalDecision{Status: "rejected", Reason: "over budget", DecidedBy: "user-9", DecidedByRole: "finance_manager"}
			if got := ClosingDecisionOf(approval); got != wantClosing {
				t.Fatalf("closing decision = %+v, want %+v", got, wantClosing)
			}
		})
	}
}

func TestApprovalHistory_DecisionWithoutAReasonOrAHistory(t *testing.T) {
	entry := ApprovalDecision{Status: ApprovalApproved, DecidedBy: "user-9", DecidedByRole: "manager"}.HistoryEntry(time.Unix(0, 0))
	if _, has := entry["reason"]; has {
		t.Fatalf("entry = %v, want no reason when none was given", entry)
	}
	if got, want := ClosingDecisionOf(map[string]any{"status": "cancelled"}), (ApprovalDecision{Status: "cancelled"}); got != want {
		t.Fatalf("closing decision of a request without history = %+v, want %+v", got, want)
	}
}
