package workflow

import (
	"context"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func (a *workflowRepoAdapter) GetEndpointTrigger(ctx context.Context, workflowID string) (*workflowsvc.WorkflowTriggerRow, error) {
	return cloneRepoPtrResult[workflowrepo.TriggerRow, workflowsvc.WorkflowTriggerRow](a.Repository.GetEndpointTrigger(ctx, workflowID))
}
