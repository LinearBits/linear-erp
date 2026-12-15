package core

import "time"

// WorkflowTriggerRow is the webhook endpoint binding of a workflow.
type WorkflowTriggerRow struct {
	WorkflowID string    `json:"workflowId"`
	ResourceID string    `json:"resourceId,omitempty"`
	EndpointID string    `json:"endpointId,omitempty"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}
