package workflow

import (
	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
)

func convertWorkflowTriggerRow(v *workflowrepo.TriggerRow) *corehandlers.WorkflowTriggerRow {
	if v == nil {
		return nil
	}
	return &corehandlers.WorkflowTriggerRow{
		WorkflowID: v.WorkflowID,
		ResourceID: v.ResourceID,
		EndpointID: v.EndpointID,
		Active:     v.Active,
		CreatedAt:  v.CreatedAt,
		UpdatedAt:  v.UpdatedAt,
	}
}
