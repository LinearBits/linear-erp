package logic

import (
	"context"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// readPauseTimeout reads how long a pausing wait node lets the run wait. No
// timeout output means no limit (zero). The wait node validates its setting,
// so a value that is not a wait a step may ask for (nodes.ValidProcessWaitMs)
// is a broken pause and an error, never an unlimited wait.
func readPauseTimeout(node wftypes.Node, res nodes.NodeResult) (time.Duration, error) {
	raw, limited := res.Outputs[nodes.ProcessPauseTimeoutOutput]
	if !limited {
		return 0, nil
	}
	ms, isNumber := nodes.ToNumber(raw)
	if !isNumber || !nodes.ValidProcessWaitMs(ms) {
		return 0, fmt.Errorf("wait node %q paused with an invalid %s", node.ID, nodes.ProcessPauseTimeoutOutput)
	}
	return time.Duration(ms * float64(time.Millisecond)), nil
}

// waitDeadline is when a run that pauses now for timeout stops waiting; nil
// when the wait has no limit. The deadline is stored with microsecond
// precision, the precision of the clock it is later compared with.
func waitDeadline(now time.Time, timeout time.Duration) *time.Time {
	if timeout <= 0 {
		return nil
	}
	deadline := now.Add(timeout).UTC().Truncate(time.Microsecond)
	return &deadline
}

// waitExpired reports whether a run is still waiting although the deadline of
// its wait step has passed.
func waitExpired(rec *ProcessRunRecord, now time.Time) bool {
	deadline := rec.Checkpoint.WaitDeadline
	return rec.Status == logicProcessStatusWaiting && deadline != nil && !now.Before(*deadline)
}

// waitTimedOutMessage words the failure of a run whose wait step ran out of
// time. It is the run's error and the conflict a late signal is answered with.
func waitTimedOutMessage(rec *ProcessRunRecord) string {
	return fmt.Sprintf("wait step %q timed out: signal %q did not arrive by %s",
		rec.WaitNodeID, rec.WaitSignalName, rec.Checkpoint.WaitDeadline.Format(time.RFC3339))
}

// expireProcessWait fails a locked run whose wait deadline has passed and
// stores it. The caller holds the row lock, so a signal and the recovery pass
// cannot both decide the run. The wait step of the trace becomes an error
// step; the run keeps the name of the step and signal it stopped waiting on.
func (s *Service) expireProcessWait(txCtx context.Context, rec *ProcessRunRecord) error {
	message := waitTimedOutMessage(rec)
	steps := restoreTraceSteps(rec.Trace)
	for _, step := range steps {
		if step["node_id"] == rec.WaitNodeID && step["status"] == processStepWaiting {
			step["status"] = processStepError
			step["error"] = message
		}
	}
	rec.Trace = ScrubExecutionTrace(processTrace(rec.Checkpoint, steps))
	failProcessRun(rec, message)
	rec.UpdatedAt = time.Now()
	if err := s.repo.UpdateLogicProcessRun(txCtx, rec); err != nil {
		return logging.LogInfraErrorAndReturn(txCtx, "workflow.logic.process.expire_wait_update_failed", "workflow.logic.process.expireProcessWait", "update_run", err)
	}
	return nil
}

// waitTimedOutConflict is the answer to a signal that arrives after the wait
// it answers has timed out.
func waitTimedOutConflict(rec *ProcessRunRecord) error {
	return apperr.Conflict(rec.Error).WithDetails(map[string]any{
		"waitNodeId":     rec.WaitNodeID,
		"waitSignalName": rec.WaitSignalName,
		"waitDeadline":   rec.Checkpoint.WaitDeadline,
	})
}
