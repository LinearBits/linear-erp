package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Repository implements types.Repository for company API keys.
type Repository struct {
	postgres.RepoBase
}

// NewRepository creates a new API key repository.
func NewRepository(pool db.Pool) *Repository {
	return &Repository{RepoBase: postgres.RepoBase{Pool: pool}}
}

// Insert persists a fully-populated API key record. Key generation and hashing
// are performed by the service before this call; the repository only ever stores
// the hashed record.
func (r *Repository) Insert(ctx context.Context, key *types.APIKey) error {
	const q = `INSERT INTO company_api_keys
		(id, company_id, tenant_id, name, key_hash, key_prefix, scopes, expires_at, created_by, created_at, updated_at, rate_limit_per_min)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	_, err := r.Querier(ctx).Exec(ctx, q,
		key.ID, key.CompanyID, key.TenantID,
		key.Name, key.KeyHash, key.KeyPrefix, key.Scopes, key.ExpiresAt,
		key.CreatedBy, key.CreatedAt, key.UpdatedAt, key.RateLimitPerMin,
	)
	if err != nil {
		return fmt.Errorf("create api key: %w", err)
	}
	return nil
}

// CompanyInTenant reports whether the company exists in the tenant.
func (r *Repository) CompanyInTenant(ctx context.Context, companyID, tenantID string) (bool, error) {
	ctx = r.ReadCtx(ctx)
	var ok bool
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM companies WHERE id = $1 AND tenant_id::text = $2 AND deleted_at IS NULL)`,
		companyID, tenantID,
	).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check api key company: %w", err)
	}
	return ok, nil
}

// ListByCompany returns API keys for a company (without hashes).
func (r *Repository) ListByCompany(ctx context.Context, companyID string) ([]types.APIKey, error) {
	ctx = r.ReadCtx(ctx)
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.APIKey, error) {
		return r.selectCompanyKeys(ctx, companyID, types.ListFilter{Size: limit, Offset: offset})
	})
}

func (r *Repository) ListPage(ctx context.Context, companyID string, filter types.ListFilter) (types.ListPage, error) {
	ctx = r.ReadCtx(ctx)
	size := int(filter.Size)
	filter.Size++
	keys, err := r.selectCompanyKeys(ctx, companyID, filter)
	if err != nil {
		return types.ListPage{}, err
	}
	hasMore := len(keys) > size
	if hasMore {
		keys = keys[:size]
	}
	return types.ListPage{Items: keys, HasMore: hasMore}, nil
}

func (r *Repository) selectCompanyKeys(ctx context.Context, companyID string, filter types.ListFilter) ([]types.APIKey, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT id, company_id, COALESCE(tenant_id::text,''), name, key_prefix, COALESCE(scopes, '{}'),
		expires_at, last_used_at, created_by, created_at, updated_at, rate_limit_per_min
		FROM company_api_keys
		WHERE company_id = $1 AND deleted_at IS NULL
		  AND ($2 = '' OR strpos(lower(name), lower($2)) > 0 OR strpos(lower(key_prefix), lower($2)) > 0)`
	args := []any{companyID, filter.Query}
	switch filter.Status {
	case "active":
		q += ` AND (expires_at IS NULL OR expires_at > NOW())`
	case "expired":
		q += ` AND expires_at <= NOW()`
	}
	q, args = postgres.AppendTenantFilter(q, args, scope.TenantID)
	q += ` ORDER BY created_at DESC, id`
	paged, pageArgs := pagination.AppendLimitOffset(q, args, filter.Size, filter.Offset)
	rows, err := r.Querier(ctx).Query(ctx, paged, pageArgs...)
	if err != nil {
		return nil, fmt.Errorf("list api keys by company: %w", err)
	}
	defer rows.Close()

	keys := []types.APIKey{}
	for rows.Next() {
		var k types.APIKey
		if err := rows.Scan(
			&k.ID, &k.CompanyID, &k.TenantID, &k.Name, &k.KeyPrefix, &k.Scopes,
			&k.ExpiresAt, &k.LastUsedAt, &k.CreatedBy, &k.CreatedAt, &k.UpdatedAt, &k.RateLimitPerMin,
		); err != nil {
			return nil, fmt.Errorf("scan api key row: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// Delete soft-deletes an API key, checking both id and companyID.
func (r *Repository) Delete(ctx context.Context, id, companyID string) error {
	scope := tenant.FromContext(ctx)

	q := `UPDATE company_api_keys SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL`
	args := []any{id, companyID}
	q, args = postgres.AppendTenantFilter(q, args, scope.TenantID)

	tag, err := r.Querier(ctx).Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("delete api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("api key", id)
	}
	return nil
}

// WithAudit implements types.Repository.
func (r *Repository) WithAudit(ctx context.Context, change func(ctx context.Context) (*audit.Entry, error)) error {
	return postgres.WithAudit(ctx, r.Pool, change)
}

// Lock implements types.Repository.
func (r *Repository) Lock(ctx context.Context, id, companyID string) (*types.APIKey, error) {
	q := `SELECT id, company_id, tenant_id::text, name, key_prefix, COALESCE(scopes, '{}'), expires_at, created_by, rate_limit_per_min
		FROM company_api_keys
		WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL`
	args := []any{id, companyID}
	q, args = postgres.AppendTenantFilter(q, args, tenant.FromContext(ctx).TenantID)

	var k types.APIKey
	err := r.Querier(ctx).QueryRow(ctx, q+` FOR UPDATE`, args...).Scan(
		&k.ID, &k.CompanyID, &k.TenantID, &k.Name, &k.KeyPrefix, &k.Scopes, &k.ExpiresAt, &k.CreatedBy, &k.RateLimitPerMin)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("api key", id)
	}
	if err != nil {
		return nil, fmt.Errorf("lock api key: %w", err)
	}
	return &k, nil
}

// Scopes returns the scopes of an existing key of the company.
func (r *Repository) Scopes(ctx context.Context, id, companyID string) ([]string, error) {
	q := `SELECT COALESCE(scopes, '{}') FROM company_api_keys
		WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL`
	args := []any{id, companyID}
	q, args = postgres.AppendTenantFilter(q, args, tenant.FromContext(ctx).TenantID)

	var scopes []string
	err := r.Querier(ctx).QueryRow(ctx, q, args...).Scan(&scopes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("api key", id)
	}
	if err != nil {
		return nil, fmt.Errorf("read api key scopes: %w", err)
	}
	return scopes, nil
}

// UpdateHash rotates the stored hash/prefix for an existing key. The new raw key
// is generated and hashed by the service; the repository only persists the result.
func (r *Repository) UpdateHash(ctx context.Context, id, companyID, keyHash, keyPrefix, rolledBy string) error {
	if keyHash == "" || keyPrefix == "" || rolledBy == "" {
		return fmt.Errorf("api key: hash, prefix and roller must be non-empty")
	}
	scope := tenant.FromContext(ctx)

	q := `UPDATE company_api_keys
		SET key_hash = $1, key_prefix = $2, created_by = $5, updated_at = NOW()
		WHERE id = $3 AND company_id = $4 AND deleted_at IS NULL
		  AND (expires_at IS NULL OR expires_at > NOW())`
	args := []any{keyHash, keyPrefix, id, companyID, rolledBy}
	q, args = postgres.AppendTenantFilter(q, args, scope.TenantID)

	tag, err := r.Querier(ctx).Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("roll api key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("api key", id)
	}
	return nil
}

// Verify hashes the raw key, looks it up, and returns the key record if valid.
// Returns nil (no error) when the key is not found, and an error when the key
// has expired.
//
// APIKeyMiddleware calls this before any tenant is known -- discovering the
// tenant IS the point of this lookup -- so it bypasses the FORCE ROW LEVEL
// SECURITY on company_api_keys. The key_hash match is itself the credential (same trust model as an
// invitation or share token), so bypassing here is safe: the caller only
// gets scope information back for a hash they can already prove they hold.
func (r *Repository) Verify(ctx context.Context, rawKey string) (*types.APIKey, error) {
	ctx = tenant.BypassContext(ctx)
	// Verify on the primary: a replica lags revocations, so a just-deleted key
	// would keep authenticating for the replication delay.
	h := types.HashKey(rawKey)

	// Reject keys whose creator, company, or tenant is no longer active.
	q := `SELECT k.id, k.company_id, COALESCE(k.tenant_id::text,''), k.name, k.key_prefix, COALESCE(k.scopes, '{}'),
		k.expires_at, k.last_used_at, k.created_by, k.created_at, k.updated_at, k.rate_limit_per_min
		FROM company_api_keys k
		JOIN workspace_members u ON u.id = k.created_by
		JOIN companies c ON c.id = k.company_id AND c.tenant_id = k.tenant_id
		JOIN tenants t ON t.id = k.tenant_id
		WHERE k.key_hash = $1 AND k.deleted_at IS NULL
		  AND u.deleted_at IS NULL AND ` + identity.UsableAccountSQL("u") + `
		  AND c.deleted_at IS NULL AND COALESCE(c.is_active, TRUE) AND NOT COALESCE(c.archived, FALSE)
		  AND t.deleted_at IS NULL AND COALESCE(t.is_active, TRUE) AND NOT COALESCE(t.archived, FALSE)`

	var k types.APIKey
	err := r.Querier(ctx).QueryRow(ctx, q, h).Scan(
		&k.ID, &k.CompanyID, &k.TenantID, &k.Name, &k.KeyPrefix, &k.Scopes,
		&k.ExpiresAt, &k.LastUsedAt, &k.CreatedBy, &k.CreatedAt, &k.UpdatedAt, &k.RateLimitPerMin,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("verify api key: %w", err)
	}
	// Enforce hard expiry — reject expired keys immediately.
	if k.IsExpired() {
		return nil, fmt.Errorf("api key has expired")
	}

	// Update last_used_at (fire-and-forget, best effort). Throttle the write so a
	// heavily-used key does not trigger a row UPDATE on every request: only stamp
	// when the previous value is missing or older than 1 minute. This bounds WAL /
	// table bloat and hot-row lock contention while keeping last_used_at fresh
	// enough for usage tracking. Route the write to the primary (not read replica).
	_, err = r.Querier(ctx).Exec(ctx,
		`UPDATE company_api_keys SET last_used_at = NOW()
		 WHERE id = $1
		   AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '1 minute')`, k.ID)
	if err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"apikeys.last_used_at_update_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "apikeys.repository.Verify"),
			slog.String(logging.FieldFailureStep, "update_last_used_at"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("key_id", k.ID),
		)
	}

	return &k, nil
}

var _ types.Repository = (*Repository)(nil)
