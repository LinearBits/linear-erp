package types

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

// APIKey represents a company API key record from the company_api_keys table.
type APIKey struct {
	ID        string   `json:"id"`
	CompanyID string   `json:"company_id"`
	TenantID  string   `json:"tenant_id"`
	Name      string   `json:"name"`
	KeyHash   string   `json:"-"` // never expose hash
	KeyPrefix string   `json:"key_prefix"`
	Scopes    []string `json:"scopes,omitempty"`
	// ExpiresAt is the optional hard expiry time for this key.
	// When set and in the past, Verify returns an expiry error.
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	// RateLimitPerMin is the key's own budget of requests a minute, nil for the
	// server's.
	RateLimitPerMin *int      `json:"rate_limit_per_min,omitempty"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// IsExpired reports whether the key has a non-nil ExpiresAt that is in the past.
func (k *APIKey) IsExpired() bool {
	return k != nil && k.ExpiresAt != nil && time.Now().After(*k.ExpiresAt)
}

// HashKey returns the SHA-256 hex digest of a raw key. It lives on the shared
// types so the service (which generates keys) and the repository (which must
// hash the presented key during Verify) agree on the hashing scheme without
// either depending on the other.
func HashKey(rawKey string) string {
	h := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(h[:])
}

type ListFilter struct {
	Query  string
	Status string
	Size   int32
	Offset int32
}

type ListPage struct {
	Items   []APIKey `json:"items"`
	HasMore bool     `json:"has_more"`
}

// Repository handles persistence for company API keys. It stores and reads
// already-hashed records; raw key generation/hashing is owned by the service.
type Repository interface {
	// Insert persists a fully-populated key record (ID, hash and prefix already set).
	Insert(ctx context.Context, key *APIKey) error
	ListByCompany(ctx context.Context, companyID string) ([]APIKey, error)
	ListPage(ctx context.Context, companyID string, filter ListFilter) (ListPage, error)
	Delete(ctx context.Context, id, companyID string) error
	// Lock reads an existing key of the company and holds its row until the
	// transaction of ctx ends.
	Lock(ctx context.Context, id, companyID string) (*APIKey, error)
	// WithAudit runs change and writes the audit entry it returns in one
	// transaction, so no key exists, rolls or goes without a record of who did it.
	WithAudit(ctx context.Context, change func(ctx context.Context) (*audit.Entry, error)) error
	// Scopes returns the scopes of an existing key of the company.
	Scopes(ctx context.Context, id, companyID string) ([]string, error)
	// UpdateHash rotates the stored hash/prefix for an existing key; rolledBy,
	// who receives the new secret, becomes its creator.
	UpdateHash(ctx context.Context, id, companyID, keyHash, keyPrefix, rolledBy string) error
	Verify(ctx context.Context, rawKey string) (*APIKey, error)
	// CompanyInTenant reports whether the company exists in the tenant.
	CompanyInTenant(ctx context.Context, companyID, tenantID string) (bool, error)
}
