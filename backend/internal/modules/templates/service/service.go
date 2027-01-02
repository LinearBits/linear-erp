package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxPartialName is the length of template_partials.name (varchar(100)).
const maxPartialName = 100

type serviceImpl struct {
	*crud.CompositeService
	deps   pluginkit.ServiceDeps
	repo   types.Repository
	engine templateengine.Engine
}

// NewService is the templates service. A template is saved only for one of
// the document categories, with valid content that writes nothing
// unescaped; saving a default makes it the category's only default.
func NewService(deps pluginkit.ServiceDeps, repo types.Repository, partials *templateengine.PartialRegistry) types.Service {
	s := &serviceImpl{
		deps:   deps,
		repo:   repo,
		engine: templateengine.NewHandlebarsEngine(partials),
	}
	cfg := crud.EntityConfigFor("Template", "templates")
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error { return s.checkTemplate(ctx, "", data) }
	cfg.BeforeUpdate = s.checkTemplate
	s.CompositeService = crud.NewCompositeServiceFromDeps(cfg, deps)
	return s
}

func (s *serviceImpl) crudPort() plugincaps.CRUDPort {
	return s.deps.CRUD
}

func (s *serviceImpl) authz() plugincaps.AuthorizationPort {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry)
}

// checkTemplate validates a template write (merged holds the whole record on
// update) and clears the category's other default when this one becomes it.
func (s *serviceImpl) checkTemplate(ctx context.Context, id string, merged map[string]any) error {
	category := strings.TrimSpace(conv.AsString(merged["category"]))
	if _, ok := documentKinds[category]; !ok {
		return apperr.Validation("category must be one of invoice, quotation, sales_order or purchase_order")
	}
	if strings.TrimSpace(conv.AsString(merged["name"])) == "" {
		return apperr.Validation("name is required")
	}
	if err := s.ValidateContent(conv.AsString(merged["content"])); err != nil {
		return apperr.Validation(err.Error())
	}
	if !conv.ToBool(merged["is_default"]) {
		return nil
	}
	scope := tenant.FromContext(ctx)
	port := s.crudPort()
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		others, _, err := port.List(ctx, "Template", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "category": category, "is_default": true,
		}, pageSize, offset)
		if err != nil {
			return err
		}
		for _, other := range others {
			if otherID := conv.AsString(other["id"]); otherID != id && conv.ToBool(other["is_default"]) {
				former, err := port.Update(ctx, "Template", otherID, map[string]any{"is_default": false})
				if err != nil {
					return err
				}
				// The company's rules decide about the template that takes its place.
				if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Template", otherID, other, former); err != nil {
					return err
				}
			}
		}
		if int32(len(others)) < pageSize {
			break
		}
	}
	return nil
}

// RenderDocument prints a stored document with the company's template for
// its category (or the standard layout). Every value comes from the stored
// document the caller is allowed to view.
func (s *serviceImpl) RenderDocument(ctx context.Context, req types.RenderDocumentRequest) (*types.RenderedDocument, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.serviceImpl.RenderDocument")
	defer span.End()
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Forbidden("printing a document requires a company scope")
	}
	kind, ok := documentKinds[strings.TrimSpace(req.Category)]
	if !ok {
		return nil, apperr.Validation("category must be one of invoice, quotation, sales_order or purchase_order")
	}
	if strings.TrimSpace(req.EntityID) == "" {
		return nil, apperr.Validation("entity_id is required")
	}
	vars, err := s.documentContext(ctx, kind, strings.TrimSpace(req.EntityID))
	if err != nil {
		return nil, err
	}

	content, templateID := templateengine.StandardDocument, ""
	tpl, err := s.companyTemplate(ctx, scope, kind.category, strings.TrimSpace(req.TemplateID))
	if err != nil {
		return nil, err
	}
	if tpl != nil {
		content, templateID = tpl.Content, tpl.ID
	}
	partials, err := s.companyPartials(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	html, err := s.engine.Render(ctx, content, vars, partials)
	if err != nil {
		return nil, apperr.Validation("the template could not be rendered: " + err.Error())
	}
	return &types.RenderedDocument{HTML: html, TemplateID: templateID}, nil
}

// companyTemplate is the template to print with: the named one (the
// company's, of the category, active) or the company's default, or nil for
// the standard layout.
func (s *serviceImpl) companyTemplate(ctx context.Context, scope tenant.Scope, category, id string) (*types.Template, error) {
	if id == "" {
		return s.repo.GetDefault(ctx, scope.TenantID, scope.CompanyID, category)
	}
	tpl, err := s.repo.GetByID(ctx, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if tpl == nil || tpl.CompanyID != scope.CompanyID || tpl.TenantID != scope.TenantID {
		return nil, apperr.NotFound("Template", id)
	}
	if tpl.Category != category || !tpl.IsActive {
		return nil, apperr.Validation(fmt.Sprintf("template %s is not an active %s template", tpl.Name, category))
	}
	return tpl, nil
}

// companyPartials are the company's partials by name; they replace built-in
// partials of the same name.
func (s *serviceImpl) companyPartials(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(companyID) == "" {
		return map[string]string{}, nil
	}
	rows, err := s.repo.ListPartials(ctx, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("load template partials: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, p := range rows {
		out[p.Name] = p.Content
	}
	return out, nil
}

func (s *serviceImpl) StandardTemplate() string { return templateengine.StandardDocument }

// PreviewContent renders content as the designer edits it, with a sample
// document of the category (no stored data is read).
func (s *serviceImpl) PreviewContent(ctx context.Context, category, content string) (*types.RenderedDocument, error) {
	kind, ok := documentKinds[strings.TrimSpace(category)]
	if !ok {
		return nil, apperr.Validation("category must be one of invoice, quotation, sales_order or purchase_order")
	}
	if err := s.ValidateContent(content); err != nil {
		return nil, apperr.Validation(err.Error())
	}
	scope := tenant.FromContext(ctx)
	partials, err := s.companyPartials(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	html, err := s.engine.Render(ctx, content, sampleDocument(kind), partials)
	if err != nil {
		return nil, apperr.Validation("the template could not be rendered: " + err.Error())
	}
	return &types.RenderedDocument{HTML: html}, nil
}

func (s *serviceImpl) ValidateContent(content string) error {
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("content is required")
	}
	return s.engine.Validate(content)
}

func (s *serviceImpl) ListPartials(ctx context.Context, tenantID, companyID string) ([]templateengine.TemplatePartial, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.serviceImpl.ListPartials")
	defer span.End()
	return s.repo.ListPartials(ctx, tenantID, companyID)
}

func (s *serviceImpl) UpsertPartial(ctx context.Context, partial templateengine.TemplatePartial) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.serviceImpl.UpsertPartial")
	defer span.End()
	if partial.TenantID == "" || partial.CompanyID == "" {
		return apperr.Forbidden("saving a partial requires a company scope")
	}
	partial.Name = strings.TrimSpace(partial.Name)
	partial.Description = strings.TrimSpace(partial.Description)
	if partial.Name == "" {
		return apperr.Validation("name is required")
	}
	// The column's own limit: a longer name failed the insert as a server error.
	if utf8.RuneCountInString(partial.Name) > maxPartialName {
		return apperr.Validation(fmt.Sprintf("name is at most %d characters", maxPartialName))
	}
	if err := s.ValidateContent(partial.Content); err != nil {
		return apperr.Validation(err.Error())
	}
	return s.repo.UpsertPartial(ctx, partial)
}
