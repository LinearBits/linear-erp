package workflow

import (
	"context"
	"strings"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func templateMatchesTag(t wftypes.WorkflowTemplate, tag string) bool {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return true
	}
	for _, tg := range t.Tags {
		if tg == tag || strings.HasPrefix(tg, tag+":") {
			return true
		}
	}
	return false
}

func (s *Service) ListTemplates(ctx context.Context, tag string) ([]wftypes.WorkflowTemplate, error) {
	// Platform, team and saved canvas templates.
	resolved, err := s.ListResolvedWorkflowTemplates(ctx)
	if err != nil {
		return nil, err
	}
	return mergeTemplateGallery(resolved, builtinTemplates(), tag), nil
}

// mergeTemplateGallery lists the organization's templates first, then the
// built-in starters, de-duplicated by id and filtered by tag. The built-ins
// are always offered: a team adding one template must not hide the whole
// built-in gallery.
func mergeTemplateGallery(resolved, builtins []wftypes.WorkflowTemplate, tag string) []wftypes.WorkflowTemplate {
	tag = strings.TrimSpace(tag)
	out := make([]wftypes.WorkflowTemplate, 0, len(resolved)+len(builtins))
	seen := make(map[string]bool, len(resolved)+len(builtins))
	for _, group := range [][]wftypes.WorkflowTemplate{resolved, builtins} {
		for _, t := range group {
			if seen[t.ID] || !templateMatchesTag(t, tag) {
				continue
			}
			seen[t.ID] = true
			out = append(out, t)
		}
	}
	return out
}

// Id prefixes of the platform and team starter templates in the gallery.
const (
	platformWorkflowTemplatePrefix = "platform-wf:"
	tenantWorkflowTemplatePrefix   = "tenant-wf:"
)

// GetTemplate returns a single template by id. It resolves every id the
// gallery lists: built-ins, platform and team starters, and saved canvas
// templates.
func (s *Service) GetTemplate(ctx context.Context, id string) (*wftypes.WorkflowTemplate, error) {
	if t := builtinTemplateByID(id); t != nil {
		return t, nil
	}
	if strings.HasPrefix(id, platformWorkflowTemplatePrefix) || strings.HasPrefix(id, tenantWorkflowTemplatePrefix) {
		resolved, err := s.ListResolvedWorkflowTemplates(ctx)
		if err != nil {
			return nil, err
		}
		for i := range resolved {
			if resolved[i].ID == id {
				return &resolved[i], nil
			}
		}
		return nil, errNotFound
	}
	return s.repo.GetTemplate(ctx, id)
}

// validateTemplateGraph applies the workflow save rules to a template, so the
// gallery never offers a graph that cannot be instantiated.
func (s *Service) validateTemplateGraph(ctx context.Context, t *wftypes.WorkflowTemplate) error {
	trigger := t.Trigger
	if trigger == "" {
		trigger = wftypes.TriggerManual
	}
	return s.workflowSvc().ValidateWorkflowDefinition(ctx, &wftypes.Workflow{
		Trigger: trigger, Nodes: t.Nodes, Edges: t.Edges,
	})
}

// templateFromRequest maps a wftypes.CreateTemplateRequest plus scope/timestamp into a
// persistable wftypes.WorkflowTemplate. Pure (no I/O) so it is unit-testable without a
// database. Nodes/edges are normalized to non-nil slices so the graph JSONB is
// always well-formed.
func templateFromRequest(req wftypes.CreateTemplateRequest, scope tenant.Scope, id string, now time.Time) *wftypes.WorkflowTemplate {
	return &wftypes.WorkflowTemplate{
		ID:          id,
		Name:        req.Name,
		Description: req.Description,
		Icon:        req.Icon,
		Tags:        req.Tags,
		Trigger:     req.Trigger,
		Nodes:       orEmptyNodes(req.Nodes),
		Edges:       orEmptyEdges(req.Edges),
		View:        req.View,
		TenantID:    scope.TenantID,
		CompanyID:   scope.CompanyID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// CreateTemplate persists a new tenant-scoped reusable template from a posted
// graph. ID and timestamps are generated; tenant/company are taken from context.
// The graph is validated like a workflow save and stored as the data JSONB.
func (s *Service) CreateTemplate(ctx context.Context, req wftypes.CreateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	scope := tenant.FromContext(ctx)
	t := templateFromRequest(req, scope, uuid.New().String(), time.Now())
	if err := s.validateTemplateGraph(ctx, t); err != nil {
		return nil, err
	}
	if err := s.repo.CreateTemplate(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func applyTemplateRequest(t *wftypes.WorkflowTemplate, req wftypes.UpdateTemplateRequest, now time.Time) {
	t.Name = req.Name
	t.Description = req.Description
	t.Icon = req.Icon
	t.Tags = req.Tags
	if req.Trigger != "" {
		t.Trigger = req.Trigger
	}
	t.Nodes = orEmptyNodes(req.Nodes)
	t.Edges = orEmptyEdges(req.Edges)
	if req.View != nil {
		t.View = req.View
	}
	t.UpdatedAt = now
}

// UpdateTemplate updates a persisted tenant workflow template.
func (s *Service) UpdateTemplate(ctx context.Context, id string, req wftypes.UpdateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	if builtinTemplateByID(id) != nil {
		return nil, apperr.BadRequest("built-in templates cannot be modified")
	}
	if req.Name == "" {
		return nil, apperr.BadRequest("name is required")
	}
	existing, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	applyTemplateRequest(existing, req, time.Now())
	if err := s.validateTemplateGraph(ctx, existing); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateTemplate(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// DeleteTemplate soft-deletes a tenant workflow template.
func (s *Service) DeleteTemplate(ctx context.Context, id string) error {
	if builtinTemplateByID(id) != nil {
		return apperr.BadRequest("built-in templates cannot be deleted")
	}
	return s.repo.DeleteTemplate(ctx, id)
}

func workflowRequestFromCanvasTemplate(tpl *wftypes.WorkflowTemplate, req wftypes.InstantiateTemplateRequest) wftypes.CreateWorkflowRequest {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = tpl.Name
	}
	tags := append([]string{}, tpl.Tags...)
	tags = append(tags, "from-template:"+tpl.ID)
	enabled := req.Enabled
	return wftypes.CreateWorkflowRequest{
		Name:        name,
		Description: tpl.Description,
		Trigger:     tpl.Trigger,
		Kind:        "automation",
		Status:      "draft",
		Tags:        normalizeWorkflowTags(tags),
		Enabled:     &enabled,
		Nodes:       orEmptyNodes(tpl.Nodes),
		Edges:       orEmptyEdges(tpl.Edges),
		View:        tpl.View,
	}
}

// installedBuiltin is a built-in template in the installer's language, with
// the values they chose.
func installedBuiltin(source *wftypes.WorkflowTemplate, req wftypes.InstantiateTemplateRequest) (*wftypes.WorkflowTemplate, error) {
	values, err := templateSettingValues(source.Settings, req.Settings)
	if err != nil {
		return nil, err
	}
	return withTemplateSettings(localizedTemplate(source, req.Language), values, req.Language), nil
}

// CreateWorkflowFromCanvasTemplate materializes a new workflow document from
// any template the gallery lists. The workflow is created disabled unless the
// request enables it, in the same write.
func (s *Service) CreateWorkflowFromCanvasTemplate(
	ctx context.Context,
	templateID string,
	req wftypes.InstantiateTemplateRequest,
) (*wftypes.Workflow, error) {
	templateID = strings.TrimSpace(templateID)
	if templateID == "" {
		return nil, apperr.BadRequest("template id is required")
	}
	if source := builtinSource(templateID); source != nil {
		tpl, err := installedBuiltin(source, req)
		if err != nil {
			return nil, err
		}
		return s.CreateWorkflow(ctx, workflowRequestFromCanvasTemplate(tpl, req))
	}
	tpl, err := s.GetTemplate(ctx, templateID)
	if err != nil {
		return nil, err
	}
	if _, err := templateSettingValues(nil, req.Settings); err != nil {
		return nil, err
	}
	return s.CreateWorkflow(ctx, workflowRequestFromCanvasTemplate(tpl, req))
}

// CancelExecution marks a running/submitted execution cancelled. Returns
// whether it transitioned (false if it was already in a terminal state).
