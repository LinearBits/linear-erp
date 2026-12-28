package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// workflowRuns is what the execute capability needs from the workflow service.
type workflowRuns interface {
	ResolveWorkflowsByTrigger(ctx context.Context, triggerKey string) ([]string, error)
	ResolveVisibleWorkflowsByTrigger(ctx context.Context, triggerKey string) ([]string, error)
	ExecuteAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error)
	GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error)
}

// WorkflowExecuteAdapter serves the workflow execute capability other modules
// start workflows through.
type WorkflowExecuteAdapter struct {
	runs workflowRuns
}

func NewWorkflowExecutePort(svc *Service) plugincaps.WorkflowExecutePort {
	return &WorkflowExecuteAdapter{runs: svc}
}

// ExecuteByTrigger starts one workflow by id, or every enabled workflow bound
// to a trigger key. req.DedupeKey makes the start idempotent: a second request
// with the same key starts nothing and answers with the run that holds it.
// req.RequestedByUser limits a trigger key to the workflows the caller may see.
// A caller must start runs after its own transaction has committed, since a
// run reads what the caller wrote on a connection of its own.
func (a *WorkflowExecuteAdapter) ExecuteByTrigger(ctx context.Context, req plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	ctx = scopeContextFromRequest(ctx, req.TenantID, req.CompanyID)
	dedupeKey := strings.TrimSpace(req.DedupeKey)

	triggerKey := normalizeTriggerKey(req.WorkflowID, req.Trigger)
	if isTriggerKeyRequest(req.WorkflowID, req.Trigger) && triggerKey != "" {
		return a.executeByTriggerKey(ctx, triggerKey, req, dedupeKey), nil
	}

	execID, err := a.start(ctx, strings.TrimSpace(req.WorkflowID), req.PayloadData, dedupeKey)
	if err != nil {
		//nolint:nilerr // lookup port reports failure in Errors slice
		return plugincaps.WorkflowExecutionResult{Queued: false, Errors: []string{err.Error()}}, nil
	}
	return plugincaps.WorkflowExecutionResult{ExecutionID: execID, Queued: true}, nil
}

func (a *WorkflowExecuteAdapter) executeByTriggerKey(ctx context.Context, triggerKey string, req plugincaps.WorkflowExecutionRequest, dedupeKey string) plugincaps.WorkflowExecutionResult {
	startCtx, workflowIDs, err := a.boundWorkflows(ctx, triggerKey, req.RequestedByUser)
	if err != nil {
		return plugincaps.WorkflowExecutionResult{Queued: false, Errors: []string{err.Error()}}
	}
	if len(workflowIDs) == 0 {
		return plugincaps.WorkflowExecutionResult{
			Queued: false,
			Errors: []string{fmt.Sprintf("no enabled workflows matched trigger %q", triggerKey)},
		}
	}

	var lastExecID string
	var execErrors []string
	for _, workflowID := range workflowIDs {
		// One request fans out to several workflows: each holds the key under
		// its own id, or the second would collide with the first.
		key := dedupeKey
		if key != "" {
			key += ":" + workflowID
		}
		execID, err := a.start(startCtx, workflowID, req.PayloadData, key)
		if err != nil {
			execErrors = append(execErrors, fmt.Sprintf("%s: %s", workflowID, err.Error()))
			continue
		}
		lastExecID = execID
	}

	if lastExecID == "" {
		return plugincaps.WorkflowExecutionResult{Queued: false, Errors: execErrors}
	}
	return plugincaps.WorkflowExecutionResult{ExecutionID: lastExecID, Queued: true, Errors: execErrors}
}

// boundWorkflows returns the workflows a trigger-key request reaches and the
// context that starts them, so a workflow that was resolved is never "not
// found" when it is started. A module's trigger reaches every workflow bound
// to it, whoever caused it: the caller's "private" visibility (a cashier
// closing a POS session) hides nothing. A user who names a trigger key reaches
// the workflows that user may see, as a start by workflow id does.
func (a *WorkflowExecuteAdapter) boundWorkflows(ctx context.Context, triggerKey string, byUser bool) (context.Context, []string, error) {
	if byUser {
		workflows, err := a.runs.ResolveVisibleWorkflowsByTrigger(ctx, triggerKey)
		return ctx, workflows, err
	}
	workflows, err := a.runs.ResolveWorkflowsByTrigger(ctx, triggerKey)
	return workflowrepo.WithAutomationRead(ctx), workflows, err
}

// start begins a run of one workflow and returns its execution id. With an
// idempotency key that is already held, the run holding it is the answer: the
// request was already served.
func (a *WorkflowExecuteAdapter) start(ctx context.Context, workflowID string, payload map[string]any, idempotencyKey string) (string, error) {
	params := payload
	if idempotencyKey != "" {
		params = maps.Clone(payload)
		if params == nil {
			params = map[string]any{}
		}
		params[wftypes.IdempotencyParam] = idempotencyKey
	}
	exec, err := a.runs.ExecuteAsync(ctx, workflowID, params)
	if err == nil {
		return exec.ID, nil
	}
	if holder := executionHoldingKey(err); idempotencyKey != "" && holder != "" {
		return holder, nil
	}
	return "", err
}

// executionHoldingKey returns the id of the execution a duplicate-key conflict
// names, or "" when err is anything else.
func executionHoldingKey(err error) string {
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || !apperr.IsConflict(err) {
		return ""
	}
	details, _ := appErr.Details.(map[string]any)
	holder, _ := details["executionId"].(string)
	return holder
}

func (a *WorkflowExecuteAdapter) GetExecutionStatus(ctx context.Context, executionID string) (map[string]any, error) {
	exec, err := a.runs.GetExecution(ctx, executionID)
	if err != nil {
		return nil, namedNotFound(err, "execution")
	}
	return map[string]any{
		"status": exec.Status,
	}, nil
}
