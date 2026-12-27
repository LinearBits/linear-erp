package workflow

import (
	"context"
	"time"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type logicRepoAdapter struct {
	repo *Repository
}

func (a logicRepoAdapter) GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error) {
	return a.repo.GetDecisionTableJDM(ctx, id)
}

func (a logicRepoAdapter) CreateLogicExecution(ctx context.Context, ex *logicsvc.LogicExecution) error {
	return a.repo.CreateLogicExecution(ctx, ex)
}

func (a logicRepoAdapter) CreateLogicExecutionsBatch(ctx context.Context, executions []*logicsvc.LogicExecution) error {
	return a.repo.CreateLogicExecutionsBatch(ctx, executions)
}

func (a logicRepoAdapter) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]logicsvc.LogicExecution, error) {
	return a.repo.ListLogicExecutions(ctx, logicKey, limit)
}

func (a logicRepoAdapter) ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) ([]logicsvc.LogicExecution, error) {
	return a.repo.ListRecordDecisions(ctx, entityType, entityID, limit)
}

func (a logicRepoAdapter) GetLogicExecution(ctx context.Context, id string) (*logicsvc.LogicExecution, error) {
	return a.repo.GetLogicExecution(ctx, id)
}

func (a logicRepoAdapter) CreateLogicProcessRun(ctx context.Context, run *logicsvc.ProcessRunRecord) error {
	return a.repo.CreateLogicProcessRun(ctx, run)
}

func (a logicRepoAdapter) GetLogicProcessRun(ctx context.Context, id string) (*logicsvc.ProcessRunRecord, error) {
	return a.repo.GetLogicProcessRun(ctx, id)
}

func (a logicRepoAdapter) GetLogicProcessRunForUpdate(ctx context.Context, id string) (*logicsvc.ProcessRunRecord, error) {
	return a.repo.GetLogicProcessRunForUpdate(ctx, id)
}

func (a logicRepoAdapter) FindLogicProcessRunByIdempotency(ctx context.Context, logicKey, idempotencyKey string) (*logicsvc.ProcessRunRecord, error) {
	return a.repo.FindLogicProcessRunByIdempotency(ctx, logicKey, idempotencyKey)
}

func (a logicRepoAdapter) UpdateLogicProcessRun(ctx context.Context, run *logicsvc.ProcessRunRecord) error {
	return a.repo.UpdateLogicProcessRun(ctx, run)
}

func (a logicRepoAdapter) UpdateClaimedLogicProcessRun(ctx context.Context, run *logicsvc.ProcessRunRecord, expectedUpdatedAt time.Time) (bool, error) {
	return a.repo.UpdateClaimedLogicProcessRun(ctx, run, expectedUpdatedAt)
}

func (a logicRepoAdapter) HeartbeatLogicProcessRun(ctx context.Context, id string, expectedUpdatedAt, nextUpdatedAt time.Time) (bool, error) {
	return a.repo.HeartbeatLogicProcessRun(ctx, id, expectedUpdatedAt, nextUpdatedAt)
}

func (a logicRepoAdapter) CheckpointLogicProcessRun(ctx context.Context, run *logicsvc.ProcessRunRecord, expectedUpdatedAt time.Time, step wftypes.ProcessRunStep) (bool, error) {
	return a.repo.CheckpointLogicProcessRun(ctx, run, expectedUpdatedAt, step)
}

func (a logicRepoAdapter) ListLogicProcessRuns(ctx context.Context, filter wftypes.ProcessRunFilter) ([]logicsvc.ProcessRunRecord, error) {
	return a.repo.ListLogicProcessRuns(ctx, filter)
}
