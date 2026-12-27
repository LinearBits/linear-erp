package templates

import (
	"context"
	"errors"
	"strings"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) ResolveLogicBundle(ctx context.Context, logicKey string) (*ResolvedLogicBundle, error) {
	entry := s.catalogEntry(logicKey)
	if entry == nil {
		return nil, s.notFound
	}
	scope := tenant.FromContext(ctx)

	if strings.TrimSpace(scope.CompanyID) != "" {
		tables, err := s.repo.ListDecisionTables(ctx, logicKey)
		if err != nil {
			return nil, err
		}
		wf, wfErr := s.repo.GetLogicWorkflow(ctx, logicKey)
		if wfErr != nil && !errors.Is(wfErr, s.notFound) {
			return nil, wfErr
		}

		hasCompanyOverride := len(tables) > 0 || (wfErr == nil && wf != nil)
		if hasCompanyOverride {
			bundle := &LogicBundle{
				Key:            entry.Key,
				Title:          entry.Title,
				Description:    entry.Description,
				Representation: entry.Representation,
				Status:         "draft",
				Source:         logicSourceCompany,
				Tables:         tables,
				InputSchema:    entry.InputSchema,
				OutputSchema:   entry.OutputSchema,
			}
			if wfErr == nil && wf != nil {
				bundle.Graph = wf.Graph()
				if wf.LogicStatus != "" {
					bundle.Status = wf.LogicStatus
				}
			} else if decisiontable.TablesPublished(tables) {
				bundle.Status = "published"
			}
			if workflowcatalog.IsCompanyLogicKey(logicKey) && len(tables) > 0 {
				if strings.TrimSpace(tables[0].Name) != "" {
					bundle.Title = tables[0].Name
				}
				if strings.TrimSpace(tables[0].Description) != "" {
					bundle.Description = tables[0].Description
				}
				inSchema, outSchema := workflowcatalog.ExtractJDMSchemas(tables[0].Content)
				if len(bundle.InputSchema) == 0 {
					bundle.InputSchema = inSchema
				}
				if len(bundle.OutputSchema) == 0 {
					bundle.OutputSchema = outSchema
				}
			}
			return &ResolvedLogicBundle{
				Bundle: bundle,
				Provenance: wftypes.TemplateProvenance{
					Source:     templateScopeCompany,
					Customized: true,
				},
			}, nil
		}
	}

	if workflowcatalog.IsCompanyLogicKey(logicKey) {
		return nil, s.notFound
	}
	return s.resolveInheritedLogicBundle(ctx, logicKey, entry)
}

// ResolveInheritedLogicBundle skips unpublished company overrides and resolves
// the tenant template, else the platform template (the row the workflow module
// writes at boot from its embedded defaults). Nothing else is consulted.
func (s *Service) ResolveInheritedLogicBundle(ctx context.Context, logicKey string) (*ResolvedLogicBundle, error) {
	if workflowcatalog.IsCompanyLogicKey(logicKey) {
		return nil, s.notFound
	}
	entry := s.catalogEntry(logicKey)
	if entry == nil {
		return nil, s.notFound
	}

	return s.resolveInheritedLogicBundle(ctx, logicKey, entry)
}

func (s *Service) resolveInheritedLogicBundle(ctx context.Context, logicKey string, entry *CatalogEntry) (*ResolvedLogicBundle, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		tenantTpl, err := s.repo.GetTenantLogicTemplateByKey(ctx, scope.TenantID, logicKey, "")
		if err != nil && !errors.Is(err, s.notFound) {
			return nil, err
		}
		if err == nil {
			bundle := tenantLogicTemplateToBundle(entry, tenantTpl)
			return &ResolvedLogicBundle{
				Bundle: bundle,
				Provenance: wftypes.TemplateProvenance{
					Source:             templateScopeTenant,
					Customized:         false,
					SourceTemplateID:   tenantTpl.ID,
					SourceVersion:      tenantTpl.Version,
					InheritedFrom:      templateScopeTenant,
					TenantTemplateID:   tenantTpl.ID,
					PlatformTemplateID: tenantTpl.SourcePlatformTemplateID,
				},
			}, nil
		}
	}

	platformTpl, err := s.repo.GetPlatformLogicTemplateByKey(ctx, logicKey, "")
	if err != nil && !errors.Is(err, s.notFound) {
		return nil, err
	}
	if err == nil {
		if err := s.overlayPublishedPlatformLogicTemplate(ctx, platformTpl); err != nil {
			return nil, err
		}
		bundle := logicTemplateToBundle(entry, platformTpl, logicSourcePlatform)
		return &ResolvedLogicBundle{
			Bundle: bundle,
			Provenance: wftypes.TemplateProvenance{
				Source:             templateScopePlatform,
				Customized:         false,
				SourceTemplateID:   platformTpl.ID,
				SourceVersion:      platformTpl.Version,
				InheritedFrom:      templateScopePlatform,
				PlatformTemplateID: platformTpl.ID,
			},
		}, nil
	}

	return nil, s.notFound
}

// ResolveWorkflowTemplate resolves tenant → platform workflow template by key.
func (s *Service) ResolveWorkflowTemplate(ctx context.Context, templateKey string) (*wftypes.PlatformWorkflowTemplate, *wftypes.TemplateProvenance, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		tenantTpl, err := s.repo.GetTenantWorkflowTemplateByKey(ctx, scope.TenantID, templateKey)
		if err != nil && !errors.Is(err, s.notFound) {
			return nil, nil, err
		}
		if err == nil {
			pt := &wftypes.PlatformWorkflowTemplate{
				ID:          tenantTpl.ID,
				TemplateKey: tenantTpl.TemplateKey,
				Name:        tenantTpl.Name,
				Description: tenantTpl.Description,
				Icon:        tenantTpl.Icon,
				Tags:        tenantTpl.Tags,
				Trigger:     tenantTpl.Trigger,
				Category:    tenantTpl.Category,
				Data:        tenantTpl.Data,
				Version:     tenantTpl.Version,
				Status:      tenantTpl.Status,
			}
			return pt, &wftypes.TemplateProvenance{
				Source:             templateScopeTenant,
				SourceTemplateID:   tenantTpl.ID,
				SourceVersion:      tenantTpl.Version,
				InheritedFrom:      templateScopeTenant,
				TenantTemplateID:   tenantTpl.ID,
				PlatformTemplateID: tenantTpl.SourcePlatformTemplateID,
			}, nil
		}
	}
	platformTpl, err := s.repo.GetPlatformWorkflowTemplateByKey(ctx, templateKey)
	if err != nil {
		return nil, nil, err
	}
	if err := s.overlayPublishedPlatformWorkflowTemplate(ctx, platformTpl); err != nil {
		return nil, nil, err
	}
	return platformTpl, &wftypes.TemplateProvenance{
		Source:             templateScopePlatform,
		SourceTemplateID:   platformTpl.ID,
		SourceVersion:      platformTpl.Version,
		InheritedFrom:      templateScopePlatform,
		PlatformTemplateID: platformTpl.ID,
	}, nil
}

// HasCompanyLogicOverride reports whether the company has persisted logic overrides.
func (s *Service) HasCompanyLogicOverride(ctx context.Context, logicKey string) (bool, error) {
	return s.repo.HasCompanyLogicOverride(ctx, logicKey)
}

// GetPlatformLogicBundleFromDB loads a platform logic template as a bundle (platform admin).
func (s *Service) GetPlatformLogicBundleFromDB(ctx context.Context, logicKey string) (*LogicBundle, error) {
	if workflowcatalog.IsCompanyLogicKey(logicKey) {
		return nil, s.notFound
	}
	entry := s.catalogEntry(logicKey)
	if entry == nil {
		return nil, s.notFound
	}
	tpl, err := s.repo.GetPlatformLogicTemplateByKey(ctx, logicKey, "")
	if err != nil {
		return nil, err
	}
	if err := s.overlayPublishedPlatformLogicTemplate(ctx, tpl); err != nil {
		return nil, err
	}
	return logicTemplateToBundle(entry, tpl, logicSourcePlatform), nil
}
