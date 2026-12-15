package types

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Document categories: each prints one kind of stored document.
const (
	CategoryInvoice       = "invoice"
	CategoryQuotation     = "quotation"
	CategorySalesOrder    = "sales_order"
	CategoryPurchaseOrder = "purchase_order"
)

// Template is a company's layout for one kind of printed document.
type Template struct {
	ID          string     `json:"id"                    db:"id"`
	TenantID    string     `json:"tenant_id"             db:"tenant_id"`
	CompanyID   string     `json:"company_id"            db:"company_id"`
	Name        string     `json:"name"                  db:"name"`
	Category    string     `json:"category"              db:"category"`
	Description string     `json:"description"           db:"description"`
	Content     string     `json:"content"               db:"content"`
	IsActive    bool       `json:"is_active"             db:"is_active"`
	IsDefault   bool       `json:"is_default"            db:"is_default"`
	CreatedAt   time.Time  `json:"created_at"            db:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"            db:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"  db:"deleted_at"`
}

// RenderDocumentRequest prints a stored document: the company's default
// template for the category (or TemplateID, one of its templates of that
// category), else the standard layout.
type RenderDocumentRequest struct {
	Category   string `json:"category"`
	EntityID   string `json:"entity_id"`
	TemplateID string `json:"template_id,omitempty"`
}

// RenderedDocument is a printable HTML document.
type RenderedDocument struct {
	HTML       string `json:"html"`
	TemplateID string `json:"template_id,omitempty"` // empty: the standard layout
}

// Service is the templates module: printing documents with a company's
// templates.
type Service interface {
	crud.Service

	// RenderDocument prints a stored document the caller may view.
	RenderDocument(ctx context.Context, req RenderDocumentRequest) (*RenderedDocument, error)
	// StandardTemplate is the standard layout a company template starts from.
	StandardTemplate() string
	// PreviewContent renders unsaved content with a sample document of the
	// category and the company's partials.
	PreviewContent(ctx context.Context, category, content string) (*RenderedDocument, error)
	// ValidateContent checks a template's syntax and that it writes nothing
	// unescaped.
	ValidateContent(content string) error

	// ListPartials returns the partials of the caller's company.
	ListPartials(ctx context.Context, tenantID, companyID string) ([]templateengine.TemplatePartial, error)
	// UpsertPartial creates or updates a partial of the caller's company.
	UpsertPartial(ctx context.Context, partial templateengine.TemplatePartial) error
}

// Repository handles database operations for templates and partials.
type Repository interface {
	GetByID(ctx context.Context, id string) (*Template, error)
	GetDefault(ctx context.Context, tenantID, companyID, category string) (*Template, error)

	ListPartials(ctx context.Context, tenantID, companyID string) ([]templateengine.TemplatePartial, error)
	UpsertPartial(ctx context.Context, partial templateengine.TemplatePartial) error
}
