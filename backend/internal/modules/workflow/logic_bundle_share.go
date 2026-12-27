package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) ExportLogicBundle(ctx context.Context, logicKey string) (*workflowbundle.Export, error) {
	bundle, err := s.GetLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	return bundleToExport(bundle), nil
}

func bundleToExport(bundle *workflowbundle.Bundle) *workflowbundle.Export {
	snap := workflowbundle.Snapshot(bundle)
	name := bundle.Title
	if name == "" {
		name = bundle.Key
	}
	return &workflowbundle.Export{
		Version:     logicBundleExportVersion,
		LogicKey:    bundle.Key,
		Name:        name,
		Description: bundle.Description,
		ExportedAt:  time.Now().UTC(),
		Graph:       snap.Graph,
		Tables:      snap.Tables,
	}
}

func (s *Service) ImportLogicBundle(ctx context.Context, logicKey string, payload workflowbundle.Export) (*workflowbundle.Bundle, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil {
		return nil, errNotFound
	}
	if strings.TrimSpace(payload.LogicKey) != "" && payload.LogicKey != logicKey {
		return nil, apperr.BadRequest(fmt.Sprintf("export logic key %q does not match %q", payload.LogicKey, logicKey))
	}
	if payload.Version != 0 && payload.Version != logicBundleExportVersion {
		return nil, apperr.Validation(fmt.Sprintf("export version %d is not supported (expected %d)", payload.Version, logicBundleExportVersion))
	}
	bundle, err := exportToBundle(logicKey, payload)
	if err != nil {
		return nil, err
	}
	if err := s.applyLogicTemplateBundle(ctx, bundle); err != nil {
		return nil, err
	}
	return s.GetLogicBundle(ctx, logicKey)
}

func exportToBundle(logicKey string, payload workflowbundle.Export) (*workflowbundle.Bundle, error) {
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return nil, errNotFound
	}
	tables := make([]decisiontable.DecisionTable, 0, len(payload.Tables))
	for _, snap := range payload.Tables {
		content, err := MarshalDecisionTableContent(snap.Content)
		if err != nil {
			return nil, err
		}
		tables = append(tables, decisiontable.DecisionTable{
			ID:          snap.ID,
			LogicKey:    logicKey,
			Name:        snap.Name,
			Description: snap.Description,
			Content:     content,
			DraftStatus: "draft",
		})
	}
	return &workflowbundle.Bundle{
		Key:            logicKey,
		Title:          entry.Title,
		Description:    payload.Description,
		Representation: entry.Representation,
		Status:         "draft",
		Source:         logicSourceTenant,
		Graph:          payload.Graph,
		Tables:         tables,
	}, nil
}

func (s *Service) SaveLogicBundleTemplate(
	ctx context.Context,
	logicKey string,
	req workflowbundle.SaveTemplateRequest,
) (*workflowbundle.Template, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperr.BadRequest("name is required")
	}
	export, err := s.ExportLogicBundle(ctx, logicKey)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(export)
	if err != nil {
		return nil, err
	}
	entry := LogicCatalogOrCustomEntry(logicKey)
	now := time.Now()
	id := uuid.New().String()
	scope := tenant.FromContext(ctx)
	rec := &workflowrepo.LogicBundleTemplateRecord{
		ID:          id,
		LogicKey:    logicKey,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Tags:        req.Tags,
		Content:     raw,
		CreatedByID: scope.UserID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.CreateLogicBundleTemplate(ctx, rec); err != nil {
		return nil, err
	}
	module := "logic"
	if entry != nil {
		module = entry.Module
	}
	return &workflowbundle.Template{
		ID:          tenantLogicTemplateID(id),
		LogicKey:    logicKey,
		Name:        name,
		Description: rec.Description,
		Module:      module,
		Tags:        append([]string{"tenant", "shared"}, rec.Tags...),
		Source:      logicTemplateSourceTenant,
		HasGraph:    len(export.Graph.Nodes) > 0,
		HasTable:    len(export.Tables) > 0,
		Installable: true,
	}, nil
}

func (s *Service) resolveMutableTenantTemplateID(templateID string) (string, error) {
	if id, ok := parseTenantLogicTemplateID(templateID); ok {
		return id, nil
	}
	if strings.HasPrefix(templateID, "platform:") || strings.HasPrefix(templateID, "variant:") || strings.HasPrefix(templateID, "tenant-tier:") {
		return "", apperr.Forbidden("only your company's own saved rule templates can be renamed or deleted")
	}
	for _, variant := range logicTemplateVariants {
		if variant.id == templateID {
			return "", apperr.Forbidden("only your company's own saved rule templates can be renamed or deleted")
		}
	}
	return "", errNotFound
}

// UpdateLogicTemplate renames (and optionally updates the description of) a
// company-saved rule template.
func (s *Service) UpdateLogicTemplate(
	ctx context.Context,
	templateID string,
	req workflowbundle.UpdateTemplateRequest,
) (*workflowbundle.Template, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperr.BadRequest("name is required")
	}
	id, err := s.resolveMutableTenantTemplateID(templateID)
	if err != nil {
		return nil, err
	}
	var desc *string
	if req.Description != nil {
		trimmed := strings.TrimSpace(*req.Description)
		desc = &trimmed
	}
	rec, err := s.repo.UpdateLogicBundleTemplate(ctx, id, name, desc)
	if err != nil {
		return nil, err
	}
	var export workflowbundle.Export
	hasGraph, hasTable := false, false
	if err := json.Unmarshal(rec.Content, &export); err == nil {
		hasGraph = len(export.Graph.Nodes) > 0
		hasTable = len(export.Tables) > 0
	}
	tpl := newLogicTemplate(tenantLogicTemplateID(rec.ID), rec.LogicKey, logicTemplateSourceTenant)
	tpl.Name = rec.Name
	tpl.Description = rec.Description
	tpl.Tags = append([]string{"tenant", "shared"}, rec.Tags...)
	tpl.HasGraph = hasGraph
	tpl.HasTable = hasTable
	return &tpl, nil
}

// DeleteLogicTemplate soft-deletes a company-saved rule template.
func (s *Service) DeleteLogicTemplate(ctx context.Context, templateID string) error {
	id, err := s.resolveMutableTenantTemplateID(templateID)
	if err != nil {
		return err
	}
	return s.repo.DeleteLogicBundleTemplate(ctx, id)
}

func (s *Service) resolveTenantLogicTemplateBundle(ctx context.Context, templateID string) (*workflowbundle.Bundle, error) {
	id, ok := parseTenantLogicTemplateID(templateID)
	if !ok {
		return nil, errNotFound
	}
	rec, err := s.repo.GetLogicBundleTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	var export workflowbundle.Export
	if err := json.Unmarshal(rec.Content, &export); err != nil {
		return nil, fmt.Errorf("unmarshal tenant template: %w", err)
	}
	return exportToBundle(rec.LogicKey, export)
}
