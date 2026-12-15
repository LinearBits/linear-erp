package workflow

import (
	"context"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type coreServiceBridge struct {
	svc *Service
}

func (b *coreServiceBridge) CountWorkflows(ctx context.Context) (int, error) {
	return b.svc.CountWorkflows(ctx)
}

func (b *coreServiceBridge) ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	wfs, err := b.svc.ListWorkflows(ctx, page, size)
	if err != nil {
		return nil, err
	}
	return readableDocuments(ctx, wfs), nil
}

// GetWorkflow answers a logic rule's row as not found to a caller without the
// logic view permission: the automation routes are not a way around it.
func (b *coreServiceBridge) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	wf, err := b.svc.GetWorkflow(ctx, id)
	if err != nil {
		return nil, err
	}
	if !mayReadDocument(ctx, wf) {
		return nil, errNotFound
	}
	return wf, nil
}

// DescribeForCaller makes the bridge a wftypes.CallerDescriber.
func (b *coreServiceBridge) DescribeForCaller(ctx context.Context, wf *wftypes.Workflow) {
	b.svc.DescribeForCaller(ctx, wf)
}

func (b *coreServiceBridge) CreateWorkflow(ctx context.Context, req wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error) {
	return b.svc.CreateWorkflow(ctx, req)
}

func (b *coreServiceBridge) UpdateWorkflow(ctx context.Context, id string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	return b.svc.UpdateWorkflow(ctx, id, req)
}

func (b *coreServiceBridge) DeleteWorkflow(ctx context.Context, id string) error {
	return b.svc.DeleteWorkflow(ctx, id)
}

func (b *coreServiceBridge) SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	return b.svc.SetEnabled(ctx, id, enabled, expected)
}
