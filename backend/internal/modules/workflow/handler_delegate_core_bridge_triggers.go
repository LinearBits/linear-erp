package workflow

import (
	"context"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
)

func (b *coreServiceBridge) GetEndpointTrigger(ctx context.Context, workflowID string) (*corehandlers.WorkflowTriggerRow, error) {
	row, err := b.svc.GetEndpointTrigger(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	return convertWorkflowTriggerRow(row), nil
}

func (b *coreServiceBridge) WebhookSecret(ctx context.Context, workflowID string) (string, error) {
	return b.svc.WebhookSecret(ctx, workflowID)
}

func (b *coreServiceBridge) RotateWebhookSecret(ctx context.Context, workflowID string) (string, error) {
	return b.svc.RotateWebhookSecret(ctx, workflowID)
}
