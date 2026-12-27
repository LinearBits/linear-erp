package workflowsvc

import (
	"context"
	"net/http"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CodeNeedsApproval is the error code of a workflow that nobody but its author
// has seen and that is to be turned on where changes wait for approval.
const CodeNeedsApproval apperr.Code = "workflow_needs_approval"

var (
	errNeverPublished = apperr.Domain(CodeNeedsApproval,
		"Changes need a second person's approval here. Publish this workflow first. You can turn it on once it is approved.",
		http.StatusUnprocessableEntity)
	errStillWaits = apperr.Domain(CodeNeedsApproval,
		"This workflow waits for approval. You can turn it on once it is approved.",
		http.StatusUnprocessableEntity)
)

// runsUnapproved reports whether wf, while it is on, runs its draft although
// changes wait for a second person: no version of it was ever published.
func (s *Service) runsUnapproved(ctx context.Context, wf *wftypes.Workflow) bool {
	return wf.PublishedRevisionID == "" && s.revs() != nil && isAutomationKind(wf.Kind) &&
		s.cfg.NeedsApproval != nil && s.cfg.NeedsApproval(ctx)
}

// mayTurnOn refuses to turn on a workflow that would run what nobody approved.
func (s *Service) mayTurnOn(ctx context.Context, wf *wftypes.Workflow) error {
	if !wf.Enabled || !s.runsUnapproved(ctx, wf) {
		return nil
	}
	waits, err := s.revs().PendingRevisionID(ctx, coderevision.ResourceWorkflow, wf.ID)
	if err != nil {
		return err
	}
	if waits != "" {
		return errStillWaits
	}
	return errNeverPublished
}

// keepRunning is write for a workflow that was on before changes needed
// approval. What it runs today becomes its published version, so that the save
// changes the draft only.
func (s *Service) keepRunning(running *wftypes.Workflow, write func(context.Context, *wftypes.Workflow) error) func(context.Context, *wftypes.Workflow) error {
	return func(ctx context.Context, wf *wftypes.Workflow) error {
		if err := write(ctx, wf); err != nil {
			return err
		}
		if _, _, err := s.revs().RecordApplied(ctx, coderevision.ResourceWorkflow, running.ID, RevisionContent(running), "What ran before changes needed approval"); err != nil {
			return err
		}
		live, _, err := s.revs().PublishedRef(ctx, coderevision.ResourceWorkflow, running.ID)
		if err != nil {
			return err
		}
		if err := s.repo().SetFirstPublished(ctx, running.ID, live.ID); err != nil {
			return err
		}
		wf.PublishedRevisionID = live.ID
		return nil
	}
}
