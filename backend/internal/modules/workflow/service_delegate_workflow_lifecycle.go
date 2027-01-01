package workflow

import (
	"context"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) repoPool() db.Pool {
	if s.repo == nil {
		return nil
	}
	return s.repo.pool
}

func (s *Service) notifyWorkflowChange(ctx context.Context, id string) {
	scope := tenant.FromContext(ctx)
	changenotify.Publish(ctx, s.repoPool(), changenotify.Event{
		Kind:      changenotify.KindWorkflow,
		TenantID:  scope.TenantID,
		CompanyID: scope.CompanyID,
		ID:        id,
	})
}

func (s *Service) notifyScheduleChange(wf *wftypes.Workflow) {
	s.workflowSvc().NotifyScheduleChange(wf)
}

func (s *Service) CountWorkflows(ctx context.Context) (int, error) {
	return s.workflowSvc().CountWorkflows(ctx)
}

func (s *Service) ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	return s.workflowSvc().ListWorkflows(ctx, page, size)
}

func (s *Service) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	wf, err := s.workflowSvc().GetWorkflow(ctx, id)
	if err == nil {
		return wf, nil
	}
	if !apperr.IsNotFound(err) {
		return nil, err
	}
	dt, dtErr := s.GetDecisionTable(ctx, id)
	if dtErr != nil || dt == nil {
		return nil, err
	}
	return WorkflowFromDecisionTable(*dt), nil
}

func (s *Service) CreateWorkflow(ctx context.Context, req wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error) {
	wf, err := s.workflowSvc().CreateWorkflow(ctx, req)
	if err == nil && wf != nil {
		s.notifyWorkflowChange(ctx, wf.ID)
	}
	return wf, err
}

func (s *Service) UpdateWorkflow(ctx context.Context, id string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	wf, err := s.workflowSvc().UpdateWorkflow(ctx, id, req)
	err = s.rejectDecisionTableMutation(ctx, id, err)
	if err == nil && wf != nil {
		s.notifyWorkflowChange(ctx, id)
	}
	return wf, err
}

func (s *Service) SyncAllWorkflowsTriggers(ctx context.Context) error {
	return s.workflowSvc().SyncAllWorkflowsTriggers(ctx)
}

func (s *Service) SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	updatedAt, err := s.workflowSvc().SetEnabled(ctx, id, enabled, expected)
	err = s.rejectDecisionTableMutation(ctx, id, err)
	if err == nil {
		s.notifyWorkflowChange(ctx, id)
	}
	return updatedAt, err
}

func (s *Service) DeleteWorkflow(ctx context.Context, id string) error {
	err := s.rejectDecisionTableMutation(ctx, id, s.workflowSvc().DeleteWorkflow(ctx, id))
	if err == nil {
		s.notifyWorkflowChange(ctx, id)
	}
	return err
}

func (s *Service) rejectDecisionTableMutation(ctx context.Context, id string, err error) error {
	if err == nil || !apperr.IsNotFound(err) {
		return err
	}
	dt, dtErr := s.GetDecisionTable(ctx, id)
	return wrapDecisionTableNotFound(dtErr == nil && dt != nil, err)
}

func (s *Service) NodeTypes(ctx context.Context) []nodes.NodeType {
	return s.workflowSvc().NodeTypes(ctx)
}

// ListWorkflowRevisions returns the revisions of a workflow the caller can
// open. A revision carries the whole graph, so the private visibility of the
// workflow applies to its revisions too.
func (s *Service) ListWorkflowRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	if _, err := s.workflowSvc().GetWorkflow(ctx, id); err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, id, err)
	}
	revisions, err := s.workflowSvc().ListWorkflowRevisions(ctx, id)
	return s.nameRevisions(ctx, revisions), err
}

// RollbackWorkflow restores a revision's graph into the workflow's draft.
// version is the updatedAt the restore is based on, as for any other write.
func (s *Service) RollbackWorkflow(ctx context.Context, workflowID, revisionID string, version time.Time) (*wftypes.Workflow, error) {
	wf, err := s.workflowSvc().RollbackWorkflow(ctx, workflowID, revisionID, version)
	if err != nil {
		return nil, s.rejectDecisionTableMutation(ctx, workflowID, err)
	}
	return wf, nil
}

func (s *Service) EvaluateLayout(ctx context.Context, req workflowsvc.LayoutEvaluateRequest) (workflowsvc.LayoutEvaluateResponse, error) {
	return s.workflowSvc().EvaluateLayout(ctx, req)
}
