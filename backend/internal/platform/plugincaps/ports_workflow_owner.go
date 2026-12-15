package plugincaps

import "context"

// CapWorkflowOwner tells other suites who owns a workflow.
const CapWorkflowOwner = "workflow.owner"

// WorkflowOwnerPort is provided by workflow.
type WorkflowOwnerPort interface {
	// WorkflowOwner returns the user who created the live workflow
	// workflowID of tenantID ("" when it records none). A workflow that does
	// not exist is an error.
	WorkflowOwner(ctx context.Context, tenantID, workflowID string) (string, error)
}
