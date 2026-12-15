package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/templates"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (ts *TemplateService) ListPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.ListPlatformWorkflowTemplates")
	defer span.End()
	if err := checkPlatformWorkflowRead(ctx); err != nil {
		return nil, err
	}
	return ts.repo.ListPlatformWorkflowTemplates(ctx)
}

func (ts *TemplateService) CreatePlatformWorkflowTemplate(ctx context.Context, req UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.CreatePlatformWorkflowTemplate")
	defer span.End()
	if err := checkPlatformWorkflowWrite(ctx); err != nil {
		return nil, err
	}
	if req.TemplateKey == "" || req.Name == "" {
		return nil, apperr.BadRequest("templateKey and name are required")
	}
	// The store writes by template key: a create under the key of a live
	// template would replace that template. As for a logic template, it is a conflict.
	switch _, err := ts.repo.GetPlatformWorkflowTemplateByKey(ctx, req.TemplateKey); {
	case err == nil:
		return nil, apperr.Conflict(fmt.Sprintf("a platform workflow template with key %q already exists", req.TemplateKey))
	case !errors.Is(err, workflowrepo.NotFound()):
		return nil, err
	}
	status := publishedStatus(req.Status)
	t := &wftypes.PlatformWorkflowTemplate{
		ID:          uuid.New().String(),
		TemplateKey: req.TemplateKey,
		Name:        req.Name,
		Icon:        req.Icon,
		Tags:        req.Tags,
		Category:    req.Category,
		Data:        req.Data,
		Version:     1,
		Status:      status,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	applyPresent(&t.Description, req.Description)
	applyPresent(&t.Trigger, req.Trigger)
	if err := ts.repo.UpsertPlatformWorkflowTemplate(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (ts *TemplateService) UpdatePlatformWorkflowTemplate(ctx context.Context, id string, req UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.UpdatePlatformWorkflowTemplate")
	defer span.End()
	if err := checkPlatformWorkflowWrite(ctx); err != nil {
		return nil, err
	}
	existing, err := ts.repo.GetPlatformWorkflowTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("platform workflow template %q not found", id)
	}
	applyNonEmpty(&existing.Name, req.Name)
	applyPresent(&existing.Description, req.Description)
	applyNonEmpty(&existing.Icon, req.Icon)
	applyNonEmptyTags(&existing.Tags, req.Tags)
	applyPresent(&existing.Trigger, req.Trigger)
	applyNonEmpty(&existing.Category, req.Category)
	applyNonEmptyRaw(&existing.Data, req.Data)
	applyNonEmpty(&existing.Status, req.Status)
	bumpTemplateRevision(&existing.Version, &existing.UpdatedAt)
	if err := ts.repo.UpsertPlatformWorkflowTemplate(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (ts *TemplateService) DeletePlatformWorkflowTemplate(ctx context.Context, id string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.DeletePlatformWorkflowTemplate")
	defer span.End()
	if err := checkPlatformWorkflowWrite(ctx); err != nil {
		return err
	}
	return ts.deletePlatformTemplate(ctx, coderevision.ResourcePlatformWorkflowTemplate, id, ts.repo.DeletePlatformWorkflowTemplate)
}

// deletePlatformTemplate deletes a platform template and retires its revisions
// with it. A template created again under the same key gets the deleted row
// back, id included; a revision left published would then be laid over the new
// content on every tenant read.
func (ts *TemplateService) deletePlatformTemplate(ctx context.Context, resourceType, id string, del func(context.Context, string) error) error {
	if ts.revs == nil {
		return del(ctx, id)
	}
	return ts.revs.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := ts.revs.Retire(txCtx, resourceType, id, coderevision.RetireOptions{Reason: "template deleted"}); err != nil {
			return err
		}
		return del(txCtx, id)
	})
}

func listOptionalTenantRecords[T any](ts *TemplateService, ctx context.Context, spanName string, list func(context.Context, TemplateRepository, string) ([]T, error)) ([]T, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService."+spanName)
	defer span.End()
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return nil, nil
	}
	return list(ctx, ts.repo, scope.TenantID)
}

func (ts *TemplateService) ListTenantLogicTemplateRecords(ctx context.Context) ([]wftypes.TenantLogicTemplate, error) {
	return listOptionalTenantRecords(ts, ctx, "ListTenantLogicTemplateRecords", func(ctx context.Context, repo TemplateRepository, tenantID string) ([]wftypes.TenantLogicTemplate, error) {
		return repo.ListTenantLogicTemplates(ctx, tenantID)
	})
}

func (ts *TemplateService) ListTenantWorkflowTemplateRecords(ctx context.Context) ([]wftypes.TenantWorkflowTemplate, error) {
	return listOptionalTenantRecords(ts, ctx, "ListTenantWorkflowTemplateRecords", func(ctx context.Context, repo TemplateRepository, tenantID string) ([]wftypes.TenantWorkflowTemplate, error) {
		return repo.ListTenantWorkflowTemplates(ctx, tenantID)
	})
}

func (ts *TemplateService) ListWorkflowTemplates(ctx context.Context) ([]wftypes.WorkflowStarterTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.ListWorkflowTemplates")
	defer span.End()
	// The built-in approval starters come first: they are what a new company
	// installs on day one; the platform and tenant rows follow.
	out := BuiltinApprovalStarters()
	platformRows, err := ts.publishedPlatformWorkflowTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, rec := range platformRows {
		out = append(out, workflowStarterTemplate(rec, platformWorkflowTemplateID, workflowTemplateSourcePlatform, workflowTemplateSourcePlatform))
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		tenantRows, err := ts.repo.ListTenantWorkflowTemplates(ctx, scope.TenantID)
		if err != nil {
			return nil, err
		}
		for _, rec := range tenantRows {
			out = append(out, workflowStarterTemplate(rec.PlatformWorkflowTemplate, tenantWorkflowTemplateID, workflowTemplateSourceTenant, workflowTemplateSourceTenant, "default"))
		}
	}
	return out, nil
}

// publishedPlatformWorkflowTemplates lists the platform starters as tenants
// get them: a row that has a published revision shows that revision, as
// ResolveWorkflowTemplate does, because the row itself may hold an edit that
// still waits for approval.
func (ts *TemplateService) publishedPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error) {
	rows, err := ts.repo.ListPlatformWorkflowTemplates(ctx)
	if err != nil || ts.revs == nil || len(rows) == 0 {
		return rows, err
	}
	refs, err := ts.revs.ListPublishedRefs(ctx, coderevision.ResourcePlatformWorkflowTemplate)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if _, published := refs[rows[i].ID]; !published {
			continue
		}
		revisions, err := ts.revs.ListWithOptions(ctx, coderevision.ResourcePlatformWorkflowTemplate, rows[i].ID, coderevision.ListOptions{
			Status: coderevision.StatusPublished,
			Limit:  1,
		})
		if err != nil {
			return nil, err
		}
		if len(revisions) == 0 {
			continue
		}
		if err := applyPlatformWorkflowTemplateSnapshot(&rows[i], revisions[0].Content); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (ts *TemplateService) ListResolvedWorkflowTemplates(ctx context.Context) ([]wftypes.WorkflowTemplate, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.TemplateService.ListResolvedWorkflowTemplates")
	defer span.End()
	platform, err := ts.publishedPlatformWorkflowTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]wftypes.WorkflowTemplate, 0, len(platform))
	for _, pt := range platform {
		out = append(out, platformWorkflowToCanvasTemplate(pt))
	}
	scope := tenant.FromContext(ctx).TenantID
	if scope != "" {
		tenantTpls, err := ts.repo.ListTenantWorkflowTemplates(ctx, scope)
		if err != nil {
			return nil, err
		}
		for _, tt := range tenantTpls {
			out = append(out, tenantWorkflowToCanvasTemplate(tt))
		}
	}
	dbTemplates, err := ts.repo.ListTemplates(ctx, "")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(out))
	for _, t := range out {
		seen[t.ID] = true
	}
	for _, t := range dbTemplates {
		if !seen[t.ID] {
			out = append(out, t)
		}
	}
	return out, nil
}

func platformWorkflowTemplateID(id string) string { return "platform-wf:" + id }
func tenantWorkflowTemplateID(id string) string   { return "tenant-wf:" + id }

func workflowStarterTemplate(rec wftypes.PlatformWorkflowTemplate, idOf func(string) string, source string, tagPrefix ...string) wftypes.WorkflowStarterTemplate {
	tags := make([]string, 0, len(tagPrefix)+len(rec.Tags))
	tags = append(tags, tagPrefix...)
	tags = append(tags, rec.Tags...)
	recordType, stages := approvalStagesFromData(rec.Data)
	return wftypes.WorkflowStarterTemplate{
		ID:             idOf(rec.ID),
		TemplateKey:    rec.TemplateKey,
		Name:           rec.Name,
		Description:    rec.Description,
		Trigger:        rec.Trigger,
		Category:       rec.Category,
		Kind:           templates.WorkflowTemplateKind(rec.Category, rec.Data),
		RecordType:     recordType,
		ApprovalStages: stages,
		Tags:           tags,
		Source:         source,
	}
}

// approvalStagesFromData reads the chain an approval-kind template row
// describes: {"entity_type": "purchase_order", "steps": [{"order": 1, "role":
// "manager"}, ...]}. Steps are stages in order, each decided by its role code;
// a graph template has none.
func approvalStagesFromData(data json.RawMessage) (string, []wftypes.ApprovalStarterStage) {
	if len(data) == 0 {
		return "", nil
	}
	var payload struct {
		EntityType string `json:"entity_type"`
		Steps      []struct {
			Order int    `json:"order"`
			Role  string `json:"role"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || len(payload.Steps) == 0 {
		return strings.TrimSpace(payload.EntityType), nil
	}
	sort.SliceStable(payload.Steps, func(i, j int) bool { return payload.Steps[i].Order < payload.Steps[j].Order })
	stages := make([]wftypes.ApprovalStarterStage, 0, len(payload.Steps))
	for _, step := range payload.Steps {
		role := strings.ToLower(strings.TrimSpace(step.Role))
		if role == "" {
			continue
		}
		words := strings.ReplaceAll(role, "_", " ")
		stages = append(stages, wftypes.ApprovalStarterStage{
			Name: strings.ToUpper(words[:1]) + words[1:] + " approval", Role: role,
		})
	}
	return strings.TrimSpace(payload.EntityType), stages
}

func workflowToCanvasTemplate(pt wftypes.PlatformWorkflowTemplate, idOf func(string) string, source, location string) wftypes.WorkflowTemplate {
	var graph wftypes.WorkflowGraph
	if err := templates.UnmarshalGraph(pt.Data, &graph); err != nil {
		logging.InfraEvent(
			context.Background(),
			slog.LevelWarn,
			"workflow.template.corrupt_graph",
			slog.String("template_id", pt.ID),
			slog.String("source", source),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, location),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
	}
	return wftypes.WorkflowTemplate{
		ID:          idOf(pt.ID),
		Name:        pt.Name,
		Description: pt.Description,
		Icon:        pt.Icon,
		Tags:        pt.Tags,
		Trigger:     pt.Trigger,
		Nodes:       graph.Nodes,
		Edges:       graph.Edges,
		CreatedAt:   pt.CreatedAt,
		UpdatedAt:   pt.UpdatedAt,
	}
}

func platformWorkflowToCanvasTemplate(pt wftypes.PlatformWorkflowTemplate) wftypes.WorkflowTemplate {
	return workflowToCanvasTemplate(pt, platformWorkflowTemplateID, "platform", "workflow.template.platformWorkflowToCanvasTemplate")
}

func tenantWorkflowToCanvasTemplate(tt wftypes.TenantWorkflowTemplate) wftypes.WorkflowTemplate {
	return workflowToCanvasTemplate(tt.PlatformWorkflowTemplate, tenantWorkflowTemplateID, "tenant", "workflow.template.tenantWorkflowToCanvasTemplate")
}
