package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
)

// Executor runs workflows against the node registry.
type Executor struct {
	inner *wfexec.Executor
}

// NewExecutor builds an Executor. If registry is nil, nodes.Default is used.
func NewExecutor(registry *nodes.Registry, env any) *Executor {
	return &Executor{inner: wfexec.NewExecutor(registry, env)}
}

// Env returns the executor's default environment payload.
func (e *Executor) Env() any {
	return e.inner.Env()
}

// ExecuteWithEnv runs the workflow with a caller-supplied env override.
func (e *Executor) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env any) (*wftypes.WorkflowExecution, error) {
	return e.inner.ExecuteWithEnv(ctx, wf, env)
}

// Execute runs the workflow synchronously and returns the resulting execution record.
func (e *Executor) Execute(ctx context.Context, wf *wftypes.Workflow) (*wftypes.WorkflowExecution, error) {
	return e.inner.Execute(ctx, wf)
}

// ExecuteNodeInWorkflow runs one node within a workflow graph.
func (e *Executor) ExecuteNodeInWorkflow(ctx context.Context, wf *wftypes.Workflow, req wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return e.inner.ExecuteNode(ctx, wf, req)
}
