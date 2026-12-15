package types

// RunIdentity is what the templates of a node can read about the run they
// belong to: {{ workflow.id }}, {{ workflow.name }}, {{ workflow.active }},
// {{ execution.id }} and {{ execution.mode }}. Every one of those keys exists
// in every run; a caller that does not know a value leaves it empty.
type RunIdentity struct {
	WorkflowID     string
	WorkflowName   string
	WorkflowActive bool
	// ExecutionID is the id the run is stored under.
	ExecutionID string
	// Mode is how the run started (ExecutionMode*), or "" for a run that has
	// no start mode (a durable process run).
	Mode string
}
