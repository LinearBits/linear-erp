package workflowsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/flowcontrol"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A run parks at a step that waits for something outside it (an approver's
// decision, a point in time): the executor stops there and reports the run
// waiting, the run is stored as waiting together with what it waits for
// (RunWaitStore), and it holds no worker. When the wait is over the sweeper
// claims the run and executes it again from where it stopped: every step it
// completed keeps its result, the waiting step continues with the decision or
// the elapsed time, and the steps it had not reached run.
//
// No run waits forever. A delay wait ends at its own time. An approval wait
// ends with the decision; when the request is cancelled instead (by an
// administrator, or because the request row was deleted) the run fails at
// the waiting step with a plain message, and a request nobody decides within
// runWaitApprovalMaxAge is closed and the run fails the same way. The failure
// is announced like any other (workflow.run.failed), which is how the
// workflow's owner hears about it.

// RunWaitStore keeps what parked runs wait for.
type RunWaitStore interface {
	InsertRunWait(ctx context.Context, w *wftypes.RunWait) error
	DecideRunWait(ctx context.Context, executionID string, result map[string]any) (bool, error)
	// ClaimDueRunWaits takes up to limit parked runs whose wait is over:
	// due, or waiting for an approval request since before abandonBefore
	// without a decision (returned with a nil Result).
	ClaimDueRunWaits(ctx context.Context, limit int, abandonBefore time.Time) ([]wftypes.RunWait, error)
	CancelWaitingExecution(ctx context.Context, execID string) (approvalID string, cancelled bool, err error)
}

// RunApprovals creates and closes the approval requests parked runs wait for.
type RunApprovals interface {
	// RequestApproval creates the request in the caller's transaction and
	// returns its id. Deciding it calls DecideApproval; cancelling it calls
	// AbandonApproval.
	RequestApproval(ctx context.Context, req RunApprovalRequest) (string, error)
	// CancelApproval closes a pending request nobody needs to decide any
	// more, with the reason shown to its requesters.
	CancelApproval(ctx context.Context, approvalID, reason string) error
}

// RunApprovalRequest is the approval request of a run's waiting step.
type RunApprovalRequest struct {
	ExecutionID  string
	WorkflowID   string
	WorkflowName string
	// RecordType and RecordID name the record the run is about (its
	// event's record), so the approver sees what they decide on.
	RecordType string
	RecordID   string
	Ask        nodes.ApprovalAsk
}

const (
	// runWaitSweepBatch bounds how many due runs one claim takes.
	runWaitSweepBatch = 50
	// runWaitResumeTimeout bounds the reads that rebuild a resumed run.
	runWaitResumeTimeout = 30 * time.Second
	// runWaitApprovalMaxAge is how long a run waits for an approval request
	// nobody decides before it stops. A company's own limit (Settings >
	// Workflow, approval expiry) rejects the request earlier and the run
	// continues on "rejected"; this is the backstop when none is set.
	runWaitApprovalMaxAge = 30 * 24 * time.Hour
	// runWaitAbandonedKey marks the result of an approval wait whose request
	// was cancelled: the message the run fails with instead of continuing.
	runWaitAbandonedKey = "__abandoned__"
)

// runWaitExpiredMessage is why a run stopped when nobody decided its request.
var runWaitExpiredMessage = fmt.Sprintf("Nobody decided the approval request within %d days, so the run stopped.", int(runWaitApprovalMaxAge/(24*time.Hour)))

// errRunNotParked rolls back a park whose run was finished from outside
// (cancelled) while it executed: nothing must wait for it.
var errRunNotParked = errors.New("run was finished before it parked")

// parkRun stores a run the executor reported waiting, with what it waits for,
// in one transaction: the approval request of its waiting step (or its
// resume time), the waiting record and the wait itself. A run that cannot
// park (no approval requests here, a broken park) fails at its waiting step
// instead, and is stored as failed.
func (s *Service) parkRun(ctx context.Context, final *wftypes.WorkflowExecution) error {
	idx, park, err := waitingStep(final)
	if err == nil {
		err = s.storePark(ctx, final, idx, park)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errRunNotParked):
		return s.repo().UpdateExecution(ctx, final)
	}
	logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.park_failed",
		logging.ErrorAttr(err),
		slog.String("execution_id", final.ID),
		slog.String(logging.FieldFailureLocation, "workflow.run.parkRun"),
	)
	failWaitingStep(final, idx, err)
	return s.repo().UpdateExecution(ctx, final)
}

func (s *Service) storePark(ctx context.Context, final *wftypes.WorkflowExecution, idx int, park nodes.RunPark) error {
	if s.cfg.Waits == nil || s.cfg.RunInTx == nil {
		return errors.New("this server cannot park runs")
	}
	step := &final.NodeExecutions[idx]
	wait := &wftypes.RunWait{ExecutionID: final.ID, TenantID: final.TenantID, CompanyID: final.CompanyID, NodeID: step.NodeID}
	sealed, err := s.sealMaskedOutputs(final)
	if err != nil {
		return err
	}
	wait.SealedOutputs = sealed
	recorded := maps.Clone(step.Outputs)
	return s.cfg.RunInTx(ctx, func(txCtx context.Context) error {
		step.Outputs = maps.Clone(recorded)
		switch park.WaitingFor {
		case nodes.ParkForApproval:
			if s.cfg.Approvals == nil {
				return errors.New("approval requests are not available on this server")
			}
			id, err := s.cfg.Approvals.RequestApproval(txCtx, RunApprovalRequest{
				ExecutionID: final.ID, WorkflowID: final.WorkflowID, WorkflowName: final.WorkflowName,
				RecordType: final.EntityType, RecordID: final.EntityID, Ask: askWithStarter(park.Approval, final),
			})
			if err != nil {
				return fmt.Errorf("request approval: %w", err)
			}
			wait.ApprovalID = id
			step.Outputs["approvalId"] = id
		case nodes.ParkForTime:
			at := park.ResumeAt
			wait.ResumeAt = &at
		}
		if err := s.repo().UpdateExecution(txCtx, final); err != nil {
			return err
		}
		if final.Status != wftypes.StatusWaiting {
			return errRunNotParked
		}
		return s.cfg.Waits.InsertRunWait(txCtx, wait)
	})
}

// sealMaskedOutputs encrypts the outputs of the completed steps that run
// history masks, which the resumed run could not read back from it.
func (s *Service) sealMaskedOutputs(run *wftypes.WorkflowExecution) (string, error) {
	masked := map[string]map[string]any{}
	for _, ne := range run.NodeExecutions {
		outputs, held := run.Results[ne.NodeID]
		if held && ne.Status == wftypes.StatusCompleted &&
			(hasMaskedValue(ne.Outputs) || hasMaskedValue(redact.Value(outputs))) {
			masked[ne.NodeID] = outputs
		}
	}
	if len(masked) == 0 {
		return "", nil
	}
	if s.cfg.TriggerVault == nil {
		return "", errors.New("this server has no encryption key to keep the secret values the next steps may need")
	}
	sealed, err := s.seal(masked, run.CompanyID)
	if err != nil {
		return "", fmt.Errorf("keep the outputs of the steps before the wait: %w", err)
	}
	return sealed, nil
}

// openMaskedOutputs reads back what sealMaskedOutputs kept.
func (s *Service) openMaskedOutputs(wait wftypes.RunWait) (map[string]map[string]any, error) {
	if wait.SealedOutputs == "" {
		return nil, nil
	}
	if s.cfg.TriggerVault == nil {
		return nil, errors.New("the secret values this run needs to continue cannot be read on this server")
	}
	raw, err := s.cfg.TriggerVault.Decrypt(wait.SealedOutputs, wait.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("the secret values this run needs to continue cannot be read: %w", err)
	}
	var outputs map[string]map[string]any
	if err := json.Unmarshal([]byte(raw), &outputs); err != nil {
		return nil, fmt.Errorf("the secret values this run needs to continue cannot be read: %w", err)
	}
	return outputs, nil
}

// askWithStarter adds whoever started the run by hand to the requesters of
// its approval request. Asking for approval and giving it are two people's
// jobs: the user who pressed Run may not decide what their own run asks, as
// the user who caused an event may not (the step names that one itself). As
// for every request, a company administrator who is the only one able to
// decide still may (approvalchain.CanSelfApprove). A test run is the author
// trying the workflow out and a run started by a schedule, a webhook or an
// event was started by nobody; their requests are left as the step made them,
// and so is the replay of such a run.
func askWithStarter(ask nodes.ApprovalAsk, run *wftypes.WorkflowExecution) nodes.ApprovalAsk {
	if run.Input == nil || run.Mode == wftypes.ExecutionModeTest || run.Input.TriggerKind != "" {
		return ask
	}
	starter := strings.TrimSpace(run.Input.StartedBy)
	if starter == "" || slices.Contains(ask.RequesterIDs, starter) {
		return ask
	}
	ask.RequesterIDs = append(slices.Clone(ask.RequesterIDs), starter)
	return ask
}

// waitingStep finds the step a waiting run parked at and what it waits for.
func waitingStep(run *wftypes.WorkflowExecution) (int, nodes.RunPark, error) {
	for i := len(run.NodeExecutions) - 1; i >= 0; i-- {
		ne := run.NodeExecutions[i]
		if ne.Status != wftypes.StatusWaiting {
			continue
		}
		park, ok := nodes.DecodeRunPark(ne.Outputs)
		if !ok {
			return i, nodes.RunPark{}, fmt.Errorf("step %q parked the run without saying what it waits for", ne.NodeID)
		}
		return i, park, nil
	}
	return -1, nodes.RunPark{}, errors.New("the run stopped to wait, but no step waits")
}

// failWaitingStep records a run that could not park as failed at the step
// that tried to.
func failWaitingStep(run *wftypes.WorkflowExecution, idx int, cause error) {
	// The plain sentence of a refusal ("the user this step asks ... is not an
	// active member"), without the code and kind an error carries for logs.
	message := "This step could not wait: " + nodes.ErrorText(unwrapParkCause(cause))
	run.Status, run.Error = wftypes.StatusError, message
	if idx >= 0 {
		step := &run.NodeExecutions[idx]
		step.Status, step.Error, step.ErrorCode = wftypes.StatusError, message, wftypes.NodeErrFailed
	}
}

// unwrapParkCause returns the client error a failed park was wrapped around
// ("request approval: ..."), when there is one, so its message is shown as
// written; any other cause is returned as it is.
func unwrapParkCause(cause error) error {
	var appErr *apperr.AppError
	if errors.As(cause, &appErr) {
		return appErr
	}
	return cause
}

// DecideApproval continues the run waiting for the approval request of its
// execution: approved or rejected, with the approver's reason. It runs in the
// transaction that records the decision, so the run is due exactly when the
// decision commits; the sweeper is woken once it has. A request no run waits
// for any more (the run was cancelled) is answered by nothing.
func (s *Service) DecideApproval(ctx context.Context, executionID, decision, reason string) error {
	if decision != flowcontrol.ApprovedOutput && decision != flowcontrol.RejectedOutput {
		return apperr.Validation(fmt.Sprintf("a waiting run continues on approved or rejected, not %q", decision))
	}
	result := flowcontrol.ApprovalDecisionOutputs(decision, reason, tenant.FromContext(ctx).UserID, "")
	delete(result, "approvalId")
	return s.endApprovalWait(ctx, executionID, result)
}

// AbandonApproval stops the run waiting for the approval request of its
// execution because the request was cancelled: nobody will decide it. The
// run fails at its waiting step with message, once the cancellation commits.
func (s *Service) AbandonApproval(ctx context.Context, executionID, message string) error {
	if message = strings.TrimSpace(message); message == "" {
		message = "The approval request was cancelled, so the run stopped."
	}
	return s.endApprovalWait(ctx, executionID, map[string]any{runWaitAbandonedKey: message})
}

// endApprovalWait records result on the wait of executionID and wakes the
// sweeper once the caller's transaction commits.
func (s *Service) endApprovalWait(ctx context.Context, executionID string, result map[string]any) error {
	if s.cfg.Waits == nil {
		return errors.New("this server cannot resume parked runs")
	}
	found, err := s.cfg.Waits.DecideRunWait(ctx, executionID, result)
	if err != nil || !found {
		return err
	}
	// Without a transaction that runs commit hooks, the sweeper finds the
	// run within a minute.
	db.AfterCommit(ctx, func() {
		safe.Go(logging.RootContext("workflow", "run_wait_resume"), "erp.workflow.resume_due_runs", func(ctx context.Context) {
			_ = s.resumeDueRuns(ctx)
		})
	})
	return nil
}

// CancelWaitingRun cancels a parked run the caller may see, and closes the
// approval request it waited for. cancelled is false when the run was not
// waiting.
func (s *Service) CancelWaitingRun(ctx context.Context, execID string) (bool, error) {
	if s.cfg.Waits == nil {
		return false, nil
	}
	exec, err := s.repo().GetExecution(ctx, execID)
	if err != nil {
		return false, err
	}
	if exec.Status != wftypes.StatusWaiting {
		return false, nil
	}
	approvalID, cancelled, err := s.cfg.Waits.CancelWaitingExecution(ctx, execID)
	if err != nil || !cancelled || approvalID == "" || s.cfg.Approvals == nil {
		return cancelled, err
	}
	if err := s.cancelApproval(ctx, approvalID, "The workflow run was cancelled."); err != nil {
		// The run is cancelled; a decision on the request finds nothing to resume.
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.cancel_approval_failed",
			logging.ErrorAttr(err),
			slog.String("execution_id", execID),
			slog.String("approval_id", approvalID),
		)
	}
	return true, nil
}

// cancelApproval closes the request a run no longer waits for, in one
// transaction: the request is read under its row lock and closed only while
// it is still pending, so a decision made at the same moment is never
// overwritten.
func (s *Service) cancelApproval(ctx context.Context, approvalID, reason string) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		return s.cfg.Approvals.CancelApproval(txCtx, approvalID, reason)
	})
}
