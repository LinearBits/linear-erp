package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// workflow.execute
// ---------------------------------------------------------------------------

// WorkflowExecutionRequest is a request to execute a workflow or trigger a workflow
// by its trigger key (e.g., "on_sale_created").
type WorkflowExecutionRequest struct {
	WorkflowID    string         // required: workflow ID or trigger key
	TenantID      string         // required: scope to tenant
	CompanyID     string         // optional: scope to company
	Trigger       string         // optional: human-readable trigger name (e.g., "on_invoice_paid")
	PayloadData   map[string]any // optional: trigger context (sale, invoice, etc.)
	CorrelationID string         // optional: link multiple executions
	DedupeKey     string         // optional: idempotency key
	// RequestedByUser is set when the signed-in user asked for the run (the
	// executeWorkflow function) instead of a module firing its own trigger: a
	// trigger key then reaches only the workflows that user may see.
	RequestedByUser bool
}

// WorkflowExecutionResult is the outcome of an execution request.
type WorkflowExecutionResult struct {
	ExecutionID string   // returned on success: queued execution ID
	Queued      bool     // whether request was queued
	Errors      []string // if Queued=false, reason(s) why
}

// WorkflowExecutePort is the workflow execution capability. Provided by the workflow
// plugin. Consumers (e.g., sales, POS, inventory) use this to trigger workflows.
type WorkflowExecutePort interface {
	// ExecuteByTrigger queues a workflow execution by trigger key. Returns queued
	// status in the result (not as an error).
	ExecuteByTrigger(ctx context.Context, req WorkflowExecutionRequest) (WorkflowExecutionResult, error)
	// GetExecutionStatus optionally queries the status of a queued/running execution.
	GetExecutionStatus(ctx context.Context, executionID string) (map[string]any, error)
}
