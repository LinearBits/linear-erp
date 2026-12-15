package workflow

import (
	"context"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) ResolveInheritedLogicBundle(ctx context.Context, logicKey string) (*ResolvedLogicBundle, error) {
	res, err := s.templateResolverSvc().ResolveInheritedLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return resolvedBundleFromResolver(res), nil
}

func (s *Service) ResolveLogicBundle(ctx context.Context, logicKey string) (*ResolvedLogicBundle, error) {
	res, err := s.templateResolverSvc().ResolveLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return resolvedBundleFromResolver(res), nil
}

func (s *Service) ResolveWorkflowTemplate(ctx context.Context, templateKey string) (*wftypes.PlatformWorkflowTemplate, *wftypes.TemplateProvenance, error) {
	return s.templateResolverSvc().ResolveWorkflowTemplate(ctx, templateKey)
}

func (s *Service) HasCompanyLogicOverride(ctx context.Context, logicKey string) (bool, error) {
	return s.templateResolverSvc().HasCompanyLogicOverride(ctx, logicKey)
}

func (s *Service) GetPlatformLogicBundleFromDB(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	b, err := s.templateResolverSvc().GetPlatformLogicBundleFromDB(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return logicBundleFromResolver(b), nil
}

func (s *Service) EnsureCompanyLogicOverride(ctx context.Context, logicKey string) error {
	return s.templateResolverSvc().EnsureCompanyLogicOverride(ctx, logicKey)
}

func (s *Service) ResetCompanyLogicToInherited(ctx context.Context, logicKey string) error {
	return s.templateResolverSvc().ResetCompanyLogicToInherited(ctx, logicKey)
}

// RemoveTenantLogicDefault un-pins a rule: the tenant's own default is removed
// and every company without its own version runs the platform default again.
// Companies that customised the rule are not touched.
func (s *Service) RemoveTenantLogicDefault(ctx context.Context, logicKey string) error {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return apperr.BadRequest("tenant scope required")
	}
	if LogicCatalogEntryByKey(logicKey) == nil {
		return errNotFound
	}
	return s.repo.DeleteTenantLogicTemplateByKey(ctx, scope.TenantID, logicKey)
}

func (s *Service) ForkPlatformLogicToTenant(ctx context.Context, platformTemplateIDOrKey string) (*wftypes.TenantLogicTemplate, error) {
	return s.templateResolverSvc().ForkPlatformLogicToTenant(ctx, platformTemplateIDOrKey)
}

func (s *Service) ForkPlatformWorkflowToTenant(ctx context.Context, platformTemplateID string) (*wftypes.TenantWorkflowTemplate, error) {
	return s.templateResolverSvc().ForkPlatformWorkflowToTenant(ctx, platformTemplateID)
}

func (s *Service) CreateWorkflowFromTemplate(ctx context.Context, templateKey string, name string, enabled bool) (*wftypes.Workflow, error) {
	return s.templateResolverSvc().CreateWorkflowFromTemplate(ctx, templateKey, name, enabled)
}
