package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func (b *coreServiceBridge) ExecuteTestAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	return b.svc.ExecuteTestAsync(ctx, workflowID, params)
}

func (b *coreServiceBridge) ExecuteAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	return b.svc.ExecuteAsync(ctx, workflowID, params)
}

func (b *coreServiceBridge) ExecuteTrigger(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return b.svc.ExecuteTrigger(ctx, workflowID, env)
}

func (b *coreServiceBridge) ExecuteTriggerAsync(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return b.svc.ExecuteTriggerAsync(ctx, workflowID, env)
}

func (b *coreServiceBridge) EnvForContext(ctx context.Context) nodes.Env {
	return b.svc.EnvForContext(ctx)
}

func (b *coreServiceBridge) ResolveWorkflowCompanyID(ctx context.Context, workflowID string) (string, error) {
	return b.svc.ResolveWorkflowCompanyID(ctx, workflowID)
}

func (b *coreServiceBridge) ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	return b.svc.ListExecutions(ctx, filter)
}

func (b *coreServiceBridge) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	return b.svc.GetExecution(ctx, id)
}

func (b *coreServiceBridge) CancelExecution(ctx context.Context, execID string) (bool, error) {
	return b.svc.CancelExecution(ctx, execID)
}

func (b *coreServiceBridge) RetryExecution(ctx context.Context, originalExecID string, req wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	return b.svc.RetryExecution(ctx, originalExecID, req)
}

func (b *coreServiceBridge) PreviewSchedule(ctx context.Context, req wftypes.SchedulePreviewRequest) (*wftypes.SchedulePreview, error) {
	return b.svc.PreviewSchedule(ctx, req)
}

func (b *coreServiceBridge) GetWorkflowSchedule(ctx context.Context, workflowID string) (*wftypes.WorkflowSchedule, error) {
	return b.svc.GetWorkflowSchedule(ctx, workflowID)
}

func (b *coreServiceBridge) PreviewExpression(ctx context.Context, req wftypes.ExpressionPreviewRequest) (*wftypes.ExpressionPreviewResponse, error) {
	return b.svc.PreviewExpression(ctx, req)
}

func (b *coreServiceBridge) ExecuteNode(ctx context.Context, req wftypes.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return b.svc.ExecuteNode(ctx, req)
}

func (b *coreServiceBridge) RunNode(ctx context.Context, workflowID string, req wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	return b.svc.RunNode(ctx, workflowID, req)
}

func (b *coreServiceBridge) ExecuteNodeByType(ctx context.Context, nodeType string, inputs map[string]any) (*wftypes.NodeExecution, error) {
	return b.svc.ExecuteNodeByType(ctx, nodeType, inputs)
}
