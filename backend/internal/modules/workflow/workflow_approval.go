package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// WorkflowPublishResult is the outcome of PublishWorkflow: the workflow with
// updated publication metadata plus the revision created or published.
type WorkflowPublishResult struct {
	Workflow *wftypes.Workflow      `json:"workflow"`
	Revision *coderevision.Revision `json:"revision,omitempty"`
}

// SubmitWorkflowForApproval snapshots the current draft workflow for approval
// after enforcing both structural graph checks and live dependency guardrails
// (enabled modules, published rules/tables/edge functions, valid entities & verbs).
func (s *Service) SubmitWorkflowForApproval(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	return s.submitWorkflow(ctx, id, summary, nil)
}

// submitWorkflow sends the stored draft. version is the one the caller looked
// at: another draft than that is a conflict. Nil sends whatever is stored.
func (s *Service) submitWorkflow(ctx context.Context, id, summary string, version *time.Time) (*coderevision.Revision, error) {
	wf, err := s.repo.GetWorkflow(ctx, id)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, id, err)
	}
	if err := s.workflowSvc().MayChangeWorkflow(ctx, wf); err != nil {
		return nil, err
	}
	if version != nil && !wf.UpdatedAt.Equal(*version) {
		return nil, workflowsvc.VersionConflict(wf)
	}
	if err := s.mayRun(ctx, wf); err != nil {
		return nil, err
	}
	rev, err := s.revs.SubmitForApproval(ctx, coderevision.ResourceWorkflow, id, workflowsvc.RevisionContent(wf), summary)
	if err != nil {
		return nil, err
	}
	s.notifyWorkflowChange(ctx, id)
	return rev, nil
}

// mayRun refuses a workflow with a step that cannot work: a mistake in its
// graph, a setting that is still empty, or something it needs that is missing
// now (an app that is off, a table that is gone).
func (s *Service) mayRun(ctx context.Context, wf *wftypes.Workflow) error {
	stuck, err := s.workflowSvc().StepsThatCannotWork(ctx, wf)
	if err != nil {
		return err
	}
	stuck = append(stuck, s.ValidateWorkflowDependencies(ctx, wf)...)
	if len(stuck) == 0 {
		return nil
	}
	msg := stuck[0].Message
	if len(stuck) > 1 {
		msg = fmt.Sprintf("%s (and %d more problems)", msg, len(stuck)-1)
	}
	return workflowsvc.ValidationFailed(msg, stuck)
}

// PublishWorkflow validates the draft workflow (graph + live module, rule,
// decision table, and edge function dependencies) and publishes an immutable
// revision snapshot. With the approval gate enabled the revision waits for a
// second reviewer while live runs continue executing the previous snapshot;
// without it the snapshot goes live immediately and notifies peer replicas.
// version is the draft the caller looked at, nil for whatever is stored.
func (s *Service) PublishWorkflow(ctx context.Context, id, summary string, version *time.Time) (*WorkflowPublishResult, error) {
	rev, err := s.submitWorkflow(ctx, id, summary, version)
	if err != nil {
		return nil, err
	}
	if s.logicApprovalGateEnabled(ctx) {
		wf, getErr := s.GetWorkflow(ctx, id)
		if getErr != nil {
			return nil, fmt.Errorf("read workflow %q after submitting revision %d: %w", id, rev.RevisionNumber, getErr)
		}
		return &WorkflowPublishResult{Workflow: wf, Revision: rev}, nil
	}
	return s.publishOwnWorkflow(ctx, id, rev)
}

// publishOwnWorkflow makes a revision live for the person who submitted it,
// where the approval gate is off. One that cannot go live is withdrawn: left
// waiting it would block every later publish, since nobody approves without
// the gate.
func (s *Service) publishOwnWorkflow(ctx context.Context, id string, rev *coderevision.Revision) (*WorkflowPublishResult, error) {
	wf, published, err := s.goLive(ctx, id, func(txCtx context.Context) (*coderevision.Revision, error) {
		return s.revs.PublishOwn(txCtx, rev.ID)
	})
	if err != nil && published == nil {
		reason := "publish failed"
		if apperr.IsClientStatus(err) {
			if msg := apperr.ClientMessage(err); msg != "" {
				reason += ": " + msg
			}
		}
		if _, wErr := s.revs.Withdraw(context.WithoutCancel(ctx), rev.ID, reason); wErr != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "workflow.publish_withdraw_failed",
				logging.ErrorAttr(wErr),
				slog.String("workflow_id", id),
				slog.String("revision_id", rev.ID),
			)
		}
	}
	if err != nil {
		return nil, err
	}
	return &WorkflowPublishResult{Workflow: wf, Revision: published}, nil
}

// goLive makes a version of a workflow the one that runs, and answers with the
// workflow as it is stored: its draft stays, since its author may have gone on
// with it. A version that cannot run any more is refused and nothing changes:
// the revision is nil then.
func (s *Service) goLive(ctx context.Context, id string, publish func(context.Context) (*coderevision.Revision, error)) (*wftypes.Workflow, *coderevision.Revision, error) {
	var published *coderevision.Revision
	_, err := publishAndApply(ctx, s.runInTx, publish,
		func(txCtx context.Context, rev *coderevision.Revision) (*wftypes.Workflow, error) {
			published = rev
			wf, err := s.repo.GetWorkflow(txCtx, id)
			if err != nil {
				return nil, err
			}
			wf.PublishedRevisionID = rev.ID
			live, err := s.workflowSvc().LoadPublishedWorkflow(txCtx, wf)
			if err != nil {
				return nil, err
			}
			if err := s.mayRun(txCtx, live); err != nil {
				return nil, err
			}
			return live, s.workflowSvc().SyncWorkflowTriggers(txCtx, live)
		},
		s.notifyScheduleChange,
	)
	if err != nil {
		return nil, nil, err
	}
	s.notifyWorkflowChange(ctx, id)
	wf, err := s.GetWorkflow(ctx, id)
	if err != nil {
		return nil, published, fmt.Errorf("read workflow %q after publish: %w", id, err)
	}
	return wf, published, nil
}

// ApproveWorkflowRevision makes a version that waits the one that runs.
func (s *Service) ApproveWorkflowRevision(ctx context.Context, workflowID, revisionID string) (*wftypes.Workflow, error) {
	wf, err := s.workflowSvc().GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	if err := s.workflowSvc().MayChangeWorkflow(ctx, wf); err != nil {
		return nil, err
	}
	rev, err := s.revs.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != workflowID {
		return nil, errNotFound
	}
	wf, _, err = s.goLive(ctx, workflowID, func(txCtx context.Context) (*coderevision.Revision, error) {
		return s.revs.Approve(txCtx, revisionID)
	})
	return wf, err
}

// publishAndApply marks a revision published and applies it inside one
// transaction, so neither can take effect without the other. committed runs once that transaction has committed and never
// otherwise: it is where state outside the database (the scheduler, the event
// listener) learns of the applied workflow, so a rollback leaves nothing to
// undo there.
func publishAndApply(
	ctx context.Context,
	inTx func(context.Context, func(context.Context) error) error,
	publish func(context.Context) (*coderevision.Revision, error),
	apply func(context.Context, *coderevision.Revision) (*wftypes.Workflow, error),
	committed func(*wftypes.Workflow),
) (*wftypes.Workflow, error) {
	var wf *wftypes.Workflow
	err := inTx(ctx, func(txCtx context.Context) error {
		published, err := publish(txCtx)
		if err != nil {
			return err
		}
		wf, err = apply(txCtx, published)
		return err
	})
	if err != nil {
		return nil, err
	}
	committed(wf)
	return wf, nil
}

// ListPendingWorkflowRevisions returns the changes of workflows that wait for
// approval. A revision carries the workflow's graph, so one the caller cannot
// open is left out.
func (s *Service) ListPendingWorkflowRevisions(ctx context.Context) ([]coderevision.Revision, error) {
	pending, err := s.revs.ListPending(ctx, coderevision.ResourceWorkflow, 0)
	if err != nil {
		return nil, err
	}
	open := pending[:0]
	for _, rev := range pending {
		if _, err := s.workflowSvc().GetWorkflow(ctx, rev.ResourceID); apperr.IsNotFound(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		open = append(open, rev)
	}
	return s.nameRevisions(ctx, open), nil
}

// RejectWorkflowRevision rejects a pending workflow revision. A revision carries
// the workflow's graph, so the caller must be able to open the workflow.
func (s *Service) RejectWorkflowRevision(ctx context.Context, workflowID, revisionID, reason string) (*coderevision.Revision, error) {
	wf, err := s.workflowSvc().GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	if err := s.workflowSvc().MayChangeWorkflow(ctx, wf); err != nil {
		return nil, err
	}
	rev, err := s.revs.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != workflowID {
		return nil, errNotFound
	}
	rejected, err := s.revs.Reject(ctx, revisionID, reason)
	if err != nil {
		return nil, err
	}
	s.notifyWorkflowChange(ctx, workflowID)
	return rejected, nil
}

// RequestWorkflowLiveRestore makes a historical revision of a workflow the live
// one again. With the approval gate on it waits for a reviewer, as a publish
// does; without it, it goes live at once.
func (s *Service) RequestWorkflowLiveRestore(ctx context.Context, workflowID, revisionID, summary string) (*coderevision.Revision, error) {
	wf, err := s.workflowSvc().GetWorkflow(ctx, workflowID)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	if err := s.workflowSvc().MayChangeWorkflow(ctx, wf); err != nil {
		return nil, err
	}
	rev, err := s.revs.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != workflowID {
		return nil, errNotFound
	}
	restore, err := s.revs.RequestLiveRestore(ctx, revisionID, summary)
	if err != nil {
		return nil, err
	}
	if s.logicApprovalGateEnabled(ctx) {
		s.notifyWorkflowChange(ctx, workflowID)
		return restore, nil
	}
	res, err := s.publishOwnWorkflow(ctx, workflowID, restore)
	if err != nil {
		return nil, err
	}
	return res.Revision, nil
}
