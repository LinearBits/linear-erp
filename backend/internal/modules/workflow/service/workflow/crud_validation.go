package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ValidateWorkflowDefinition is the single save-time check of a workflow
// definition, shared by create, update, submit-for-approval and template save.
// Everything a user can get wrong is reported as a validation failure (422)
// that names the offending part, never as an internal error.
func (s *Service) ValidateWorkflowDefinition(ctx context.Context, wf *wftypes.Workflow) error {
	_, err := s.definitionWarnings(ctx, wf)
	return err
}

// definitionWarnings is ValidateWorkflowDefinition that also returns what
// validation found in a definition that can be saved: its warnings (a missing
// required input, a template that cannot compile, a step no trigger reaches).
func (s *Service) definitionWarnings(ctx context.Context, wf *wftypes.Workflow) ([]wftypes.GraphIssue, error) {
	if wf.Trigger == wftypes.TriggerScheduled {
		if err := validateScheduleExpression(wftypes.ScheduleExpression(wf.Nodes)); err != nil {
			return nil, invalidDefinition(err, wftypes.GraphIssue{
				Field: "scheduleExpression", Code: wftypes.IssueInvalidNodeSetting,
			})
		}
		if err := validateScheduleTimezone(wftypes.ScheduleTimezone(wf.Nodes)); err != nil {
			return nil, invalidDefinition(err, wftypes.GraphIssue{
				Field: "timezone", Code: wftypes.IssueInvalidNodeSetting,
			})
		}
	}
	// One pass over the graph: node types, settings, ports, plugin validators
	// and cycles, answered with every issue at once.
	return s.GraphWarnings(ctx, wf.Nodes, wf.Edges)
}

// StepsThatCannotWork returns what in a workflow fails its step in every run: a
// setting it needs that is empty, or a text that cannot be read. A draft may be
// saved with them, and a version with one may not go live.
func (s *Service) StepsThatCannotWork(ctx context.Context, wf *wftypes.Workflow) ([]wftypes.GraphIssue, error) {
	found, err := s.definitionWarnings(ctx, wf)
	if err != nil {
		return nil, err
	}
	var stuck []wftypes.GraphIssue
	for _, issue := range found {
		if issue.Code == wftypes.IssueMissingRequiredInput || issue.Code == wftypes.IssueInvalidExpression {
			issue.Severity = wftypes.IssueSeverityError
			stuck = append(stuck, issue)
		}
	}
	return stuck, nil
}

// invalidDefinition reports cause as a validation failure carrying one issue.
// A cause that is already a client error keeps its own status and details.
func invalidDefinition(cause error, issue wftypes.GraphIssue) error {
	var appErr *apperr.AppError
	if errors.As(cause, &appErr) && appErr.Status >= http.StatusBadRequest && appErr.Status < http.StatusInternalServerError {
		return cause
	}
	issue.Severity = wftypes.IssueSeverityError
	issue.Message = cause.Error()
	return ValidationFailed(issue.Message, []wftypes.GraphIssue{issue})
}

// ValidationFailedCode is the error code of a definition that cannot be saved.
const ValidationFailedCode apperr.Code = "validation_failed"

// ValidationFailed is the 422 answer for a definition that cannot be saved:
// {error:{code:"validation_failed", message, details:{issues:[...]}}}.
func ValidationFailed(message string, issues []wftypes.GraphIssue) error {
	return &apperr.AppError{
		Code:      ValidationFailedCode,
		ErrorCode: apperr.ErrCodeInvalidInput,
		Message:   message,
		Status:    http.StatusUnprocessableEntity,
		Details:   map[string]any{"issues": issues},
	}
}

// saveWithTriggers writes the workflow row and reconciles its trigger rows in
// one transaction, so a workflow is never stored with bindings that disagree
// with its graph or its enabled flag.
func (s *Service) saveWithTriggers(
	ctx context.Context,
	wf *wftypes.Workflow,
	write func(context.Context, *wftypes.Workflow) error,
) error {
	return s.inTx(ctx, func(txCtx context.Context) error {
		if err := write(txCtx, wf); err != nil {
			return err
		}
		// Once a workflow has an immutable published revision, draft edits must
		// not rewrite live trigger bindings until the draft is published.
		live, err := s.publishedOrDraftForTriggers(txCtx, wf)
		if err != nil {
			return err
		}
		return s.syncTriggers(txCtx, live)
	})
}

func (s *Service) syncTriggers(ctx context.Context, wf *wftypes.Workflow) error {
	if err := s.cfg.SyncTriggers(ctx, wf); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"workflow.crud.sync_triggers_failed",
			slog.String("workflow_id", wf.ID),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.service_workflow.syncTriggers"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return fmt.Errorf("sync triggers: %w", err)
	}
	return nil
}

// SyncWorkflowTriggers reconciles DB trigger rows for wf inside the caller's
// transaction (used when publishing a workflow revision).
func (s *Service) SyncWorkflowTriggers(ctx context.Context, wf *wftypes.Workflow) error {
	return s.syncTriggers(ctx, wf)
}

// inTx runs fn in the configured transaction; a service wired without one
// (unit tests over a stub repository) runs fn directly.
func (s *Service) inTx(ctx context.Context, fn func(context.Context) error) error {
	if s.cfg.RunInTx == nil {
		return fn(ctx)
	}
	return s.cfg.RunInTx(ctx, fn)
}

// VersionConflict is the 409 answer to a write based on a stale version. The
// details carry what the client needs to offer "reload" or "overwrite": the
// version to base the next write on and who made the change.
func VersionConflict(current *wftypes.Workflow) error {
	return apperr.Conflict("workflow was updated by another session").WithDetails(map[string]any{
		"version":   current.UpdatedAt,
		"updatedAt": current.UpdatedAt,
		"updatedBy": current.UpdatedBy,
	})
}

// describeVersionConflict turns the bare conflict of a versioned write that
// lost a race into VersionConflict by reading the row that won. Other errors
// pass through; a workflow deleted in the meantime reports not found.
func (s *Service) describeVersionConflict(ctx context.Context, id string, err error) error {
	if !apperr.IsConflict(err) {
		return err
	}
	current, getErr := s.repo().GetWorkflow(ctx, id)
	if getErr != nil {
		return getErr
	}
	return VersionConflict(current)
}

// SyncAllWorkflowsTriggers runs trigger syncing for all workflows in the system.
// This is typically called during server startup to rebuild trigger registries.
func (s *Service) SyncAllWorkflowsTriggers(ctx context.Context) error {
	sysCtx := tenant.BypassContext(ctx)
	const syncPageSize = 500
	var page int
	for {
		page++
		wfs, err := s.repo().ListAllWorkflowsForTriggerSync(sysCtx, page, syncPageSize)
		if err != nil {
			return fmt.Errorf("list workflows for trigger sync: %w", err)
		}
		for _, wf := range wfs {
			target, err := s.publishedOrDraftForTriggers(sysCtx, &wf)
			if err == nil {
				err = s.cfg.SyncTriggers(sysCtx, target)
			}
			if err != nil {
				logging.InfraEvent(
					ctx,
					slog.LevelError,
					"workflow.crud.startup_sync_triggers_failed",
					slog.String("workflow_id", wf.ID),
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "workflow.service_workflow.SyncAllWorkflowsTriggers"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				)
			}
		}
		if len(wfs) < syncPageSize {
			break
		}
	}
	return nil
}

// mayChange asks the host whether the caller may change an automation. A run
// nobody started (a schedule, an ERP event, a signed webhook call) acts as the
// workflow's owner, so whoever can rewrite the workflow's steps decides what
// is done in the owner's name: the edit permission alone must not be enough
// to change someone else's workflow. A logic rule's draft row belongs to its
// company and is changed under the logic permissions, which the host checks
// too; without a host rule it is refused.
func (s *Service) mayChange(ctx context.Context, wf *wftypes.Workflow) error {
	if wf == nil {
		return nil
	}
	if s.cfg.MayChange == nil {
		if isAutomationKind(wf.Kind) {
			return nil
		}
		return errLogicRuleChange
	}
	return s.cfg.MayChange(ctx, wf)
}

// MayChangeWorkflow reports whether the caller may change the workflow: nil,
// or the refusal a write of it would get.
func (s *Service) MayChangeWorkflow(ctx context.Context, wf *wftypes.Workflow) error {
	return s.mayChange(ctx, wf)
}

// Limits of a workflow's own text. The name is shown in lists, run history,
// notifications and approval requests; neither is a place for a document.
const (
	maxWorkflowNameRunes        = 200
	maxWorkflowDescriptionRunes = 2000
)

// validateWorkflowText bounds a workflow's name and description.
func validateWorkflowText(name, description string) error {
	if utf8.RuneCountInString(name) > maxWorkflowNameRunes {
		return apperr.Validation(fmt.Sprintf("the workflow name must be at most %d characters", maxWorkflowNameRunes))
	}
	if utf8.RuneCountInString(description) > maxWorkflowDescriptionRunes {
		return apperr.Validation(fmt.Sprintf("the workflow description must be at most %d characters", maxWorkflowDescriptionRunes))
	}
	return nil
}

// followGraphTrigger sets the trigger column from the graph's trigger node
// whatever the client sent: the scheduler, the trigger rows and the record
// pages all read the column, so it must say what the graph does. A graph
// without such a node keeps the trigger it has.
func followGraphTrigger(wf *wftypes.Workflow) {
	if trigger, ok := wftypes.GraphTrigger(wf.Nodes); ok {
		wf.Trigger = trigger
	}
}

// crudWorkflowStatus is the only status the create/update API may set.
// Published comes from the publish/revision path.
func crudWorkflowStatus(status string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return "draft", nil
	}
	switch s {
	case "draft", "archived":
		return s, nil
	default:
		return "", apperr.Validation("status must be draft or archived")
	}
}
