package types

import (
	"context"
	"time"
)

// SavedTemplateVisibility controls whether a saved record form template is
// visible only to its author or to every member of the company workspace.
const (
	SavedTemplatePrivate = "private"
	SavedTemplateCompany = "company"
)

// SavedTemplate is a reusable record form preset stored in erp.saved_templates.
type SavedTemplate struct {
	ID            string         `json:"id"`
	TenantID      string         `json:"tenant_id"`
	CompanyID     string         `json:"company_id"`
	SurfaceKey    string         `json:"surface_key"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Category      string         `json:"category"`
	Payload       map[string]any `json:"payload"`
	Visibility    string         `json:"visibility"`
	Version       int            `json:"version"`
	CreatedByID   string         `json:"created_by_id"`
	CreatedByName string         `json:"created_by_name"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// SaveSavedTemplateRequest creates or updates a saved record form template.
type SaveSavedTemplateRequest struct {
	ID              string         `json:"id,omitempty"`
	SurfaceKey      string         `json:"surface_key"`
	Title           string         `json:"title"`
	Description     string         `json:"description,omitempty"`
	Category        string         `json:"category,omitempty"`
	Payload         map[string]any `json:"payload"`
	Visibility      string         `json:"visibility"`
	ExpectedVersion *int           `json:"expected_version,omitempty"`
}

// ImportSavedTemplatesRequest migrates personal account templates into the
// company template store idempotently.
type ImportSavedTemplatesRequest struct {
	Items []SaveSavedTemplateRequest `json:"items"`
}

// SavedTemplateService manages private and company-shared saved form templates.
type SavedTemplateService interface {
	ListSavedTemplates(ctx context.Context, surfaceKey string) ([]SavedTemplate, error)
	SaveSavedTemplate(ctx context.Context, req SaveSavedTemplateRequest) (*SavedTemplate, error)
	DeleteSavedTemplate(ctx context.Context, id string) error
	ImportSavedTemplates(ctx context.Context, req ImportSavedTemplatesRequest) ([]SavedTemplate, error)
}
