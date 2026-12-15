package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkPlatformLogicRead allows platform default inspection for platform operators.
func checkPlatformLogicRead(ctx context.Context) error {
	if err := checkLogicPlatform(ctx); err == nil {
		return nil
	}
	if err := checkLogicView(ctx); err == nil {
		return nil
	}
	if tenant.FromContext(ctx).IsPlatformSuperUser() {
		return nil
	}
	return authorizationPort().CheckPermission(ctx, logicResource, plugincaps.ActionView)
}

// GetPlatformLogicBundle returns the platform logic template of a logic key:
// the row the module writes at boot from its embedded defaults, with the
// platform operator's published revision overlaid.
func (s *Service) GetPlatformLogicBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	return s.GetPlatformLogicBundleFromDB(ctx, logicKey)
}

// ListPlatformLogicCatalog lists built-in logic keys with platform template metadata.
func (s *Service) ListPlatformLogicCatalog(ctx context.Context) []workflowcatalog.Entry {
	catalog := LogicCatalog()
	tplByKey := map[string]wftypes.PlatformLogicTemplate{}
	templates, err := s.repo.ListPlatformLogicTemplates(ctx)
	if err != nil {
		// The catalog still lists every built-in key; without the stored
		// templates none of them reads as published.
		logging.LogInfraFailure(ctx, "workflow.logic.platform_catalog.templates_unavailable",
			"workflow.Service.ListPlatformLogicCatalog", "list_templates", err)
	}
	for _, t := range templates {
		if t.VariantKey == "" {
			tplByKey[t.LogicKey] = t
		}
	}
	out := make([]workflowcatalog.Entry, len(catalog))
	for i, entry := range catalog {
		out[i] = entry
		out[i].Source = logicSourcePlatform
		if tpl, ok := tplByKey[entry.Key]; ok {
			out[i].Status = tpl.Status
		} else {
			// The row the boot upsert writes is missing: the rule does not run.
			out[i].Status = "draft"
		}
	}
	return out
}

// ValidatePlatformLogicBundle validates platform logic template (no tenant scope).
func (s *Service) ValidatePlatformLogicBundle(ctx context.Context, logicKey string) (*workflowlifecycle.ValidationReport, error) {
	bundle, err := s.GetPlatformLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return s.validateLogicBundleReport(ctx, logicKey, bundle), nil
}
