package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// logicRunnerAdapter serves other modules through platform/logicengine/runner.
// It always evaluates what is published.
type logicRunnerAdapter struct {
	svc *Service
}

func (a *logicRunnerAdapter) Execute(ctx context.Context, logicKey string, input map[string]any, tableID string) (*runner.Result, error) {
	res, err := a.svc.ExecuteLogic(ctx, logicKey, ExecuteLogicRequest{
		Input:            input,
		TableID:          tableID,
		RequirePublished: true,
	})
	if err != nil {
		return nil, err
	}
	return &runner.Result{
		Output:       res.Output,
		Trace:        res.Trace,
		FallbackUsed: res.FallbackUsed,
		Error:        res.Error,
	}, nil
}

func (a *logicRunnerAdapter) HasTables(ctx context.Context, logicKey string) (bool, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil {
		return false, nil
	}
	return a.svc.hasLogicTables(ctx, logicKey)
}

func (a *logicRunnerAdapter) IsPublished(ctx context.Context, logicKey string) (bool, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil {
		return false, nil
	}
	return a.svc.isLogicPublished(ctx, logicKey)
}

func registerLogicRunner(svc *Service) {
	runner.Register(&logicRunnerAdapter{svc: svc})
}
