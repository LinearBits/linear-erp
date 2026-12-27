package workflow

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowgraph "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/graph"
)

func prepareLogicGraphExecution(wf *wftypes.Workflow, logicKey string, input map[string]any) {
	workflowgraph.PrepareExecution(wf, logicKey, input)
}

func extractGraphOutputs(exec *wftypes.WorkflowExecution) (zenOut, logicOut map[string]any) {
	return workflowgraph.ExtractOutputs(exec)
}

func nodeExecutionTrace(logicKey string, exec *wftypes.WorkflowExecution) []map[string]any {
	return workflowgraph.NodeExecutionTrace(logicKey, exec)
}

func catalogUsesGraph(logicKey string) bool {
	return workflowgraph.UsesGraph(logicKey)
}
