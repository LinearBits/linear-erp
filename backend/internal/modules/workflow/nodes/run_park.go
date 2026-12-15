package nodes

import (
	"strings"
	"time"
)

// A step parks its automation run by returning RunParkOutput (and nothing
// else) instead of its result: the run stops there, is stored as waiting, and
// is resumed later with the step's real outputs. The value is the RunPark the
// step waits for, in plain JSON shape, so the run's record shows it.
const RunParkOutput = "__run_park__"

// What a parked step waits for (RunPark.WaitingFor).
const (
	ParkForApproval = "approval"
	ParkForTime     = "time"
)

// Approver kinds of an approval a step asks for.
const (
	ApproverRole = "role"
	ApproverUser = "user"
)

// RunPark describes what a parked step waits for.
type RunPark struct {
	WaitingFor string
	// ResumeAt is when a step waiting for time continues.
	ResumeAt time.Time
	// Approval is what a step waiting for approval asks.
	Approval ApprovalAsk
}

// ApprovalAsk is the approval request a step asks for.
type ApprovalAsk struct {
	Title   string
	Message string
	// ApproverType is ApproverRole or ApproverUser; Approver is the role name
	// or the user id.
	ApproverType string
	Approver     string
	// RequesterIDs are users who may not decide the request (who started
	// what the run is about).
	RequesterIDs []string
	// EscalateAfterHours, when positive, is how long the request may wait
	// before EscalateToRole may decide it too.
	EscalateAfterHours int
	EscalateToRole     string
}

// ParkUntil is the outputs of a step that parks its run until at.
func ParkUntil(at time.Time) map[string]any {
	return map[string]any{RunParkOutput: map[string]any{
		"waitingFor": ParkForTime,
		"resumeAt":   at.UTC().Format(time.RFC3339),
	}}
}

// ParkForDecision is the outputs of a step that parks its run until ask is decided.
func ParkForDecision(ask ApprovalAsk) map[string]any {
	requesters := make([]any, 0, len(ask.RequesterIDs))
	for _, id := range ask.RequesterIDs {
		if id = strings.TrimSpace(id); id != "" {
			requesters = append(requesters, id)
		}
	}
	return map[string]any{RunParkOutput: map[string]any{
		"waitingFor":         ParkForApproval,
		"title":              ask.Title,
		"message":            ask.Message,
		"approverType":       ask.ApproverType,
		"approver":           ask.Approver,
		"requesterIds":       requesters,
		"escalateAfterHours": ask.EscalateAfterHours,
		"escalateToRole":     ask.EscalateToRole,
	}}
}

// ParkOf reads the park a step's outputs ask for; ok is false for a step that
// returned a result.
func ParkOf(outputs map[string]any) (map[string]any, bool) {
	park, ok := outputs[RunParkOutput].(map[string]any)
	return park, ok
}

// DecodeRunPark reads a park as ParkOf returns it (or as a waiting step's
// record stores it). ok is false when it is not a park this engine makes.
func DecodeRunPark(park map[string]any) (RunPark, bool) {
	text := func(key string) string {
		value, _ := park[key].(string)
		return strings.TrimSpace(value)
	}
	switch text("waitingFor") {
	case ParkForTime:
		at, err := time.Parse(time.RFC3339, text("resumeAt"))
		if err != nil {
			return RunPark{}, false
		}
		return RunPark{WaitingFor: ParkForTime, ResumeAt: at}, true
	case ParkForApproval:
		ask := ApprovalAsk{
			Title: text("title"), Message: text("message"),
			ApproverType: text("approverType"), Approver: text("approver"),
		}
		if (ask.ApproverType != ApproverRole && ask.ApproverType != ApproverUser) || ask.Approver == "" {
			return RunPark{}, false
		}
		ids, _ := park["requesterIds"].([]any)
		for _, id := range ids {
			if s, _ := id.(string); strings.TrimSpace(s) != "" {
				ask.RequesterIDs = append(ask.RequesterIDs, strings.TrimSpace(s))
			}
		}
		if role := text("escalateToRole"); role != "" {
			if hours := int(CoerceFloat64(park["escalateAfterHours"])); hours > 0 {
				ask.EscalateAfterHours, ask.EscalateToRole = hours, role
			}
		}
		return RunPark{WaitingFor: ParkForApproval, Approval: ask}, true
	default:
		return RunPark{}, false
	}
}
