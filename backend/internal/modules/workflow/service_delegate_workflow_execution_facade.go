package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// QueueERPTrigger queues the run of one event for one workflow, unless the
// workflow's owner may not view the record the event is about: the run would
// hand the owner (and everyone who reads the workflow's runs) a record the ERP
// does not show them. Such an event leaves a skipped run that says so, and
// that run stores the event without its record. An owner who may view the
// record but holds no pay permission receives the event without pay figures.
func (s *Service) QueueERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, origin events.WorkflowOrigin, deduplicationKey string) error {
	trigger, reason := s.eventForOwner(ctx, workflowID, trigger)
	if reason != "" {
		return s.workflowSvc().RecordSkippedERPTrigger(ctx, workflowID, withoutEventRecord(trigger), deduplicationKey, reason)
	}
	return s.workflowSvc().QueueERPTrigger(ctx, workflowID, trigger, origin, deduplicationKey)
}

// RecordSkippedERPTrigger implements workflowtriggers.EventTriggerService.
func (s *Service) RecordSkippedERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, deduplicationKey, reason string) error {
	return s.workflowSvc().RecordSkippedERPTrigger(ctx, workflowID, trigger, deduplicationKey, reason)
}

func (s *Service) ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	page, err := s.workflowSvc().ListExecutions(ctx, filter)
	if err == nil {
		nameRunsForReader(ctx, page.Executions)
	}
	return page, err
}

// GetExecution reads one run for the caller of ctx: step data the caller's own
// permissions do not cover is withheld (run_reader_view.go).
func (s *Service) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	run, err := s.workflowSvc().GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	showRunToReader(ctx, run)
	return run, nil
}

func (s *Service) RetryExecution(ctx context.Context, originalExecID string, req wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	return s.workflowSvc().RetryExecution(ctx, originalExecID, req)
}

func (s *Service) ExecuteTestAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	exec, err := s.workflowSvc().ExecuteTestAsync(ctx, workflowID, params)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return exec, nil
}

func (s *Service) ExecuteAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	exec, err := s.workflowSvc().ExecuteAsync(ctx, workflowID, params)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return exec, nil
}

func (s *Service) ExecuteTrigger(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	exec, err := s.workflowSvc().ExecuteTrigger(ctx, workflowID, env)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return exec, nil
}

func (s *Service) ExecuteTriggerAsync(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	exec, err := s.workflowSvc().ExecuteTriggerAsync(ctx, workflowID, env)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return exec, nil
}

func (s *Service) ResolveWorkflowCompanyID(ctx context.Context, workflowID string) (string, error) {
	return s.workflowSvc().ResolveWorkflowCompanyID(ctx, workflowID)
}
