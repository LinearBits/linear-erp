package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

func (s *Service) ListPlatformLogicTemplates(ctx context.Context) ([]wftypes.PlatformLogicTemplate, error) {
	return s.templates.ListPlatformLogicTemplates(ctx)
}

func (s *Service) CreatePlatformLogicTemplate(ctx context.Context, req workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	return s.templates.CreatePlatformLogicTemplate(ctx, req)
}

func (s *Service) UpdatePlatformLogicTemplate(ctx context.Context, id string, req workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	if err := refuseBuiltInPlatformRule(id); err != nil {
		return nil, err
	}
	return s.templates.UpdatePlatformLogicTemplate(ctx, id, req)
}

func (s *Service) SubmitPlatformLogicTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	if err := refuseBuiltInPlatformRule(id); err != nil {
		return nil, err
	}
	return s.templates.SubmitPlatformLogicTemplate(ctx, id, summary)
}

func (s *Service) ApprovePlatformLogicTemplateRevision(ctx context.Context, id, revisionID string) (*wftypes.PlatformLogicTemplate, error) {
	if err := refuseBuiltInPlatformRule(id); err != nil {
		return nil, err
	}
	return s.templates.ApprovePlatformLogicTemplateRevision(ctx, id, revisionID)
}

func (s *Service) RejectPlatformLogicTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return s.templates.RejectPlatformLogicTemplateRevision(ctx, id, revisionID, reason)
}

func (s *Service) ListPlatformLogicTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	return s.templates.ListPlatformLogicTemplateRevisions(ctx, id)
}

func (s *Service) RequestPlatformLogicTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error) {
	if err := refuseBuiltInPlatformRule(id); err != nil {
		return nil, err
	}
	return s.templates.RequestPlatformLogicTemplateLiveRestore(ctx, id, revisionID, summary)
}

func (s *Service) DeletePlatformLogicTemplate(ctx context.Context, id string) error {
	if err := refuseBuiltInPlatformRule(id); err != nil {
		return err
	}
	return s.templates.DeletePlatformLogicTemplate(ctx, id)
}

func (s *Service) ListPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error) {
	return s.templates.ListPlatformWorkflowTemplates(ctx)
}

func (s *Service) CreatePlatformWorkflowTemplate(ctx context.Context, req workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	return s.templates.CreatePlatformWorkflowTemplate(ctx, req)
}

func (s *Service) UpdatePlatformWorkflowTemplate(ctx context.Context, id string, req workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	return s.templates.UpdatePlatformWorkflowTemplate(ctx, id, req)
}

func (s *Service) SubmitPlatformWorkflowTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	return s.templates.SubmitPlatformWorkflowTemplate(ctx, id, summary)
}

func (s *Service) ApprovePlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID string) (*wftypes.PlatformWorkflowTemplate, error) {
	return s.templates.ApprovePlatformWorkflowTemplateRevision(ctx, id, revisionID)
}

func (s *Service) RejectPlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return s.templates.RejectPlatformWorkflowTemplateRevision(ctx, id, revisionID, reason)
}

func (s *Service) ListPlatformWorkflowTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error) {
	return s.templates.ListPlatformWorkflowTemplateRevisions(ctx, id)
}

func (s *Service) RequestPlatformWorkflowTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error) {
	return s.templates.RequestPlatformWorkflowTemplateLiveRestore(ctx, id, revisionID, summary)
}

func (s *Service) DeletePlatformWorkflowTemplate(ctx context.Context, id string) error {
	return s.templates.DeletePlatformWorkflowTemplate(ctx, id)
}

func (s *Service) ListResolvedWorkflowTemplates(ctx context.Context) ([]wftypes.WorkflowTemplate, error) {
	return s.templates.ListResolvedWorkflowTemplates(ctx)
}

func (s *Service) ListTenantLogicTemplateRecords(ctx context.Context) ([]wftypes.TenantLogicTemplate, error) {
	return s.templates.ListTenantLogicTemplateRecords(ctx)
}

func (s *Service) ListTenantWorkflowTemplateRecords(ctx context.Context) ([]wftypes.TenantWorkflowTemplate, error) {
	return s.templates.ListTenantWorkflowTemplateRecords(ctx)
}

func (s *Service) ListWorkflowTemplates(ctx context.Context) ([]wftypes.WorkflowStarterTemplate, error) {
	return s.templates.ListWorkflowTemplates(ctx)
}
