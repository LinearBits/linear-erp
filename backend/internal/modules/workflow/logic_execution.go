package workflow

import logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"

// ExecuteLogicRequest and SimulateLogicResponse are the logic evaluation
// request and response of the logic service.
type (
	ExecuteLogicRequest   = logicsvc.ExecuteLogicRequest
	SimulateLogicResponse = logicsvc.SimulateLogicResponse
)
