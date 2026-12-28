package workflowsvc

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// PreviewExpression evaluates an expression for the canvas inspector preview.
// A {{ }} template goes through the resolver a run uses, so the preview shows
// the value, the type, the error and the warnings the step would get: a field
// the sample record does not have previews as blank with a missing_field
// warning, exactly what the run records.
func (s *Service) PreviewExpression(_ context.Context, req wftypes.ExpressionPreviewRequest) (*wftypes.ExpressionPreviewResponse, error) {
	evalCtx := previewContext(req)
	result, missing, err := expressions.Preview(req.Expression, evalCtx)
	if err != nil {
		//nolint:nilerr // preview endpoint returns syntax error in response payload
		return &wftypes.ExpressionPreviewResponse{Error: err.Error(), Type: "error"}, nil
	}
	resp := &wftypes.ExpressionPreviewResponse{Result: result, Type: previewResultType(result)}
	for _, field := range missing {
		resp.Warnings = append(resp.Warnings, wftypes.NodeWarning{
			Code: wftypes.WarnMissingField, Expression: field.Expression, Path: field.Path,
		})
	}
	return resp, nil
}

// previewContext builds the template context of a preview request. The
// client's sample context wins over upstream outputs on a name clash. A
// preview has no execution order, so the upstream outputs are flattened the
// way a run without one flattens them: the lowest node id wins an output name
// two nodes share, and the same request always previews the same value.
func previewContext(req wftypes.ExpressionPreviewRequest) expressions.EvalContext {
	upstream := req.UpstreamOutputs
	if upstream == nil {
		upstream = req.NodeOutputs
	}
	flat := expressions.FlattenOutputs(upstream)
	// $json and $input carry the record under preview; their fields are also
	// readable as json.<field>.
	for _, key := range []string{"$input", "$json"} {
		if record, ok := req.Context[key].(map[string]any); ok {
			maps.Copy(flat, record)
		}
	}
	maps.Copy(flat, req.Context)

	evalCtx := expressions.BuildEvalContext(flat, upstream, req.Env)
	for _, wf := range []map[string]any{previewMap(req.Context, "workflow"), previewMap(req.Context, "$workflow"), req.Workflow} {
		if wf != nil {
			evalCtx.Workflow = wf
		}
	}
	if sampleNodes, ok := req.Context["nodes"].(map[string]any); ok {
		for name, payload := range sampleNodes {
			if _, exists := evalCtx.Node[name]; !exists {
				evalCtx.Node[name] = map[string]any{"outputs": payload}
			}
		}
	}
	return evalCtx
}

// ExecuteNode runs a single node that is not saved yet (NDV test step).
func (s *Service) ExecuteNode(ctx context.Context, req wftypes.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return s.runSingleNode(ctx, &wftypes.Workflow{Nodes: []wftypes.Node{req.Node}}, wfexec.ExecuteNodeRequest{
		NodeID:          req.Node.ID,
		Inputs:          req.Inputs,
		UpstreamOutputs: req.UpstreamOutputs,
	})
}

// RunNode executes one node from a saved workflow graph.
func (s *Service) RunNode(ctx context.Context, workflowID string, req wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	wf, err := s.repo().GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, err
	}
	if err := runnable(wf); err != nil {
		return nil, err
	}
	return s.runSingleNode(withRunOrigin(ctx, wf.ID), wf, wfexec.ExecuteNodeRequest{
		NodeID:          req.NodeID,
		Inputs:          req.Inputs,
		UpstreamOutputs: req.UpstreamOutputs,
		UsePin:          req.UsePin,
	})
}

// ExecuteNodeByType runs a node type directly (playground). The inputs are
// data handed to the node as given, so nothing in them is read as a template.
func (s *Service) ExecuteNodeByType(ctx context.Context, nodeType string, inputs map[string]any) (*wftypes.NodeExecution, error) {
	node := wftypes.Node{ID: uuid.NewString(), Type: nodeType}
	for _, name := range slices.Sorted(maps.Keys(inputs)) {
		node.Inputs = append(node.Inputs, wftypes.Parameter{Name: name, Value: wftypes.Opaque{Value: inputs[name]}})
	}
	return s.runSingleNode(ctx, &wftypes.Workflow{Nodes: []wftypes.Node{node}}, wfexec.ExecuteNodeRequest{NodeID: node.ID})
}

// runSingleNode executes one node with the environment of the caller's scope:
// the company's secrets and plugin context variables, exactly what a full run
// of the workflow gets. A step test must not fail on a secret the run has.
func (s *Service) runSingleNode(ctx context.Context, wf *wftypes.Workflow, req wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	env := s.cfg.EnvForContext(ctx)
	// Single-node tests (NDV, RunNode, playground) always execute in test mode
	// so draft decision tables and custom rules can be previewed safely.
	env.TestRun = true
	req.Env = &env
	return s.exec().ExecuteNodeInWorkflow(ctx, wf, req)
}

func previewMap(sample map[string]any, key string) map[string]any {
	value, _ := sample[key].(map[string]any)
	return value
}

func previewResultType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case int, int32, int64, uint64, float32, float64:
		return "number"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return "unknown"
	}
}
