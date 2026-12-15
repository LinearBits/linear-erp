package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ExecuteTrigger runs a workflow for a trigger (a cron tick or a signed
// webhook call) carried in env and returns the finished record, so an HTTP
// trigger can answer with the run's id and status. With
// env.Parameters["_idempotency_key"] a redelivery of the same trigger returns
// the run that already holds the key instead of running again. Only a run
// that executed here carries what its nodes produced (Results); the run a
// redelivery is answered with was read back and has its record alone, in
// which secrets are masked. env.TestRun makes it a test run, which may execute
// a disabled workflow. ERP events do not come this way: the event listener
// delivers them through QueueERPTrigger.
func (s *Service) ExecuteTrigger(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return s.startAndWait(ctx, runRequest{workflowID: workflowID, env: suppliedEnv(env), fromTrigger: true})
}

// ExecuteTriggerAsync is ExecuteTrigger without the wait: it returns the
// submitted record and the graph runs in the background.
func (s *Service) ExecuteTriggerAsync(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return s.startAsync(ctx, runRequest{workflowID: workflowID, env: suppliedEnv(env), fromTrigger: true})
}

// suppliedEnv is the env of a trigger run: the entry point already built it.
func suppliedEnv(env nodes.Env) func(context.Context) (nodes.Env, error) {
	return func(context.Context) (nodes.Env, error) { return env, nil }
}

// BaseEnv returns the service's default executor env, used by trigger handlers
// to build a per-request env that inherits AI/Email/Secrets/HTTP.
func (s *Service) BaseEnv() nodes.Env {
	if s.exec() == nil {
		return nodes.Env{}
	}
	return s.exec().BaseEnv()
}

// RecordSkippedScheduledRun stores the trace of a cron tick that did not start
// a run: a skipped execution of the workflow, in schedule mode, whose error
// says why (the previous scheduled run was still in progress). The runs page
// lists it like any other run, so a schedule that keeps missing its ticks is
// seen, not just logged.
func (s *Service) RecordSkippedScheduledRun(ctx context.Context, workflowID string, fireAt time.Time, reason string) error {
	wf, err := s.repo().GetWorkflow(ctx, workflowID)
	if err != nil {
		return err
	}
	return s.recordSkippedRun(ctx, wf, uuid.NewString(), wftypes.ExecutionModeSchedule, "", reason, &wftypes.RunInput{
		TriggerKind: wftypes.TriggerKindSchedule,
		Parameters:  map[string]any{"scheduledAt": fireAt.Format(time.RFC3339)},
	})
}

// recordSkippedRun writes a skipped execution row: a run that was due but was
// not started, with the reason in its error. Nothing ran, so there is no
// outcome to announce and no run event to raise; a row already holding the id
// (a redelivered trigger) is left alone.
func (s *Service) recordSkippedRun(ctx context.Context, wf *wftypes.Workflow, id, mode, deduplicationKey, reason string, input *wftypes.RunInput) error {
	scope := tenant.FromContext(ctx)
	now := time.Now()
	graph := wf.Graph()
	exec := &wftypes.WorkflowExecution{
		ID:               id,
		WorkflowID:       wf.ID,
		WorkflowName:     wf.Name,
		Status:           wftypes.StatusSkipped,
		Error:            reason,
		NodeExecutions:   []wftypes.NodeExecution{},
		Definition:       &graph,
		WorkflowVersion:  workflowVersion(wf),
		RuntimeVersion:   wfexec.RuntimeVersion,
		Mode:             mode,
		DeduplicationKey: deduplicationKey,
		Input:            input,
		TenantID:         scope.TenantID,
		CompanyID:        scope.CompanyID,
		StartedAt:        &now,
		EndedAt:          &now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	err := s.repo().CreateExecution(ctx, exec)
	if errors.Is(err, wftypes.ErrExecutionExists) {
		return nil
	}
	return err
}

// actAs decides whose permissions a run's ERP nodes use and returns the
// context carrying that principal together with its name for the run record:
//
//   - "user:<id>": a signed-in user started the run (manual, test, retry) and
//     it keeps that user's permissions.
//   - "role:<name>": the caller carries a role but no user (an internal job
//     running under a service role) and keeps that role.
//   - "owner:<id>": nobody signed in started the run (a schedule, an ERP
//     event, a signed webhook call, another module) and it acts as the
//     workflow owner, with the owner's own role and data scope. The owner is
//     who the run is auditable to; a webhook caller only proved it holds the
//     workflow's secret. A workflow without an owner cannot run on its own.
func actAs(ctx context.Context, wf *wftypes.Workflow) (context.Context, string, error) {
	scope := tenant.FromContext(ctx)
	if scope.Role != "" {
		if scope.UserID == "" {
			return ctx, "role:" + scope.Role, nil
		}
		return ctx, "user:" + scope.UserID, nil
	}
	if wf.CreatedBy == "" {
		return nil, "", apperr.Forbidden(fmt.Sprintf(
			"workflow %q cannot run on its own: it has no owner whose permissions it could use. Duplicate it so the copy runs with your permissions, then turn this one off.",
			wf.Name))
	}
	ctx = nodes.WithWorkflowName(ctx, wf.Name)
	return nodes.WithActingUser(ctx, wf.CreatedBy), "owner:" + wf.CreatedBy, nil
}
