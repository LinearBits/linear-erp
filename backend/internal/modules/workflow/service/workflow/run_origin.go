package workflowsvc

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// withRunOrigin tags the context a run's steps execute under with the run's
// place in a chain of workflow runs, so the events its writes cause carry it
// and the event listener can refuse to start the same workflow again from
// them. A queued event run already carries its origin. Any other run (manual,
// scheduled, webhook, retry, test) is the first run of its chain: depth 1,
// like an event run started by a person's action.
func withRunOrigin(ctx context.Context, workflowID string) context.Context {
	if _, ok := events.WorkflowOriginFromContext(ctx); ok {
		return ctx
	}
	return events.WithWorkflowOrigin(ctx, events.WorkflowOrigin{WorkflowID: workflowID, Depth: 1})
}
