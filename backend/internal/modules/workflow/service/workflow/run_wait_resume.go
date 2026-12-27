package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ResumeDueRuns resumes, every staleRunSweepInterval until ctx is done, the
// parked runs whose wait is over.
func (s *Service) ResumeDueRuns(ctx context.Context) {
	ticker := time.NewTicker(staleRunSweepInterval)
	defer ticker.Stop()
	for {
		s.resumeDueRuns(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// resumeDueRuns claims every parked run that is due and starts it again in
// the background. It returns how many runs it resumed. It never waits for a
// worker slot: a sweep that blocked on the semaphore while runs saturate it
// would hold up every other due run, so it reserves the slots that are free
// now, claims that many runs, and leaves the rest to the next tick.
func (s *Service) resumeDueRuns(ctx context.Context) int {
	if s.cfg.Waits == nil || s.runs.stopping.Load() {
		return 0
	}
	// The claim spans tenants, like the stale-run sweep.
	sysCtx := tenant.BypassContext(ctx)
	total := 0
	for ctx.Err() == nil {
		slots := s.reserveRunSlots(runWaitSweepBatch)
		if slots == 0 {
			logging.InfraEvent(ctx, slog.LevelInfo, "workflow.execution.resume_deferred",
				slog.String("reason", "every worker slot is busy; due runs wait for the next sweep"))
			break
		}
		waits, err := s.cfg.Waits.ClaimDueRunWaits(sysCtx, slots, time.Now().Add(-runWaitApprovalMaxAge))
		if err != nil {
			s.releaseRunSlots(slots)
			logging.InfraEvent(ctx, slog.LevelError, "workflow.execution.resume_claim_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "workflow.run.resumeDueRuns"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
			break
		}
		for _, wait := range waits {
			s.resumeClaimed(ctx, wait)
		}
		s.releaseRunSlots(slots - len(waits))
		total += len(waits)
		if len(waits) < slots {
			break
		}
	}
	return total
}

// reserveRunSlots takes up to n free worker slots without waiting and
// returns how many it took.
func (s *Service) reserveRunSlots(n int) int {
	taken := 0
	for taken < n {
		select {
		case s.cfg.AsyncSem <- struct{}{}:
			taken++
		default:
			return taken
		}
	}
	return taken
}

func (s *Service) releaseRunSlots(n int) {
	for i := 0; i < n; i++ {
		<-s.cfg.AsyncSem
	}
}

// resumeClaimed executes a claimed run (already moved back to executing) in
// the background, on the worker slot the caller reserved for it, which it
// releases when done. A run that cannot be rebuilt (its workflow was turned
// off or deleted meanwhile), whose approval request was cancelled, or that
// nobody decided in time, stops at its waiting step with the reason.
func (s *Service) resumeClaimed(ctx context.Context, wait wftypes.RunWait) {
	scope := tenant.Scope{TenantID: wait.TenantID, CompanyID: wait.CompanyID}
	scopeCtx := tenant.WithScope(ctx, scope)
	loadCtx, cancel := context.WithTimeout(scopeCtx, runWaitResumeTimeout)
	defer cancel()
	row, err := s.repo().GetReservedExecution(loadCtx, wait.ExecutionID)
	if err != nil {
		s.releaseRunSlots(1)
		logging.InfraEvent(ctx, slog.LevelError, "workflow.execution.resume_load_failed",
			logging.ErrorAttr(err), slog.String("execution_id", wait.ExecutionID))
		return
	}
	if message, abandoned := abandonedWait(wait); abandoned {
		s.stopParkedRun(scopeCtx, row, wait, message)
		s.releaseRunSlots(1)
		return
	}
	run, err := s.resumedRun(loadCtx, row, wait)
	if err != nil {
		s.stopParkedRun(scopeCtx, row, wait, err.Error())
		s.releaseRunSlots(1)
		return
	}
	safe.GoWG(run.base, s.cfg.AsyncWg, "erp.workflow.resume_claimed", func(context.Context) {
		defer s.releaseRunSlots(1)
		if _, err := s.execute(run); err != nil {
			logRunFailure(run, err, "workflow.run.resumeClaimed")
		}
	})
}

// abandonedWait reports whether a claimed approval wait ended without a
// decision, and why: its request was cancelled (AbandonApproval), or nobody
// decided it within runWaitApprovalMaxAge.
func abandonedWait(wait wftypes.RunWait) (message string, abandoned bool) {
	if wait.ApprovalID == "" {
		return "", false
	}
	if wait.Result == nil {
		return runWaitExpiredMessage, true
	}
	if text, ok := wait.Result[runWaitAbandonedKey].(string); ok {
		return text, true
	}
	return "", false
}

// stopParkedRun fails a claimed run at its waiting step with message, keeping
// what the steps before it did, and closes the request it waited for when
// nobody decided it (expiry). The failure is announced and raises
// workflow.run.failed like any other, so the owner hears about it as about
// any failed run.
func (s *Service) stopParkedRun(ctx context.Context, row *wftypes.WorkflowExecution, wait wftypes.RunWait, message string) {
	now := time.Now()
	result := &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: message, StartedAt: row.StartedAt, EndedAt: &now}
	for _, ne := range row.NodeExecutions {
		if ne.NodeID == wait.NodeID && ne.Status == wftypes.StatusWaiting {
			ne.Status, ne.Error, ne.ErrorCode, ne.EndedAt = wftypes.StatusError, message, wftypes.NodeErrFailed, &now
		}
		result.NodeExecutions = append(result.NodeExecutions, ne)
	}
	failed := &reservedRun{exec: row, base: queuedRunContext(ctx, row), queued: true}
	if _, err := s.finishRun(failed, nil, now, result, false); err != nil {
		logRunFailure(failed, err, "workflow.run.stopParkedRun")
	}
	if s.cfg.Approvals == nil || wait.ApprovalID == "" || wait.Result != nil {
		return
	}
	// Nobody decided: the request closes with the run, so the inbox stops
	// showing it and its requesters hear why.
	if err := s.cancelApproval(ctx, wait.ApprovalID, message); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.cancel_approval_failed",
			logging.ErrorAttr(err), slog.String("execution_id", row.ID), slog.String("approval_id", wait.ApprovalID))
	}
}

// resumedRun rebuilds a claimed run: the graph it started with, the trigger
// payload and parameters it started with, acting as the principal it acted
// as, continuing its own record.
func (s *Service) resumedRun(ctx context.Context, row *wftypes.WorkflowExecution, wait wftypes.RunWait) (*reservedRun, error) {
	if row.Input == nil {
		row.Input = &wftypes.RunInput{}
	}
	base := queuedRunContext(ctx, row)
	if origin := row.Input.EventOrigin; origin != nil {
		base = events.WithWorkflowOrigin(base, events.WorkflowOrigin{WorkflowID: origin.WorkflowID, Depth: origin.Depth})
	}
	wf, err := s.repo().GetWorkflow(base, row.WorkflowID)
	if err != nil {
		return nil, err
	}
	if !wf.Enabled && row.Mode != wftypes.ExecutionModeTest {
		return nil, errors.New("the workflow was turned off while this run waited")
	}
	if row.Definition != nil {
		wf.Nodes, wf.Edges = row.Definition.Nodes, row.Definition.Edges
	}
	if row.Input.ActingAs != "" {
		base = actAsBefore(base, row.Input.ActingAs)
	} else {
		// A queued event run records its principal on the run, not in its
		// input: it acts as the ERP decides again (the workflow owner).
		if base, _, err = actAs(base, wf); err != nil {
			return nil, err
		}
	}

	var env nodes.Env
	if row.Input.Queued() {
		trigger, _, err := decodeERPEventTrigger(row)
		if err != nil {
			return nil, err
		}
		env = s.cfg.EnvForContext(base)
		env.ERPTrigger = &trigger
		env.Parameters = mergeParameters(env.Parameters, map[string]any{idempotencyParam: row.DeduplicationKey})
	} else if env, err = s.replayEnv(base, row); err != nil {
		return nil, err
	}

	resume, err := continuation(row, wait, time.Now())
	if err != nil {
		return nil, err
	}
	if resume.Outputs, err = s.openMaskedOutputs(wait); err != nil {
		return nil, err
	}
	exposeRunInput(row)
	return &reservedRun{wf: wf, exec: row, env: env, base: base, queued: true, resume: resume}, nil
}

// actAsBefore gives a resumed run the principal its first part acted as
// (RunInput.ActingAs): the same user (the owner or whoever started it, with
// that user's own access) or the same role.
func actAsBefore(ctx context.Context, actingAs string) context.Context {
	kind, id, _ := strings.Cut(actingAs, ":")
	switch kind {
	case "user", "owner":
		return nodes.WithActingUser(ctx, id)
	case "role":
		scope := tenant.FromContext(ctx)
		scope.Role = id
		return tenant.WithScope(ctx, scope)
	default:
		return ctx
	}
}

// continuation carries a parked run's own record into its resumption: the
// steps it completed keep their results, and the waiting step completes now
// with what the wait produced.
func continuation(row *wftypes.WorkflowExecution, wait wftypes.RunWait, now time.Time) (*wfexec.Resume, error) {
	resume := &wfexec.Resume{ExecutionID: row.ID, Nodes: make(map[string]wftypes.NodeExecution, len(row.NodeExecutions))}
	waited := false
	for _, ne := range row.NodeExecutions {
		switch {
		case ne.NodeID == wait.NodeID && ne.Status == wftypes.StatusWaiting:
			ne.Status = wftypes.StatusCompleted
			ne.Outputs = waitOutputs(wait, now)
			ne.Items = nil
			ne.EndedAt = &now
			if ne.StartedAt != nil {
				ne.DurationMs = now.Sub(*ne.StartedAt).Milliseconds()
			}
			resume.Nodes[ne.NodeID] = ne
			waited = true
		case ne.Status == wftypes.StatusCompleted,
			ne.Status == wftypes.StatusSkipped && ne.SkipReason != wftypes.SkipRunWaiting:
			resume.Nodes[ne.NodeID] = ne
		}
	}
	if !waited {
		return nil, fmt.Errorf("the run no longer waits at step %q", wait.NodeID)
	}
	return resume, nil
}

// waitOutputs is what the waiting step continues with: the decision of its
// approval request, or how long it waited.
func waitOutputs(wait wftypes.RunWait, now time.Time) map[string]any {
	if wait.Result != nil {
		out := maps.Clone(wait.Result)
		if wait.ApprovalID != "" {
			out["approvalId"] = wait.ApprovalID
		}
		return out
	}
	return map[string]any{"elapsedMs": now.Sub(wait.ParkedAt).Milliseconds()}
}
