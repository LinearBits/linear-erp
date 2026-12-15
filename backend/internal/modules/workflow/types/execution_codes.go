package types

// Reasons a NodeExecution has status "skipped" (NodeExecution.SkipReason).
// The first three are routing outcomes; the last three mark nodes the run
// never reached because it stopped early.
const (
	SkipBranchNotTaken  = "branch_not_taken"
	SkipUpstreamFailed  = "upstream_failed"
	SkipUpstreamSkipped = "upstream_skipped"
	SkipRunTimedOut     = "run_timed_out"
	SkipRunCancelled    = "run_cancelled"
	SkipRunAborted      = "run_aborted"
)

// Codes of node errors (NodeExecution.ErrorCode). NodeErrFailed is an error
// the node itself reported; every other code is raised by the engine and
// comes with ErrorParams a client can use to render its own message.
const (
	NodeErrFailed          = "node_failed"
	NodeErrTimeout         = "node_timeout"
	NodeErrRunTimeout      = "run_timeout"
	NodeErrRunCancelled    = "run_cancelled"
	NodeErrPanicked        = "node_panicked"
	NodeErrUnknownType     = "unknown_node_type"
	NodeErrRequiredInput   = "required_input_missing"
	NodeErrInputConflict   = "input_conflict"
	NodeErrExpression      = "expression_failed"
	NodeErrInvalidOutput   = "invalid_output"
	NodeErrItemsNotAList   = "items_not_a_list"
	NodeErrTooManyItems    = "too_many_items"
	NodeErrItemsFailed     = "items_failed"
	NodeErrInvalidSettings = "invalid_node_settings"
	// NodeErrWaitOutsideProcess: the step asked to pause for a signal, which
	// only a durable process run can do.
	NodeErrWaitOutsideProcess = "wait_outside_process"
	// NodeErrRunInterrupted: the run ended without its executor reporting
	// back (the server stopped) while the step was running, so whether the
	// step finished is not known.
	NodeErrRunInterrupted = "run_interrupted"
)

// StoppedAtWait reports whether the run failed for no other reason than
// reaching a step that waits for a signal (NodeErrWaitOutsideProcess). An
// automation run that does so has failed. The evaluation of a logic graph has
// not: it answers with what the graph decided before the wait, and only a
// process run goes on to wait.
func (e *WorkflowExecution) StoppedAtWait() bool {
	if e == nil || e.Status != StatusError {
		return false
	}
	waited := false
	for _, node := range e.NodeExecutions {
		if node.Status != StatusError {
			continue
		}
		if node.ErrorCode != NodeErrWaitOutsideProcess {
			return false
		}
		waited = true
	}
	return waited
}

// Codes of node warnings (NodeWarning.Code).
const (
	// WarnMissingField: a template read a field the record does not have and
	// resolved to blank.
	WarnMissingField = "missing_field"
)

// NodeWarning is something a node got through that its author should know
// about. Input names the node input the warning is about, Expression the
// template expression inside it and Path the field that was read.
type NodeWarning struct {
	Code       string `json:"code"`
	Input      string `json:"input,omitempty"`
	Expression string `json:"expression,omitempty"`
	Path       string `json:"path,omitempty"`
}
