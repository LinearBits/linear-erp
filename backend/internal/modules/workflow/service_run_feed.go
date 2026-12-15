package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

// runEventEntityType is the entity type of the run events: the read-only
// WorkflowExecution record type of the studio catalog (the manifest's
// "workflowexecution" entity; trigger filters compare case-insensitively).
const runEventEntityType = "WorkflowExecution"

// runFeed carries the run service's reports out of the module: live updates
// to the sessions open on the workflow, and the workflow.run.completed and
// workflow.run.failed events the manifest declares to the event bus (through
// the outbox when there is one, so a subscriber is retried, not skipped).
type runFeed struct {
	bus    *events.Bus
	outbox events.OutboxWriter
}

var _ workflowsvc.RunFeed = runFeed{}

func (runFeed) RunUpdated(update workflowsvc.RunUpdate) {
	corehandlers.BroadcastExecutionUpdate(update.TenantID, corehandlers.ExecutionUpdate{
		ExecutionID:    update.ExecutionID,
		WorkflowID:     update.WorkflowID,
		Status:         update.Status,
		NodeExecutions: update.NodeExecutions,
		Error:          update.Error,
	})
}

func (f runFeed) RunEnded(ctx context.Context, event workflowsvc.RunEvent) error {
	return events.PublishDomainEvent(
		ctx, f.bus, f.outbox, events.Type(event.Type),
		event.TenantID, event.CompanyID, event.ExecutionID, runEventEntityType, event.Payload,
	)
}
