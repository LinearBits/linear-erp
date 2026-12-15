package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// SubmitWorkflowForApproval snapshots the current draft workflow for approval.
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
	if summary == "" {
		summary = "Submit workflow for approval"
	}
	return s.revs.SubmitForApproval(ctx, coderevision.ResourceWorkflow, id, workflowsvc.RevisionContent(wf), summary)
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
	return publishAndApply(ctx, s.runInTx,
		func(txCtx context.Context) (*coderevision.Revision, error) { return s.revs.Approve(txCtx, revisionID) },
		func(txCtx context.Context, content json.RawMessage) (*wftypes.Workflow, error) {
			return s.storeWorkflowRevisionPayload(txCtx, workflowID, content)
		},
		s.notifyScheduleChange,
	)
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
	return s.revs.Reject(ctx, revisionID, reason)
}

// RequestWorkflowLiveRestore submits approval to restore a historical workflow revision live.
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
	return s.revs.RequestLiveRestore(ctx, revisionID, summary)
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
