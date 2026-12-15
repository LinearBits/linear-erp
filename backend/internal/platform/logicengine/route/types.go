package route

const ApprovalRouteLogicKey = "approval.route"

// ApprovalRouteResult is the resolved approver chain for an approval request.
type ApprovalRouteResult struct {
	AutoApprove           bool
	PrimaryApproverRole   string
	SecondaryApproverRole string
	ApproverChain         []string
	UsedLogic             bool
	// Process is the wait step of the approval.route process run that now
	// waits for the approver's decision; nil when no run is waiting.
	Process *ApprovalProcess
	// EngineFailed is set when a logic-engine evaluation returned a hard error
	// (process-run error or decision-table r.Error) rather than a clean miss.
	// Callers may choose to block instead of silently routing to the manager
	// fallback. UsedLogic remains false in this case.
	EngineFailed bool
}
