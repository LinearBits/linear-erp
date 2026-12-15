package triggers

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// EventTriggerService reads the scope's event triggers and persists their runs.
type EventTriggerService interface {
	// ListEventTriggers returns the ERP-event triggers of the scope's enabled
	// workflows (a narrow read: no graphs).
	ListEventTriggers(ctx context.Context) ([]EventTrigger, error)
	// WorkflowsVersion changes whenever any workflow of the scope is created,
	// saved, switched on or off, or deleted, on any server.
	WorkflowsVersion(ctx context.Context) (string, error)
	// TriggerNames resolves who caused an event and the workspace name, for
	// the {{user.*}} and {{tenant.name}} template variables.
	TriggerNames(ctx context.Context, actorID string) (TriggerNames, error)
	QueueERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, origin events.WorkflowOrigin, deduplicationKey string) error
	// RecordSkippedERPTrigger stores a skipped run for an event that matched
	// the workflow's trigger but was not allowed to start one, with the reason.
	RecordSkippedERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, deduplicationKey, reason string) error
}

// TriggerNames are the display names a run started by an event carries.
type TriggerNames struct {
	ActorEmail, ActorName, TenantName string
}
