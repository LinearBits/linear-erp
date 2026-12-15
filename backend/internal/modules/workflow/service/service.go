package service

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// TemplateRepository is the persistence surface for three-tier templates and canvas templates.
type TemplateRepository interface {
	ListPlatformLogicTemplates(ctx context.Context) ([]wftypes.PlatformLogicTemplate, error)
	GetPlatformLogicTemplate(ctx context.Context, id string) (*wftypes.PlatformLogicTemplate, error)
	CreatePlatformLogicTemplate(ctx context.Context, t *wftypes.PlatformLogicTemplate) error
	UpdatePlatformLogicTemplate(ctx context.Context, t *wftypes.PlatformLogicTemplate) error
	DeletePlatformLogicTemplate(ctx context.Context, id string) error

	ListPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error)
	GetPlatformWorkflowTemplate(ctx context.Context, id string) (*wftypes.PlatformWorkflowTemplate, error)
	GetPlatformWorkflowTemplateByKey(ctx context.Context, templateKey string) (*wftypes.PlatformWorkflowTemplate, error)
	UpsertPlatformWorkflowTemplate(ctx context.Context, t *wftypes.PlatformWorkflowTemplate) error
	DeletePlatformWorkflowTemplate(ctx context.Context, id string) error

	ListTenantLogicTemplates(ctx context.Context, tenantID string) ([]wftypes.TenantLogicTemplate, error)
	ListTenantWorkflowTemplates(ctx context.Context, tenantID string) ([]wftypes.TenantWorkflowTemplate, error)

	ListTemplates(ctx context.Context, tag string) ([]wftypes.WorkflowTemplate, error)
}

// CatalogRepresentation resolves default representation for a logic key from the catalog.
type CatalogRepresentation func(logicKey string) string

// TemplateService handles platform/tenant template CRUD and starter listing.
type TemplateService struct {
	repo    TemplateRepository
	catalog CatalogRepresentation
	revs    *coderevision.Store
}

// NewTemplateService wires a template service over the repository and optional catalog lookup.
func NewTemplateService(repo TemplateRepository, catalog CatalogRepresentation, revs *coderevision.Store) *TemplateService {
	return &TemplateService{repo: repo, catalog: catalog, revs: revs}
}
