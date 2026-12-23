package route

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// ApprovalHistoryField is the column of an approval request that holds its
// decision history: one entry for the decision that closed the request. Only
// the server appends to it.
const ApprovalHistoryField = "approvals"

// Keys of a decision history entry.
const (
	historyDecisionKey = "decision"
	historyUserKey     = "approver_user_id"
	historyRoleKey     = "approver_role"
	historyAtKey       = "decided_at"
	historyReasonKey   = "reason"
)

// HistoryEntry is the record the decision, taken at the time at, leaves in the
// history of the request it closes.
func (d ApprovalDecision) HistoryEntry(at time.Time) map[string]any {
	entry := map[string]any{
		historyDecisionKey: d.Status,
		historyUserKey:     d.DecidedBy,
		historyRoleKey:     d.DecidedByRole,
		historyAtKey:       at.UTC().Format(time.RFC3339),
	}
	if reason := strings.TrimSpace(d.Reason); reason != "" {
		entry[historyReasonKey] = reason
	}
	if d.SelfApproved {
		entry[approvalchain.SelfApprovedKey] = true
	}
	if d.OnBehalfOf != "" {
		entry[approvalchain.HistoryOnBehalfKey] = d.OnBehalfOf
	}
	return entry
}

// ApprovalHistoryWith returns the decision history of approval with the
// decision that closes it at the time at appended, encoded for the entity
// store.
func ApprovalHistoryWith(approval map[string]any, decision ApprovalDecision, at time.Time) (json.RawMessage, error) {
	history := append(slices.Clip(ApprovalHistoryOf(approval)), decision.HistoryEntry(at))
	encoded, err := json.Marshal(history)
	if err != nil {
		return nil, fmt.Errorf("encode approval history: %w", err)
	}
	return encoded, nil
}

// ApprovalHistoryOf reads the decision history of an approval request row.
func ApprovalHistoryOf(approval map[string]any) []any {
	return storedJSON[[]any](approval[ApprovalHistoryField])
}

// ClosingDecisionOf reads how approval was closed: its status, with the
// decider and the reason from the entry the closing left in its history.
func ClosingDecisionOf(approval map[string]any) ApprovalDecision {
	decision := ApprovalDecision{Status: payloadString(approval, "status")}
	history := ApprovalHistoryOf(approval)
	if len(history) == 0 {
		return decision
	}
	entry, _ := history[len(history)-1].(map[string]any)
	decision.Reason = payloadString(entry, historyReasonKey)
	decision.DecidedBy = payloadString(entry, historyUserKey)
	decision.DecidedByRole = payloadString(entry, historyRoleKey)
	return decision
}

// storedJSON reads a JSON column of an entity row, which arrives decoded from
// the entity store and as JSON text from other sources. A value that is
// neither is read as the zero value.
func storedJSON[T any](value any) T {
	var encoded []byte
	switch stored := value.(type) {
	case T:
		return stored
	case json.RawMessage:
		encoded = stored
	case []byte:
		encoded = stored
	case string:
		encoded = []byte(stored)
	}
	var decoded T
	if len(encoded) == 0 {
		return decoded
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		var none T
		return none
	}
	return decoded
}
