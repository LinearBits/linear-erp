package approvalchain

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Columns of an approval request that a chain writes.
const (
	// SnapshotField holds the chain the request was routed by.
	SnapshotField = "chain"
	// HistoryField holds the request's decisions, oldest first.
	HistoryField = "approvals"
	stageField   = "current_level"
	approversKey = "required_approvers"
)

// Keys of a decision history entry. approval.route requests write the same
// entries, without a stage.
const (
	HistoryDecisionKey = "decision"
	HistoryUserKey     = "approver_user_id"
	HistoryRoleKey     = "approver_role"
	HistoryAtKey       = "decided_at"
	HistoryReasonKey   = "reason"
	HistoryStageKey    = "stage"
)

// Request statuses a chain moves.
const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
)

// Snapshot is the chain a request was routed by, as the request stores it,
// and where the request stands in it. The request's current_level is the
// 1-based number of the stage it waits at.
type Snapshot struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Stages []Stage `json:"stages"`
	// RequesterIDs are the users who may not decide the request: who
	// submitted it and who entered the record.
	RequesterIDs   []string   `json:"requester_ids,omitempty"`
	StageStartedAt time.Time  `json:"stage_started_at"`
	StageDueAt     *time.Time `json:"stage_due_at,omitempty"`
	// EscalatedAt is set once the current stage went overdue and its
	// escalation target was added to its approvers.
	EscalatedAt *time.Time `json:"escalated_at,omitempty"`
}

func logDecodeWarning(operation, event, location, step string, row map[string]any, err error) {
	logging.InfraEvent(
		logging.RootContext("approvalchain", operation),
		slog.LevelWarn,
		event,
		logging.ErrorAttr(err),
		slog.String("approval_request_id", conv.AsString(row["id"])),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
	)
}

// SnapshotOf reads the chain of an approval request row; nil when the request
// was not routed by a chain.
func SnapshotOf(row map[string]any) *Snapshot {
	var snap Snapshot
	if err := decodeJSON(row[SnapshotField], &snap); err != nil {
		logDecodeWarning("snapshot_of", "approvalchain.snapshot.decode_failed", "approvalchain.SnapshotOf", "decode_snapshot", row, err)
		return nil
	}
	if snap.ID == "" || len(snap.Stages) == 0 {
		return nil
	}
	return &snap
}

// IsChainRequest reports whether an approval request row was routed by a chain.
func IsChainRequest(row map[string]any) bool { return SnapshotOf(row) != nil }

func (s *Snapshot) enterStage(index int, now time.Time) {
	s.StageStartedAt = now.UTC()
	s.StageDueAt = nil
	s.EscalatedAt = nil
	if hours := s.Stages[index].SLAHours; hours > 0 {
		due := s.StageStartedAt.Add(time.Duration(hours) * time.Hour)
		s.StageDueAt = &due
	}
}

// approvers lists who may decide stage index: its approvers, and its
// escalation target once the stage was escalated.
func (s *Snapshot) approvers(index int) []Approver {
	stage := s.Stages[index]
	out := append([]Approver{stage.Approver}, stage.Others...)
	if s.EscalatedAt != nil && stage.EscalateTo != nil {
		out = append(out, *stage.EscalateTo)
	}
	return out
}

func (s *Snapshot) approverTokens(index int) json.RawMessage {
	var tokens []string
	for _, approver := range s.approvers(index) {
		tokens = append(tokens, approver.Token())
	}
	encoded, _ := json.Marshal(tokens)
	return encoded
}

func (s *Snapshot) encode() (json.RawMessage, error) {
	encoded, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("encode approval chain snapshot: %w", err)
	}
	return encoded, nil
}

// NewRequest builds the approval request that routes a record through chain:
// pending at stage 1, decided by the stage's approver. The caller adds the
// tenant and company and creates it.
func NewRequest(chain Chain, recordType, recordID string, requesterIDs []string, now time.Time) (map[string]any, error) {
	if len(chain.Stages) == 0 {
		return nil, apperr.Validation("approval chain " + chain.Name + " has no stages")
	}
	snap := &Snapshot{ID: chain.ID, Name: chain.Name, Stages: chain.Stages, RequesterIDs: compactIDs(requesterIDs)}
	snap.enterStage(0, now)
	encoded, err := snap.encode()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":          uuid.New().String(),
		"entity_type": recordType,
		"entity_id":   recordID,
		"status":      StatusPending,
		stageField:    1,
		approversKey:  snap.approverTokens(0),
		HistoryField:  json.RawMessage("[]"),
		SnapshotField: encoded,
		"raw_payload": map[string]any{"chain_id": chain.ID, "chain_name": chain.Name},
	}, nil
}

func compactIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// currentStage is the 0-based index of the stage the request waits at.
func currentStage(row map[string]any, snap *Snapshot) (int, error) {
	level := conv.ToInt(row[stageField])
	if level < 1 || level > len(snap.Stages) {
		return 0, fmt.Errorf("approval request %s is at stage %d of %d", conv.AsString(row["id"]), level, len(snap.Stages))
	}
	return level - 1, nil
}

// History reads the decision history of an approval request row.
func History(row map[string]any) []map[string]any {
	var history []map[string]any
	if err := decodeJSON(row[HistoryField], &history); err != nil {
		logDecodeWarning("history", "approvalchain.history.decode_failed", "approvalchain.History", "decode_history", row, err)
		return nil
	}
	return history
}

// stageApprovals counts the approvals recorded for stage number (1-based).
func stageApprovals(history []map[string]any, number int) int {
	n := 0
	for _, entry := range history {
		if conv.AsString(entry[HistoryDecisionKey]) == StatusApproved && conv.ToInt(entry[HistoryStageKey]) == number {
			n++
		}
	}
	return n
}

// Escalate returns the patch that escalates a pending chain request whose
// current stage is past its time limit: the stage's escalation target joins
// its approvers. ok is false when there is nothing to escalate (not overdue,
// already escalated, or no escalation target).
func Escalate(row map[string]any, now time.Time) (patch map[string]any, ok bool, err error) {
	snap := SnapshotOf(row)
	if snap == nil || strings.ToLower(conv.AsString(row["status"])) != StatusPending {
		return nil, false, nil
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return nil, false, err
	}
	if snap.StageDueAt == nil || !now.After(*snap.StageDueAt) || snap.EscalatedAt != nil || snap.Stages[index].EscalateTo == nil {
		return nil, false, nil
	}
	at := now.UTC()
	snap.EscalatedAt = &at
	encoded, err := snap.encode()
	if err != nil {
		return nil, false, err
	}
	return map[string]any{SnapshotField: encoded, approversKey: snap.approverTokens(index)}, true, nil
}

// Overdue reports whether a pending chain request's current stage is past
// its time limit at now.
func Overdue(row map[string]any, now time.Time) bool {
	snap := SnapshotOf(row)
	return snap != nil && strings.ToLower(conv.AsString(row["status"])) == StatusPending &&
		snap.StageDueAt != nil && now.After(*snap.StageDueAt)
}

// ClosingReason is the reason given with the decision that closed a request.
func ClosingReason(row map[string]any) string {
	history := History(row)
	if len(history) == 0 {
		return ""
	}
	return strings.TrimSpace(conv.AsString(history[len(history)-1][HistoryReasonKey]))
}
