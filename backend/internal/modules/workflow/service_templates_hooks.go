package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	templatesvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/templates"
)

func (s *Service) templateResolverHooks() templatesvc.Hooks {
	return templatesvc.Hooks{
		CatalogEntryByKey: func(logicKey string) *templatesvc.CatalogEntry {
			return catalogEntryFromWorkflow(LogicCatalogOrCustomEntry(logicKey))
		},
		ApplyDefaultEntityTags: ApplyDefaultEntityTags,
		EntityTypesFromTags:    EntityTypesFromTags,
		ApprovalGateEnabled:    s.logicApprovalGateEnabled,
		CreateWorkflow: func(ctx context.Context, req templatesvc.CreateWorkflowRequest) (*wftypes.Workflow, error) {
			return s.workflowSvc().CreateWorkflowFromTemplate(ctx, wftypes.CreateWorkflowRequest{
				Name:    req.Name,
				Trigger: req.Trigger,
				Nodes:   req.Nodes,
				Edges:   req.Edges,
			}, req.Enabled, req.TemplateKey, req.Provenance)
		},
	}
}
