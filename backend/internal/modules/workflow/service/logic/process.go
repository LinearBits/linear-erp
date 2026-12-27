package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// These values match the logic_process_runs and logic_executions status constraints.
const (
	logicProcessStatusPending   = "pending"
	logicProcessStatusRunning   = "running"
	logicProcessStatusWaiting   = "waiting"
	logicProcessStatusCompleted = "success"
	logicProcessStatusFailed    = "error"
	logicProcessStatusCancelled = "cancelled"
)

// CatalogIsProcess reports whether a logic key is process-class.
func (s *Service) CatalogIsProcess(logicKey string) bool {
	entry := s.hooks.CatalogEntryByKey(logicKey)
	if entry == nil {
		return false
	}
	if strings.EqualFold(entry.Kind, "process") {
		return true
	}
	return strings.EqualFold(entry.Representation, "process")
}

func (s *Service) StartLogicProcess(ctx context.Context, logicKey string, req StartLogicProcessRequest) (*LogicProcessRun, error) {
	if !s.CatalogIsProcess(logicKey) {
		return nil, apperr.BadRequest(fmt.Sprintf("logic key %q is not a process-class domain", logicKey))
	}
	if err := s.hooks.ValidateLogicInput(logicKey, req.Input); err != nil {
		return nil, apperr.BadRequest("invalid input: " + err.Error())
	}
	idempotencyKey := strings.TrimSpace(req.IdempotencyKey)
	if idempotencyKey != "" {
		existing, err := s.repo.FindLogicProcessRunByIdempotency(ctx, logicKey, idempotencyKey)
		if err == nil {
			return replayLogicProcessRun(existing, req.Input)
		}
		if !errors.Is(err, s.hooks.ErrNotFound()) {
			return nil, fmt.Errorf("find process run by idempotency key: %w", err)
		}
	}
	checkpoint, err := s.pinProcessRun(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	rec := &ProcessRunRecord{
		ID:             uuid.New().String(),
		LogicKey:       logicKey,
		Status:         logicProcessStatusPending,
		IdempotencyKey: idempotencyKey,
		Input:          req.Input,
		NodeOutputs:    map[string]map[string]any{},
		Trace:          processTrace(checkpoint, nil),
		Checkpoint:     checkpoint,
		StartedBy:      tenant.FromContext(ctx).UserID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.CreateLogicProcessRun(ctx, rec); err != nil {
		// Two concurrent requests can both pass the idempotency lookup above and
		// then both insert. A failed insert with an idempotency key is most
		// likely that unique-constraint collision: return the winning row. If
		// the re-fetch also fails, surface the original error.
		if idempotencyKey != "" {
			if existing, findErr := s.repo.FindLogicProcessRunByIdempotency(ctx, logicKey, idempotencyKey); findErr == nil {
				return replayLogicProcessRun(existing, req.Input)
			}
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "workflow.logic.process.create_run_failed", "workflow.logic.process.StartLogicProcess", "create_run", err)
	}
	if req.Async {
		s.hooks.EnqueueAsyncProcessRun(ctx, rec.ID)
		return logicProcessRunFromRecord(rec), nil
	}
	return s.AdvanceLogicProcessRun(ctx, rec.ID)
}

func replayLogicProcessRun(existing *ProcessRunRecord, input map[string]any) (*LogicProcessRun, error) {
	// A nil input is a key-only lookup after a lost response; a supplied input must match.
	if input != nil {
		requested, err := json.Marshal(input)
		if err != nil {
			return nil, apperr.Validation("process input cannot be encoded")
		}
		stored, err := json.Marshal(existing.Input)
		if err != nil {
			return nil, fmt.Errorf("encode stored process input: %w", err)
		}
		if !bytes.Equal(requested, stored) {
			return nil, apperr.Conflict("idempotency key is already used with different process input")
		}
	}
	return logicProcessRunFromRecord(existing), nil
}

// inCallerTx reports whether ctx carries a database transaction of the
// caller. A run that is started, signalled or cancelled there takes part in
// that transaction: the store already reads and writes through it, and a
// transaction of the runner's own could neither see a run the caller has just
// created nor commit together with the caller's change.
func inCallerTx(ctx context.Context) bool {
	return db.TxFromContext(ctx) != nil
}

// withRunTx runs fn in the caller's transaction when ctx carries one, and in
// a transaction of its own otherwise.
func (s *Service) withRunTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if inCallerTx(ctx) {
		return fn(ctx)
	}
	return s.hooks.WithTx(ctx, fn)
}

// SignalLogicProcess delivers the signal a waiting run is paused on and
// resumes the run. The row is locked (SELECT … FOR UPDATE) while the signal
// is applied, so of two concurrent deliveries exactly one finds the run
// waiting; the other gets a conflict.
//
// Inside a caller's transaction the signal commits or rolls back with it, so
// the steps behind the wait must not execute yet: the run is returned pending
// and the process worker continues it after the commit.
func (s *Service) SignalLogicProcess(ctx context.Context, runID string, req SignalLogicProcessRequest) (*LogicProcessRun, error) {
	var signalled *ProcessRunRecord
	timedOut := false
	if err := s.withRunTx(ctx, func(txCtx context.Context) error {
		locked, err := s.lockProcessRun(txCtx, runID, "SignalLogicProcess")
		if err != nil {
			return err
		}
		signalled = locked
		// A signal that arrives after the wait's deadline does not resume the
		// run: the run fails here, whether or not the recovery pass has seen it.
		if timedOut = waitExpired(locked, time.Now()); timedOut {
			return s.expireProcessWait(txCtx, locked)
		}
		if err := checkAwaitedSignal(locked, req); err != nil {
			return err
		}
		applyProcessSignal(locked, req.Payload)
		if err := s.repo.UpdateLogicProcessRun(txCtx, locked); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "workflow.logic.process.signal_update_failed", "workflow.logic.process.SignalLogicProcess", "update_run", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if timedOut {
		s.recordProcessExecution(ctx, signalled)
		return nil, waitTimedOutConflict(signalled)
	}
	if inCallerTx(ctx) {
		return logicProcessRunFromRecord(signalled), nil
	}
	return s.AdvanceLogicProcessRun(ctx, runID)
}

// checkAwaitedSignal rejects a signal the run is not waiting for. The request
// must name the signal it answers and may name the wait step it answers. Only
// the step is unique within a run: two wait steps can share a signal name, and
// then the name alone lets a decision that is delivered twice (a double click,
// a client retry) answer the next step as well. A request that names its step
// is a conflict once the run has moved on.
func checkAwaitedSignal(rec *ProcessRunRecord, req SignalLogicProcessRequest) error {
	if rec.Status != logicProcessStatusWaiting {
		return apperr.Conflict(fmt.Sprintf("process run is not waiting for a signal (status %s)", rec.Status))
	}
	var mismatch string
	signalName, waitNodeID := strings.TrimSpace(req.SignalName), strings.TrimSpace(req.WaitNodeID)
	switch {
	case signalName != rec.WaitSignalName:
		mismatch = fmt.Sprintf("process run is waiting for signal %q, not %q", rec.WaitSignalName, signalName)
	case waitNodeID != "" && waitNodeID != rec.WaitNodeID:
		mismatch = fmt.Sprintf("process run is waiting at step %q, not %q", rec.WaitNodeID, waitNodeID)
	default:
		return nil
	}
	return apperr.Conflict(mismatch).
		WithDetails(map[string]any{"waitNodeId": rec.WaitNodeID, "waitSignalName": rec.WaitSignalName})
}

// applyProcessSignal turns the awaited signal into the wait node's output:
// the context the node paused with, overlaid with the signal payload. The run
// returns to pending so the next advance continues after the wait node.
func applyProcessSignal(rec *ProcessRunRecord, payload map[string]any) {
	result := make(map[string]any, len(rec.Checkpoint.WaitContext)+len(payload)+1)
	for k, v := range rec.Checkpoint.WaitContext {
		result[k] = v
	}
	for k, v := range payload {
		result[k] = v
	}
	result["signal_received"] = true
	rec.NodeOutputs[rec.WaitNodeID] = map[string]any{"context": result, "result": result}

	steps := restoreTraceSteps(rec.Trace)
	for _, step := range steps {
		if step["node_id"] == rec.WaitNodeID && step["status"] == processStepWaiting {
			step["status"] = processStepCompleted
			if changed := withoutSecrets(plogic.Changes(rec.Checkpoint.WaitContext, payload)); len(changed) > 0 {
				step["changed"] = changed
			}
		}
	}
	rec.Trace = processTrace(rec.Checkpoint, steps)

	rec.Checkpoint.WaitContext = nil
	rec.Checkpoint.WaitDeadline = nil
	rec.WaitNodeID = ""
	rec.WaitSignalName = ""
	rec.Status = logicProcessStatusPending
	rec.UpdatedAt = time.Now()
}

func (s *Service) GetLogicProcessRun(ctx context.Context, runID string) (*LogicProcessRun, error) {
	rec, err := s.repo.GetLogicProcessRun(ctx, runID)
	if err != nil {
		return nil, s.processRunLookupError(ctx, runID, "workflow.logic.process.get_run_failed", "GetLogicProcessRun", err)
	}
	return logicProcessRunFromRecord(rec), nil
}

// CancelLogicProcess cancels a run that has not finished. The row is locked
// so a concurrent advance cannot complete the run between the status check
// and the write. Cancelling an already cancelled run is a no-op; a run that
// finished on its own cannot be cancelled.
func (s *Service) CancelLogicProcess(ctx context.Context, runID string) (*LogicProcessRun, error) {
	var rec *ProcessRunRecord
	if err := s.withRunTx(ctx, func(txCtx context.Context) error {
		locked, err := s.lockProcessRun(txCtx, runID, "CancelLogicProcess")
		if err != nil {
			return err
		}
		rec = locked
		switch locked.Status {
		case logicProcessStatusCancelled:
			return nil
		case logicProcessStatusCompleted, logicProcessStatusFailed:
			return apperr.Conflict(fmt.Sprintf("process run already finished (status %s)", locked.Status))
		}
		now := time.Now()
		locked.Status = logicProcessStatusCancelled
		locked.UpdatedAt = now
		locked.CompletedAt = &now
		if err := s.repo.UpdateLogicProcessRun(txCtx, locked); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "workflow.logic.process.cancel_update_failed", "workflow.logic.process.CancelLogicProcess", "update_run", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return logicProcessRunFromRecord(rec), nil
}

// lockProcessRun reads the run row FOR UPDATE inside the caller's transaction.
func (s *Service) lockProcessRun(txCtx context.Context, runID, operation string) (*ProcessRunRecord, error) {
	locked, err := s.repo.GetLogicProcessRunForUpdate(txCtx, runID)
	if err != nil {
		return nil, s.processRunLookupError(txCtx, runID, "workflow.logic.process.get_run_for_update_failed", operation, err)
	}
	return locked, nil
}

// processRunLookupError maps a failed run lookup: an unknown run id is the
// caller's mistake (not found), anything else is an infrastructure failure.
func (s *Service) processRunLookupError(ctx context.Context, runID, event, operation string, err error) error {
	if errors.Is(err, s.hooks.ErrNotFound()) {
		return apperr.NotFound("process run", runID)
	}
	return logging.LogInfraErrorAndReturn(ctx, event, "workflow.logic.process."+operation, "get_run", err)
}

func isStaleRunning(rec *ProcessRunRecord) bool {
	return rec.Status == logicProcessStatusRunning &&
		(rec.UpdatedAt.IsZero() || time.Since(rec.UpdatedAt) > wftypes.ProcessRunStaleLease)
}
