package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	workflowTemplateSourcePlatform = "platform"
	workflowTemplateSourceTenant   = "tenant"
)

// UpsertPlatformLogicTemplateRequest is the platform logic template upsert payload.
type UpsertPlatformLogicTemplateRequest struct {
	LogicKey       string          `json:"logicKey"`
	VariantKey     string          `json:"variantKey,omitempty"`
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	Tags           []string        `json:"tags,omitempty"`
	Representation string          `json:"representation"`
	TableContent   json.RawMessage `json:"tableContent,omitempty"`
	GraphData      json.RawMessage `json:"graphData,omitempty"`
	InputSchema    json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema   json.RawMessage `json:"outputSchema,omitempty"`
	Status         string          `json:"status,omitempty"`
}

// UpsertPlatformWorkflowTemplateRequest is the platform workflow template upsert payload.
// On an update a field left out keeps its stored value. Description and Trigger
// are the two a template may be without, so they are pointers: sent empty they
// are cleared.
type UpsertPlatformWorkflowTemplateRequest struct {
	TemplateKey string          `json:"templateKey"`
	Name        string          `json:"name"`
	Description *string         `json:"description,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
	Trigger     *string         `json:"trigger,omitempty"`
	Category    string          `json:"category,omitempty"`
	Data        json.RawMessage `json:"data"`
	Status      string          `json:"status,omitempty"`
}

func (ts *TemplateService) ListPlatformLogicTemplates(ctx context.Context) ([]wftypes.PlatformLogicTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.ListPlatformLogicTemplates")
	defer span.End()
	if err := checkLogicPlatform(ctx); err != nil {
		return nil, err
	}
	return ts.repo.ListPlatformLogicTemplates(ctx)
}

func (ts *TemplateService) CreatePlatformLogicTemplate(ctx context.Context, req UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.CreatePlatformLogicTemplate")
	defer span.End()
	if err := checkPlatformLogicWrite(ctx); err != nil {
		return nil, err
	}
	if req.LogicKey == "" || req.Name == "" {
		return nil, apperr.BadRequest("logicKey and name are required")
	}
	status := publishedStatus(req.Status)
	rep := req.Representation
	if rep == "" {
		// catalogLookup returns the preferred representation ("table"|"graph") for known logic keys, or "" if unknown.
		if cat := ts.catalogLookup(req.LogicKey); cat != "" {
			rep = cat
		} else {
			rep = "table"
		}
	}
	t := &wftypes.PlatformLogicTemplate{
		ID:             uuid.New().String(),
		LogicKey:       req.LogicKey,
		VariantKey:     req.VariantKey,
		Name:           req.Name,
		Description:    req.Description,
		Tags:           req.Tags,
		Representation: rep,
		TableContent:   req.TableContent,
		GraphData:      req.GraphData,
		InputSchema:    req.InputSchema,
		OutputSchema:   req.OutputSchema,
		Version:        1,
		Status:         status,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	if err := ts.repo.CreatePlatformLogicTemplate(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (ts *TemplateService) UpdatePlatformLogicTemplate(ctx context.Context, id string, req UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.UpdatePlatformLogicTemplate")
	defer span.End()
	if err := checkPlatformLogicWrite(ctx); err != nil {
		return nil, err
	}
	existing, err := ts.repo.GetPlatformLogicTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	applyNonEmpty(&existing.Name, req.Name)
	applyNonEmpty(&existing.Description, req.Description)
	applyNonEmptyTags(&existing.Tags, req.Tags)
	applyNonEmpty(&existing.Representation, req.Representation)
	applyNonEmptyRaw(&existing.TableContent, req.TableContent)
	applyNonEmptyRaw(&existing.GraphData, req.GraphData)
	applyNonEmptyRaw(&existing.InputSchema, req.InputSchema)
	applyNonEmptyRaw(&existing.OutputSchema, req.OutputSchema)
	applyNonEmpty(&existing.Status, req.Status)
	bumpTemplateRevision(&existing.Version, &existing.UpdatedAt)
	if err := ts.repo.UpdatePlatformLogicTemplate(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (ts *TemplateService) DeletePlatformLogicTemplate(ctx context.Context, id string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.DeletePlatformLogicTemplate")
	defer span.End()
	if err := checkPlatformLogicWrite(ctx); err != nil {
		return err
	}
	return ts.deletePlatformTemplate(ctx, coderevision.ResourcePlatformLogicTemplate, id, ts.repo.DeletePlatformLogicTemplate)
}
