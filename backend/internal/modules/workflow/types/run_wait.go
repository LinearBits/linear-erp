package types

import "time"

// StatusWaiting is the status of a run parked at a step that waits for
// something outside the run: an approver's decision, or a point in time. The
// run holds no worker while it waits; it is resumed where it stopped.
const StatusWaiting = "waiting"

// SkipRunWaiting marks the steps a run did not reach because it parked at a
// waiting step. They run when the run is resumed.
const SkipRunWaiting = "run_waiting"

// RunWait is what a parked run waits for. Exactly one of ApprovalID and
// ResumeAt is set when the run parks; deciding the approval request sets
// ResumeAt (now) and Result (the decision the waiting step continues with).
type RunWait struct {
	ExecutionID string
	TenantID    string
	CompanyID   string
	// NodeID is the waiting step.
	NodeID string
	// ApprovalID is the approval request the run waits for.
	ApprovalID string
	// ResumeAt is when the run is due to continue.
	ResumeAt *time.Time
	// Result is the waiting step's outputs once the wait is over; nil for a
	// timer, whose outputs are worked out when it resumes.
	Result map[string]any
	// SealedOutputs holds, encrypted, the real outputs of the completed steps
	// whose record is masked: the steps after the wait need the values that
	// run history must not show. Empty when no record is masked.
	SealedOutputs string
	// ParkedAt is when the run parked.
	ParkedAt time.Time
}
