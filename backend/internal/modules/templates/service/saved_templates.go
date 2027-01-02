package service

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxSavedTemplateTitle    = 120
	maxSavedTemplateDesc     = 500
	maxSavedTemplateCategory = 80
	maxSavedTemplatePayload  = 64 * 1024
	maxSavedTemplateImport   = 100
	maxSavedTemplateDepth    = 16
)

var forbiddenSharedKeyRE = regexp.MustCompile(`(?i)(password|passphrase|secret|token|api_?key|private_key|credential|card_number|credit_card|iban|swift|bic|ssn|national_id|passport)`)

// SavedTemplates implements types.SavedTemplateService.
type SavedTemplates struct {
	store *repository.SavedTemplateStore
	authz plugincaps.AuthorizationPort
	users plugincaps.CRUDPort
}

// NewSavedTemplates constructs a SavedTemplates service.
func NewSavedTemplates(store *repository.SavedTemplateStore, authz plugincaps.AuthorizationPort) *SavedTemplates {
	return &SavedTemplates{store: store, authz: authz}
}

// WithUsers attaches the CRUD port used to resolve human-readable author names.
func (s *SavedTemplates) WithUsers(users plugincaps.CRUDPort) *SavedTemplates {
	s.users = users
	return s
}

func (s *SavedTemplates) callerDisplayName(ctx context.Context, userID string) string {
	if s.users == nil || strings.TrimSpace(userID) == "" {
		return ""
	}
	user, err := s.users.Get(ctx, "User", userID)
	if err != nil || user == nil {
		return ""
	}
	if name := strings.TrimSpace(conv.AsString(user["full_name"])); name != "" {
		return name
	}
	return strings.TrimSpace(conv.AsString(user["email"]))
}

func requireCompanyScope(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.IsCustomer() {
		return scope, apperr.Forbidden("saved templates are unavailable in the customer portal")
	}
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return scope, apperr.Forbidden("saved templates require a company scope")
	}
	if strings.TrimSpace(scope.UserID) == "" {
		return scope, apperr.Unauthorized("not authenticated")
	}
	return scope, nil
}

func normalizeSavedTemplate(req types.SaveSavedTemplateRequest) (types.SaveSavedTemplateRequest, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.SurfaceKey = strings.TrimSpace(req.SurfaceKey)
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Category = strings.TrimSpace(req.Category)
	req.Visibility = strings.ToLower(strings.TrimSpace(req.Visibility))
	if req.Visibility == "" {
		req.Visibility = types.SavedTemplatePrivate
	}
	if req.Visibility != types.SavedTemplatePrivate && req.Visibility != types.SavedTemplateCompany {
		return req, apperr.Validation("visibility must be 'private' or 'company'")
	}
	if req.SurfaceKey == "" {
		return req, apperr.Validation("surface_key is required")
	}
	if req.Title == "" {
		return req, apperr.Validation("title is required")
	}
	if utf8.RuneCountInString(req.Title) > maxSavedTemplateTitle {
		return req, apperr.Validation("title must be at most 120 characters")
	}
	if utf8.RuneCountInString(req.Description) > maxSavedTemplateDesc {
		return req, apperr.Validation("description must be at most 500 characters")
	}
	if utf8.RuneCountInString(req.Category) > maxSavedTemplateCategory {
		return req, apperr.Validation("category must be at most 80 characters")
	}
	if req.Payload == nil {
		req.Payload = map[string]any{}
	}
	raw, err := json.Marshal(req.Payload)
	if err != nil {
		return req, apperr.Validation("payload must be valid JSON")
	}
	if len(raw) > maxSavedTemplatePayload {
		return req, apperr.Validation("template payload exceeds 64 KiB limit")
	}
	if req.Visibility == types.SavedTemplateCompany {
		// Unmarshal the marshaled JSON so nested maps, slices, and typed structs
		// are all traversed uniformly.
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return req, apperr.Validation("payload must be valid JSON")
		}
		if key, err := findForbiddenSharedKey(decoded, 0); err != nil {
			return req, err
		} else if key != "" {
			return req, apperr.Validation("company-shared templates cannot store sensitive field " + key)
		}
	}
	return req, nil
}

func findForbiddenSharedKey(v any, depth int) (string, error) {
	if depth > maxSavedTemplateDepth {
		return "", apperr.Validation("template payload nesting exceeds maximum depth")
	}
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			if forbiddenSharedKeyRE.MatchString(k) {
				return k, nil
			}
			if key, err := findForbiddenSharedKey(child, depth+1); err != nil || key != "" {
				return key, err
			}
		}
	case []any:
		for _, child := range node {
			if key, err := findForbiddenSharedKey(child, depth+1); err != nil || key != "" {
				return key, err
			}
		}
	}
	return "", nil
}

func (s *SavedTemplates) canEditTemplate(ctx context.Context, scope tenant.Scope, existing *types.SavedTemplate, action string) error {
	if existing.CreatedByID == scope.UserID {
		return nil
	}
	if existing.Visibility == types.SavedTemplatePrivate {
		return apperr.NotFound("SavedTemplate", existing.ID)
	}
	if s.authz == nil {
		return apperr.Forbidden("only the author or a template editor may change this shared template")
	}
	return s.authz.CheckPermission(ctx, "template", action)
}

func (s *SavedTemplates) ListSavedTemplates(ctx context.Context, surfaceKey string) ([]types.SavedTemplate, error) {
	scope, err := requireCompanyScope(ctx)
	if err != nil {
		return nil, err
	}
	return s.store.List(ctx, scope, strings.TrimSpace(surfaceKey))
}

func (s *SavedTemplates) SaveSavedTemplate(ctx context.Context, req types.SaveSavedTemplateRequest) (*types.SavedTemplate, error) {
	scope, err := requireCompanyScope(ctx)
	if err != nil {
		return nil, err
	}
	req, err = normalizeSavedTemplate(req)
	if err != nil {
		return nil, err
	}
	if req.ID != "" {
		existing, err := s.store.Get(ctx, scope, req.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, apperr.NotFound("SavedTemplate", req.ID)
		}
		if err := s.canEditTemplate(ctx, scope, existing, plugincaps.ActionEdit); err != nil {
			return nil, err
		}
		return s.store.Update(ctx, scope, existing.ID, req.ExpectedVersion, req)
	}
	// Any authenticated company member may save or share non-sensitive presets;
	// editing or deleting someone else's shared template requires template:edit / template:delete.
	return s.store.Create(ctx, scope, s.callerDisplayName(ctx, scope.UserID), req)
}

func (s *SavedTemplates) DeleteSavedTemplate(ctx context.Context, id string) error {
	scope, err := requireCompanyScope(ctx)
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return apperr.Validation("template id is required")
	}
	existing, err := s.store.Get(ctx, scope, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return apperr.NotFound("SavedTemplate", id)
	}
	if err := s.canEditTemplate(ctx, scope, existing, plugincaps.ActionDelete); err != nil {
		return err
	}
	return s.store.SoftDelete(ctx, scope, id)
}

func (s *SavedTemplates) ImportSavedTemplates(ctx context.Context, req types.ImportSavedTemplatesRequest) ([]types.SavedTemplate, error) {
	scope, err := requireCompanyScope(ctx)
	if err != nil {
		return nil, err
	}
	if len(req.Items) > maxSavedTemplateImport {
		return nil, apperr.Validation("import at most 100 templates at a time")
	}
	out := make([]types.SavedTemplate, 0, len(req.Items))
	for _, rawItem := range req.Items {
		item, err := normalizeSavedTemplate(rawItem)
		if err != nil {
			return nil, err
		}
		// Avoid creating duplicates when the user re-runs import for the same surface & title.
		existing, err := s.store.FindBySurfaceAndTitle(ctx, scope, item.SurfaceKey, item.Title, item.Visibility)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			out = append(out, *existing)
			continue
		}
		item.ID = ""
		created, err := s.store.Create(ctx, scope, s.callerDisplayName(ctx, scope.UserID), item)
		if err != nil {
			return nil, err
		}
		out = append(out, *created)
	}
	return out, nil
}
