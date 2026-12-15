package workflow

import (
	"context"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func (s *Service) GetEndpointTrigger(ctx context.Context, workflowID string) (*workflowrepo.TriggerRow, error) {
	return clonePtrResult[workflowsvc.WorkflowTriggerRow, workflowrepo.TriggerRow](s.workflowSvc().GetEndpointTrigger(ctx, workflowID))
}
