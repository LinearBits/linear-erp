// Package service owns the business logic for company API keys: raw key
// generation and hashing live here so the repository only ever persists the
// already-hashed record (separation of concerns — the repository never sees a
// raw secret it has to derive).
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service is the business-logic surface for company API keys. The HTTP handler
// depends on this interface; key generation/hashing is an implementation detail
// owned here, not in the handler or repository.
type Service interface {
	// Create mints a new API key, persists only the hashed record, and returns
	// the raw key exactly once (it is never stored or recoverable afterwards).
	Create(ctx context.Context, key *types.APIKey) (string, error)
	// Scopes returns the scopes of an existing key of the company.
	Scopes(ctx context.Context, id, companyID string) ([]string, error)
	// Roll rotates an existing key, returning the new raw key once.
	Roll(ctx context.Context, id, companyID string) (string, error)
	ListByCompany(ctx context.Context, companyID string) ([]types.APIKey, error)
	ListPage(ctx context.Context, companyID string, filter types.ListFilter) (types.ListPage, error)
	Delete(ctx context.Context, id, companyID string) error
	Verify(ctx context.Context, rawKey string) (*types.APIKey, error)
}

// DefaultService is the production implementation of Service.
type DefaultService struct {
	repo types.Repository
}

// NewService constructs the API keys service over a repository.
func NewService(repo types.Repository) *DefaultService {
	if repo == nil {
		panic("apikeys: NewService needs a repository")
	}
	return &DefaultService{repo: repo}
}

// generateRawKey creates a raw API key in the format "lb_" + 32 random hex bytes.
func generateRawKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate api key bytes: %w", err)
	}
	return "lb_" + hex.EncodeToString(b), nil
}

func (s *DefaultService) Create(ctx context.Context, key *types.APIKey) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.Create")
	defer span.End()
	if key == nil {
		return "", apperr.Validation("api key is required")
	}
	scope := tenant.FromContext(ctx)

	key.TenantID = strings.TrimSpace(scope.TenantID)
	key.CreatedBy = strings.TrimSpace(scope.UserID)
	key.CompanyID = strings.TrimSpace(key.CompanyID)
	key.Name = strings.TrimSpace(key.Name)
	if key.TenantID == "" {
		return "", apperr.Validation("tenant_id is required")
	}
	if key.CreatedBy == "" {
		return "", apperr.Unauthorized("authenticated user is required to create an API key")
	}
	if key.CompanyID == "" {
		return "", apperr.Validation("company_id is required")
	}
	if key.Name == "" {
		return "", apperr.Validation("name is required")
	}

	// A bad scope list is the caller's mistake (422), not a server failure.
	validated, err := types.ValidateScopes(key.Scopes)
	if err != nil {
		return "", apperr.Validation(err.Error())
	}
	key.Scopes = validated

	// A tenant-wide caller names the company in the URL; it must belong to the
	// key's tenant or the key would be minted dead (or cross-tenant).
	inTenant, err := s.repo.CompanyInTenant(ctx, key.CompanyID, key.TenantID)
	if err != nil {
		return "", err
	}
	if !inTenant {
		return "", apperr.NotFound("company", key.CompanyID)
	}

	rawKey, err := generateRawKey()
	if err != nil {
		return "", err
	}

	key.ID = uuid.New().String()
	key.KeyHash = types.HashKey(rawKey)
	key.KeyPrefix = rawKey[:11] // "lb_" + first 8 hex chars

	now := time.Now()
	key.CreatedAt = now
	key.UpdatedAt = now

	err = s.repo.WithAudit(ctx, func(ctx context.Context) (*audit.Entry, error) {
		if err := s.repo.Insert(ctx, key); err != nil {
			return nil, err
		}
		record := keyRecord(key)
		if err := crud.PublishCreated(tenant.WithRowScope(ctx, record), keyEntity, key.ID, record); err != nil {
			return nil, err
		}
		entry := keyEntry(ctx, key, "create")
		entry.Metadata = keyDetails(key)
		return entry, nil
	})
	if err != nil {
		return "", err
	}
	return rawKey, nil
}

const keyEntity = "ApiKey"

// keyRecord is a key as the company's workflows read it: never the key, its
// hash or how it starts.
func keyRecord(key *types.APIKey) map[string]any {
	return map[string]any{
		"id": key.ID, "tenant_id": key.TenantID, "company_id": key.CompanyID, "name": key.Name,
		"scopes": key.Scopes, "expires_at": key.ExpiresAt, "rate_limit_per_min": key.RateLimitPerMin,
		"created_by": key.CreatedBy, "created_at": key.CreatedAt,
	}
}

func keyEntry(ctx context.Context, key *types.APIKey, action string) *audit.Entry {
	entry := audit.NewEntry(ctx, keyEntity, key.ID, action)
	entry.TenantID, entry.CompanyID = key.TenantID, key.CompanyID
	entry.EntityName = key.Name
	entry.Severity = audit.SeverityHigh
	return &entry
}

// keyDetails is what the audit log keeps of a key: enough to tell which one it
// was and what it could do, never the key or its hash.
func keyDetails(key *types.APIKey) map[string]any {
	details := map[string]any{"name": key.Name, "starts_with": key.KeyPrefix, "scopes": key.Scopes}
	if key.ExpiresAt != nil {
		details["expires_at"] = key.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if key.RateLimitPerMin != nil {
		details["requests_a_minute"] = *key.RateLimitPerMin
	}
	return details
}

func (s *DefaultService) Scopes(ctx context.Context, id, companyID string) ([]string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.Scopes")
	defer span.End()
	id = strings.TrimSpace(id)
	companyID = strings.TrimSpace(companyID)
	if id == "" || companyID == "" {
		return nil, apperr.BadRequest("company_id and key_id are required")
	}
	return s.repo.Scopes(ctx, id, companyID)
}

// Roll rotates the key for a given API key record, returning the new raw key.
func (s *DefaultService) Roll(ctx context.Context, id, companyID string) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.Roll")
	defer span.End()
	id = strings.TrimSpace(id)
	companyID = strings.TrimSpace(companyID)
	if id == "" || companyID == "" {
		return "", apperr.BadRequest("company_id and key_id are required")
	}
	// The key works with its creator's permissions and stops with them; the
	// caller now holds its secret, so the key becomes theirs.
	rolledBy := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if rolledBy == "" {
		return "", apperr.Unauthorized("authenticated user is required to roll an API key")
	}
	rawKey, err := generateRawKey()
	if err != nil {
		return "", err
	}
	newHash := types.HashKey(rawKey)
	newPrefix := rawKey[:11]
	err = s.repo.WithAudit(ctx, func(ctx context.Context) (*audit.Entry, error) {
		old, err := s.repo.Lock(ctx, id, companyID)
		if err != nil {
			return nil, err
		}
		if err := s.repo.UpdateHash(ctx, id, companyID, newHash, newPrefix, rolledBy); err != nil {
			return nil, err
		}
		record := keyRecord(old)
		if err := crud.PublishUpdated(tenant.WithRowScope(ctx, record), keyEntity, old.ID, record, map[string]any{"created_by": rolledBy}); err != nil {
			return nil, err
		}
		entry := keyEntry(ctx, old, "roll")
		entry.Changes = audit.Diff(
			map[string]any{"starts_with": old.KeyPrefix, "works_as_user": old.CreatedBy},
			map[string]any{"starts_with": newPrefix, "works_as_user": rolledBy})
		return entry, nil
	})
	if err != nil {
		return "", err
	}
	return rawKey, nil
}

func (s *DefaultService) ListByCompany(ctx context.Context, companyID string) ([]types.APIKey, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListByCompany")
	defer span.End()
	return s.repo.ListByCompany(ctx, companyID)
}

func (s *DefaultService) ListPage(ctx context.Context, companyID string, filter types.ListFilter) (types.ListPage, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListPage")
	defer span.End()
	return s.repo.ListPage(ctx, companyID, filter)
}

func (s *DefaultService) Delete(ctx context.Context, id, companyID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.Delete")
	defer span.End()
	id = strings.TrimSpace(id)
	companyID = strings.TrimSpace(companyID)
	if id == "" || companyID == "" {
		return apperr.BadRequest("company_id and key_id are required")
	}
	return s.repo.WithAudit(ctx, func(ctx context.Context) (*audit.Entry, error) {
		old, err := s.repo.Lock(ctx, id, companyID)
		if err != nil {
			return nil, err
		}
		if err := s.repo.Delete(ctx, id, companyID); err != nil {
			return nil, err
		}
		record := keyRecord(old)
		if err := crud.PublishDeleted(tenant.WithRowScope(ctx, record), keyEntity, old.ID, record); err != nil {
			return nil, err
		}
		entry := keyEntry(ctx, old, "delete")
		entry.Metadata = keyDetails(old)
		return entry, nil
	})
}

func (s *DefaultService) Verify(ctx context.Context, rawKey string) (*types.APIKey, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.Verify")
	defer span.End()
	return s.repo.Verify(ctx, rawKey)
}

var _ Service = (*DefaultService)(nil)
