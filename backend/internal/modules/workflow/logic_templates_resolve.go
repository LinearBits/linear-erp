package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// InstallLogicTemplate copies a template into the company's draft of the
// template's logic key and returns the resulting bundle.
func (s *Service) InstallLogicTemplate(ctx context.Context, templateID string) (*workflowbundle.Bundle, error) {
	bundle, err := s.resolveLogicTemplateBundle(ctx, templateID)
	if err != nil {
		return nil, err
	}
	if err := s.applyLogicTemplateBundle(ctx, bundle); err != nil {
		return nil, err
	}
	s.notifyLogicChange(ctx, bundle.Key)
	return s.GetLogicBundle(ctx, bundle.Key)
}

func (s *Service) resolveLogicTemplateBundle(ctx context.Context, templateID string) (*workflowbundle.Bundle, error) {
	if strings.HasPrefix(templateID, "tenant-tier:") {
		return nil, apperr.Validation("a tenant default already applies to every company without its own rule; there is nothing to install")
	}
	if strings.HasPrefix(templateID, "tenant:") {
		return s.resolveTenantLogicTemplateBundle(ctx, templateID)
	}
	if strings.HasPrefix(templateID, "platform:") {
		logicKey := strings.TrimPrefix(templateID, "platform:")
		if entry := LogicCatalogEntryByKey(logicKey); entry != nil {
			return s.GetPlatformLogicBundle(ctx, logicKey)
		}
		tpl, err := s.repo.GetPlatformLogicTemplate(ctx, logicKey)
		if err != nil && !errors.Is(err, errNotFound) {
			return nil, err
		}
		if err == nil && platformTemplateOffered(tpl.Status) {
			return s.installablePlatformLogicTemplate(ctx, tpl)
		}
		return nil, errNotFound
	}
	if strings.HasPrefix(templateID, "variant:") {
		if tpl, err := s.repo.GetPlatformLogicTemplateByVariantKey(ctx, templateID); err == nil && platformTemplateOffered(tpl.Status) {
			return s.installablePlatformLogicTemplate(ctx, tpl)
		}
	}
	for _, variant := range logicTemplateVariants {
		if variant.id == templateID {
			return embeddedLogicVariantBundle(variant)
		}
	}
	return nil, errNotFound
}

// embeddedLogicVariantBundle is a built-in variant as shipped in the binary,
// ready to install: its graph and its table, as a tenant draft.
func embeddedLogicVariantBundle(variant logicTemplateVariant) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogEntryByKey(variant.logicKey)
	if entry == nil {
		return nil, errNotFound
	}
	bundle := &workflowbundle.Bundle{
		Key:            variant.logicKey,
		Title:          entry.Title,
		Description:    variant.description,
		Representation: entry.Representation,
		Status:         "draft",
		Source:         logicSourceTenant,
	}
	if variant.graphFile != "" {
		raw, err := logicTemplateFS.ReadFile(variant.graphFile)
		if err != nil {
			return nil, fmt.Errorf("read graph template %q: %w", variant.id, err)
		}
		var graph wftypes.WorkflowGraph
		if err := json.Unmarshal(raw, &graph); err != nil {
			return nil, fmt.Errorf("parse graph template %q: %w", variant.id, err)
		}
		bundle.Graph = graph
	}
	if variant.tableFile != "" {
		raw, err := logicTemplateFS.ReadFile(variant.tableFile)
		if err != nil {
			return nil, fmt.Errorf("read table template %q: %w", variant.id, err)
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("template %q has invalid JSON", variant.id)
		}
		bundle.Tables = []decisiontable.DecisionTable{{
			ID:          "template-table",
			LogicKey:    variant.logicKey,
			Name:        variant.tableName,
			Description: variant.description,
			Content:     raw,
			DraftStatus: "draft",
		}}
	}
	if len(bundle.Graph.Nodes) == 0 && len(bundle.Tables) == 0 {
		return nil, fmt.Errorf("template %q has no graph or table content", variant.id)
	}
	return bundle, nil
}

// installablePlatformLogicTemplate is what a company installs from a platform
// template: its approved content, never the operator's unapproved edit.
func (s *Service) installablePlatformLogicTemplate(ctx context.Context, tpl *wftypes.PlatformLogicTemplate) (*workflowbundle.Bundle, error) {
	if err := s.templateResolverSvc().OverlayPublishedPlatformLogicTemplate(ctx, tpl); err != nil {
		return nil, err
	}
	return platformLogicTemplateToInstallBundle(tpl)
}

func platformLogicTemplateToInstallBundle(tpl *wftypes.PlatformLogicTemplate) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogEntryByKey(tpl.LogicKey)
	if entry == nil {
		return nil, errNotFound
	}
	bundle := logicTemplateToBundle(entry, tpl, logicSourceTenant)
	if tpl.VariantKey != "" {
		bundle.Source = logicSourceTenant
	}
	if len(bundle.Tables) > 0 {
		bundle.Tables[0].ID = "template-table"
		bundle.Tables[0].DraftStatus = "draft"
	}
	return bundle, nil
}
