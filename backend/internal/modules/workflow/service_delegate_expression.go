package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// PreviewExpression evaluates an expression for the canvas inspector preview.
func (s *Service) PreviewExpression(ctx context.Context, req wftypes.ExpressionPreviewRequest) (*wftypes.ExpressionPreviewResponse, error) {
	return s.workflowSvc().PreviewExpression(ctx, req)
}

// ExecuteNode runs a single workflow node for NDV test / playground.
func (s *Service) ExecuteNode(ctx context.Context, req wftypes.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return s.workflowSvc().ExecuteNode(ctx, req)
}

// RunNode executes one node from a saved workflow.
func (s *Service) RunNode(ctx context.Context, workflowID string, req wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	ne, err := s.workflowSvc().RunNode(ctx, workflowID, req)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return ne, nil
}

// ExecuteNodeByType runs a node type directly (playground).
func (s *Service) ExecuteNodeByType(ctx context.Context, nodeType string, inputs map[string]any) (*wftypes.NodeExecution, error) {
	return s.workflowSvc().ExecuteNodeByType(ctx, nodeType, inputs)
}
