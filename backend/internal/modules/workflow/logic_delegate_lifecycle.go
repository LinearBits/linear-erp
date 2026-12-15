package workflow

import (
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const (
	checkStatusPass = workflowlifecycle.StatusPass
	checkStatusFail = workflowlifecycle.StatusFail
	checkStatusSkip = workflowlifecycle.StatusSkip
	checkStatusWarn = workflowlifecycle.StatusWarn
)

func allowedNodeTypesForLogic(logicKey string) map[string]bool {
	return workflowlifecycle.AllowedNodeTypesForLogic(logicKey)
}

func validateLogicGraphCEL(graph wftypes.WorkflowGraph) error {
	return workflowlifecycle.ValidateGraphCEL(graph)
}
