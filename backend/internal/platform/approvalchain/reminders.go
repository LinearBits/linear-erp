package approvalchain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Approval reminders and expiry (Settings > Workflow): the ERP monitors job
// reminds the approvers of a request still pending N hours after its stage
// started (and every N hours after that), and rejects a request still
// pending N days after it was submitted. Both are off unless the company
// turned them on.

// SystemDecider is the approver role recorded on a decision the system made
// (a request that expired).
const SystemDecider = "system"

// ReminderAtKey is the raw_payload key holding when the request's approvers
// were last reminded.
const ReminderAtKey = "last_reminded_at"

type systemExpiryKey struct{}

// WithSystemExpiry marks ctx as the system rejecting an expired request. Only
// server code can set it: an HTTP caller cannot make a decision in the
// system's name.
func WithSystemExpiry(ctx context.Context) context.Context {
	return context.WithValue(ctx, systemExpiryKey{}, true)
}

// IsSystemExpiry reports whether ctx carries WithSystemExpiry.
func IsSystemExpiry(ctx context.Context) bool {
	on, _ := ctx.Value(systemExpiryKey{}).(bool)
	return on
}

// Expire returns the step that rejects a pending chain request because it
// waited too long: a rejection recorded in the system's name, with reason.
func Expire(row map[string]any, reason string, now time.Time) (Step, error) {
	snap := SnapshotOf(row)
	if snap == nil {
		return Step{}, fmt.Errorf("approval request %s was not routed by a chain", conv.AsString(row["id"]))
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))); status != StatusPending {
		return Step{}, fmt.Errorf("approval request %s is already %s", conv.AsString(row["id"]), status)
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return Step{}, err
	}
	entry := map[string]any{
		HistoryDecisionKey: StatusRejected,
		HistoryUserKey:     "",
		HistoryRoleKey:     SystemDecider,
		HistoryAtKey:       now.UTC().Format(time.RFC3339),
		HistoryStageKey:    index + 1,
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		entry[HistoryReasonKey] = reason
	}
	encoded, err := json.Marshal(append(History(row), entry))
	if err != nil {
		return Step{}, fmt.Errorf("encode approval history: %w", err)
	}
	return Step{Stage: index + 1, Status: StatusRejected, Patch: map[string]any{HistoryField: json.RawMessage(encoded)}}, nil
}

// Expirer rejects request id as expired through the approval request
// service, so its record moves as on any rejection. The service that owns
// approval requests installs it (SetExpirer).
type Expirer func(ctx context.Context, id, reason string) error

var expirer atomic.Pointer[Expirer]

// SetExpirer installs the approval expirer.
func SetExpirer(e Expirer) { expirer.Store(&e) }

// ExpireRequest rejects request id as expired.
func ExpireRequest(ctx context.Context, id, reason string) error {
	e := expirer.Load()
	if e == nil || *e == nil {
		return fmt.Errorf("approval expiry is not available")
	}
	return (*e)(ctx, id, reason)
}

// PublishReminded publishes approval.reminded for a request whose approvers
// are being reminded.
func PublishReminded(ctx context.Context, row map[string]any) error {
	return publish(ctx, events.ApprovalReminded, row)
}

// WaitingSince is when a pending request started waiting for the approvers it
// waits for now: its chain stage's start, else when it was submitted.
func WaitingSince(row map[string]any) time.Time {
	if snap := SnapshotOf(row); snap != nil && !snap.StageStartedAt.IsZero() {
		return snap.StageStartedAt
	}
	return conv.ToTime(row["created_at"])
}

// SubmittedAt is when the request was submitted.
func SubmittedAt(row map[string]any) time.Time { return conv.ToTime(row["created_at"]) }

// LastReminded is when the request's approvers were last reminded, or zero.
func LastReminded(row map[string]any) time.Time {
	raw := rawPayloadOf(row)
	if raw == nil {
		return time.Time{}
	}
	return conv.ToTime(raw[ReminderAtKey])
}

// ReminderDue reports whether a pending request's approvers are due a
// reminder at now: every hours after it started waiting, counted from the
// last reminder.
func ReminderDue(row map[string]any, every time.Duration, now time.Time) bool {
	if every <= 0 {
		return false
	}
	from := WaitingSince(row)
	if last := LastReminded(row); last.After(from) {
		from = last
	}
	return !from.IsZero() && !now.Before(from.Add(every))
}

// RemindedPatch is the raw_payload of row with the reminder time set; the
// rest of the payload is kept.
func RemindedPatch(row map[string]any, now time.Time) map[string]any {
	raw := map[string]any{}
	for k, v := range rawPayloadOf(row) {
		raw[k] = v
	}
	raw[ReminderAtKey] = now.UTC().Format(time.RFC3339)
	return map[string]any{"raw_payload": raw}
}

func rawPayloadOf(row map[string]any) map[string]any {
	switch v := row["raw_payload"].(type) {
	case map[string]any:
		return v
	case json.RawMessage, []byte, string:
		var out map[string]any
		if err := decodeJSON(v, &out); err != nil {
			logDecodeWarning("raw_payload_of", "approvalchain.raw_payload.decode_failed", "approvalchain.rawPayloadOf", "decode_raw_payload", row, err)
			return nil
		}
		return out
	}
	return nil
}
