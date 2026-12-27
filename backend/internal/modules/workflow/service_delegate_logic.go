package workflow

import (
	"context"
	"strings"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// ExecuteLogic evaluates a logic key: the published rule when
// req.RequirePublished, the company draft otherwise (simulate).
func (s *Service) ExecuteLogic(ctx context.Context, logicKey string, req ExecuteLogicRequest) (*SimulateLogicResponse, error) {
	return s.logic.ExecuteLogic(ctx, logicKey, req)
}

func (s *Service) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]workflowrepo.LogicExecution, error) {
	runs, err := s.logic.ListLogicExecutions(ctx, logicKey, limit)
	if err != nil {
		return nil, err
	}
	return s.nameAskers(ctx, s.visibleRuns(ctx, logicKey, runs)), nil
}

func (s *Service) GetLogicExecution(ctx context.Context, id string) (*workflowrepo.LogicExecution, error) {
	run, err := s.logic.GetLogicExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	return &s.nameAskers(ctx, s.visibleRuns(ctx, run.LogicKey, []workflowrepo.LogicExecution{*run}))[0], nil
}

func (s *Service) StartLogicProcess(ctx context.Context, logicKey string, req StartLogicProcessRequest) (*LogicProcessRun, error) {
	return s.logic.StartLogicProcess(ctx, logicKey, req)
}

func (s *Service) SignalLogicProcess(ctx context.Context, runID string, req SignalLogicProcessRequest) (*LogicProcessRun, error) {
	return s.logic.SignalLogicProcess(ctx, runID, req)
}

func (s *Service) GetLogicProcessRun(ctx context.Context, runID string) (*LogicProcessRun, error) {
	return s.logic.GetLogicProcessRun(ctx, runID)
}

func (s *Service) CancelLogicProcess(ctx context.Context, runID string) (*LogicProcessRun, error) {
	return s.logic.CancelLogicProcess(ctx, runID)
}

func (s *Service) advanceLogicProcessRun(ctx context.Context, runID string) (*LogicProcessRun, error) {
	return s.logic.AdvanceLogicProcessRun(ctx, runID)
}

func (s *Service) mapLogicOutput(ctx context.Context, logicKey string, input, zenOut map[string]any) (map[string]any, error) {
	return s.logic.MapLogicOutput(ctx, logicKey, input, zenOut)
}

func enrichLogicTableInput(logicKey string, input map[string]any) map[string]any {
	return logicsvc.EnrichLogicTableInput(logicKey, input)
}

func catalogIsProcess(logicKey string) bool {
	entry := LogicCatalogEntryByKey(logicKey)
	if entry == nil {
		return false
	}
	if strings.EqualFold(entry.Kind, "process") {
		return true
	}
	return strings.EqualFold(entry.Representation, "process")
}

func toFloat64(v any) float64 {
	return conv.ToFloat64(v)
}

func stringifyCEL(v any) string {
	return logicsvc.StringifyCEL(v)
}
