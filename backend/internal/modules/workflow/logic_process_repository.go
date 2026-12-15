package workflow

import (
	"context"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
)

// The process-run API types are defined once, by the logic service.
type (
	LogicProcessRun           = logicsvc.LogicProcessRun
	StartLogicProcessRequest  = logicsvc.StartLogicProcessRequest
	SignalLogicProcessRequest = logicsvc.SignalLogicProcessRequest
	ProcessRunListQuery       = logicsvc.ProcessRunListQuery
	ProcessRunPage            = logicsvc.ProcessRunPage
)

// ListLogicProcessRuns returns one page of the caller's process runs, newest
// first.
func (s *Service) ListLogicProcessRuns(ctx context.Context, query ProcessRunListQuery) (*ProcessRunPage, error) {
	return s.logic.ListLogicProcessRuns(ctx, query)
}
