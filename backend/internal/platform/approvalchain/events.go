package approvalchain

import (
	"context"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Publisher publishes an approval event about request id through the outbox
// of the ApprovalWorkflow service, in ctx's transaction. The service that
// owns approval requests installs it (SetPublisher): this package cannot
// reach the CRUD services without an import cycle.
type Publisher func(ctx context.Context, eventType events.Type, id string, payload map[string]any) error

var publisher atomic.Pointer[Publisher]

// SetPublisher installs the approval event publisher.
func SetPublisher(p Publisher) { publisher.Store(&p) }

// PublishRequested publishes approval.requested for a request just created
// (by Route, or by an approval.route submission).
func PublishRequested(ctx context.Context, row map[string]any) error {
	return publish(ctx, events.ApprovalRequested, row)
}

// PublishDecided publishes approval.decided for a request its last decision
// just closed.
func PublishDecided(ctx context.Context, row map[string]any) error {
	return publish(ctx, events.ApprovalDecided, row)
}

// PublishEscalated publishes approval.escalated for a request whose stage just
// went to its escalation target.
func PublishEscalated(ctx context.Context, row map[string]any) error {
	return publish(ctx, events.ApprovalEscalated, row)
}

func publish(ctx context.Context, eventType events.Type, row map[string]any) error {
	p := publisher.Load()
	if p == nil || *p == nil || row == nil {
		return nil
	}
	return (*p)(ctx, eventType, conv.AsString(row["id"]), EventPayload(row))
}

// EventPayload is what an approval event carries: the record the request is
// about (record_type, record_id), its status, the stage it waits at and who
// may decide it, and the reference and amount it was submitted with;
// self_approved is set when a requester decided it because nobody else could.
func EventPayload(row map[string]any) map[string]any {
	payload := map[string]any{
		"record_type": conv.AsString(row["entity_type"]),
		"record_id":   conv.AsString(row["entity_id"]),
		"status":      conv.AsString(row["status"]),
		"stage":       row[stageField],
		"approvers":   row[approversKey],
	}
	if raw, ok := row["raw_payload"].(map[string]any); ok {
		for _, key := range []string{"reference", "amount"} {
			if v, set := raw[key]; set {
				payload[key] = v
			}
		}
	}
	if reason := ClosingReason(row); reason != "" {
		payload["reason"] = reason
	}
	if SelfApproved(row) {
		payload[SelfApprovedKey] = true
	}
	return payload
}

// SelfApproved reports whether a decision on the request was made by its
// requester because nobody else could decide it.
func SelfApproved(row map[string]any) bool {
	for _, entry := range History(row) {
		if conv.ToBool(entry[SelfApprovedKey]) {
			return true
		}
	}
	return false
}
