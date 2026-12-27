package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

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
	wf, err := s.repo.GetWorkflow(ctx, id)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, id, err)
	}
	if err := s.workflowSvc().MayChangeWorkflow(ctx, wf); err != nil {
		return nil, err
	}
	if err := s.workflowSvc().ValidateWorkflowDefinition(ctx, wf); err != nil {
		return nil, err
	}
	if depIssues := s.ValidateWorkflowDependencies(ctx, wf); len(depIssues) > 0 {
		msg := depIssues[0].Message
		if len(depIssues) > 1 {
			msg = fmt.Sprintf("%s (and %d more problems)", msg, len(depIssues)-1)
		}
		return nil, workflowsvc.ValidationFailed(msg, depIssues)
	}
	if summary == "" {
		summary = "Submit workflow for approval"
	}
	rev, err := s.revs.SubmitForApproval(ctx, coderevision.ResourceWorkflow, id, workflowsvc.RevisionContent(wf), summary)
	if err != nil {
		return nil, err
	}
	s.notifyWorkflowChange(ctx, id)
	return rev, nil
}

// PublishWorkflow validates the draft workflow (graph + live module, rule,
// decision table, and edge function dependencies) and publishes an immutable
// revision snapshot. With the approval gate enabled the revision waits for a
// second reviewer while live runs continue executing the previous snapshot;
// without it the snapshot goes live immediately and notifies peer replicas.
func (s *Service) PublishWorkflow(ctx context.Context, id, summary string) (*WorkflowPublishResult, error) {
	rev, err := s.SubmitWorkflowForApproval(ctx, id, summary)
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
	var published *coderevision.Revision
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		var pErr error
		published, pErr = s.revs.PublishOwn(txCtx, rev.ID)
		if pErr != nil {
			return pErr
		}
		wf, wErr := s.repo.GetWorkflow(txCtx, id)
		if wErr != nil {
			return wErr
		}
		wf.PublishedRevisionID = published.ID
		live, lErr := s.workflowSvc().LoadPublishedWorkflow(txCtx, wf)
		if lErr != nil {
			return lErr
		}
		return s.workflowSvc().SyncWorkflowTriggers(txCtx, live)
	}); err != nil {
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
		return nil, err
	}
	wf, err := s.GetWorkflow(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read workflow %q after publish: %w", id, err)
	}
	live, err := s.workflowSvc().LoadPublishedWorkflow(ctx, wf)
	if err == nil && live != nil {
		s.notifyScheduleChange(live)
	} else {
		s.notifyScheduleChange(wf)
	}
	s.notifyWorkflowChange(ctx, id)
	return &WorkflowPublishResult{Workflow: wf, Revision: published}, nil
}

// ApproveWorkflowRevision approves a pending workflow revision and applies it.
// Both steps run in one transaction: a snapshot that no longer validates (or
// any other failure to apply it) leaves the revision pending and the workflow
// untouched, never a revision marked published that is not what runs.
func (s *Service) ApproveWorkflowRevision(ctx context.Context, workflowID, revisionID string) (*wftypes.Workflow, error) {
	rev, err := s.revs.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.ResourceType != coderevision.ResourceWorkflow || rev.ResourceID != workflowID {
		return nil, errNotFound
	}
	wf, err := publishAndApply(ctx, s.runInTx,
		func(txCtx context.Context) (*coderevision.Revision, error) { return s.revs.Approve(txCtx, revisionID) },
		func(txCtx context.Context, content json.RawMessage) (*wftypes.Workflow, error) {
			return s.storeWorkflowRevisionPayload(txCtx, workflowID, content)
		},
		s.notifyScheduleChange,
	)
	if err != nil {
		return nil, err
	}
	s.notifyWorkflowChange(ctx, workflowID)
	return wf, nil
}

// publishAndApply marks a revision published and writes its content to the
// workflow inside one transaction, so neither can take effect without the
// other. committed runs once that transaction has committed and never
// otherwise: it is where state outside the database (the scheduler, the event
// listener) learns of the applied workflow, so a rollback leaves nothing to
// undo there.
func publishAndApply(
	ctx context.Context,
	inTx func(context.Context, func(context.Context) error) error,
	publish func(context.Context) (*coderevision.Revision, error),
	apply func(context.Context, json.RawMessage) (*wftypes.Workflow, error),
	committed func(*wftypes.Workflow),
) (*wftypes.Workflow, error) {
	var wf *wftypes.Workflow
	err := inTx(ctx, func(txCtx context.Context) error {
		published, err := publish(txCtx)
		if err != nil {
			return err
		}
		wf, err = apply(txCtx, published.Content)
		return err
	})
	if err != nil {
		return nil, err
	}
	committed(wf)
	return wf, nil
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

// storeWorkflowRevisionPayload writes a revision's content to the workflow and
// its trigger rows. It does not notify the scheduler: it runs inside the
// approval's transaction, which may still roll back.
func (s *Service) storeWorkflowRevisionPayload(ctx context.Context, workflowID string, raw json.RawMessage) (*wftypes.Workflow, error) {
	var payload struct {
		Name        string         `json:"name"`
		Description *string        `json:"description"`
		Trigger     string         `json:"trigger"`
		Runtime     string         `json:"runtime"`
		Nodes       []wftypes.Node `json:"nodes"`
		Edges       []wftypes.Edge `json:"edges"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("unmarshal workflow revision: %w", err)
	}
	req := wftypes.UpdateWorkflowRequest{
		Name:        payload.Name,
		Description: payload.Description,
		Trigger:     payload.Trigger,
		Runtime:     payload.Runtime,
		Nodes:       payload.Nodes,
		Edges:       payload.Edges,
	}
	wf, err := s.workflowSvc().StoreWorkflowUpdate(ctx, workflowID, req)
	return wf, s.rejectDecisionTableMutation(ctx, workflowID, err)
}
