package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type logicProcessRunnerAdapter struct {
	svc *Service
}

func (a *logicProcessRunnerAdapter) Start(
	ctx context.Context,
	logicKey string,
	input map[string]any,
	idempotencyKey string,
) (*process.ProcessRun, error) {
	run, err := a.svc.StartLogicProcess(ctx, logicKey, StartLogicProcessRequest{
		Input:          input,
		IdempotencyKey: idempotencyKey,
		Async:          false,
	})
	if err != nil {
		return nil, err
	}
	return toProcessRun(run)
}

func (a *logicProcessRunnerAdapter) Signal(
	ctx context.Context,
	runID string,
	answer process.Answer,
) (*process.ProcessRun, error) {
	run, err := a.svc.SignalLogicProcess(ctx, runID, SignalLogicProcessRequest{
		SignalName: answer.SignalName,
		WaitNodeID: answer.WaitNodeID,
		Payload:    answer.Payload,
	})
	if err != nil {
		return nil, err
	}
	a.resumeAfterCommit(ctx, runID)
	return toProcessRun(run)
}

// resumeAfterCommit queues the advance of a run that was signalled inside the
// caller's transaction, where the logic service leaves it pending. The job's
// claim waits on the row lock that transaction holds on the run: after a
// commit it continues the run, after a rollback it finds the run still
// waiting and does nothing. A full queue is not an error, because the
// worker's recovery pass picks up every pending run.
//
// The job is queued before the commit because nothing tells this module when
// the caller's transaction ends. Until it does, the job occupies one process
// worker, so callers should signal late in a short transaction; and while the
// queue is full, Submit keeps the caller waiting for a slot (bounded by its
// own timeout) before it leaves the run to the recovery pass.
func (a *logicProcessRunnerAdapter) resumeAfterCommit(ctx context.Context, runID string) {
	if db.TxFromContext(ctx) == nil || a.svc.processWorker == nil {
		return
	}
	a.svc.processWorker.Submit(ctx, orchestration.ProcessRunJob{RunID: runID, Scope: tenant.FromContext(ctx)})
}

func (a *logicProcessRunnerAdapter) Cancel(ctx context.Context, runID string) (*process.ProcessRun, error) {
	run, err := a.svc.CancelLogicProcess(ctx, runID)
	if err != nil {
		return nil, err
	}
	return toProcessRun(run)
}

func registerLogicProcessRunner(svc *Service) {
	process.Register(&logicProcessRunnerAdapter{svc: svc})
}

func toProcessRun(run *LogicProcessRun) (*process.ProcessRun, error) {
	out := &process.ProcessRun{
		ID:             run.ID,
		LogicKey:       run.LogicKey,
		Status:         run.Status,
		Error:          run.Error,
		WaitNodeID:     run.WaitNodeID,
		WaitSignalName: run.WaitSignalName,
		WaitContext:    run.WaitContext,
		Source:         run.Tier,
		Revision:       run.RevisionNumber,
	}
	if len(run.Output) > 0 {
		if err := json.Unmarshal(run.Output, &out.Output); err != nil {
			return nil, fmt.Errorf("decode output of process run %s: %w", run.ID, err)
		}
	}
	return out, nil
}
