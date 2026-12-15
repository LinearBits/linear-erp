package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type BaseRepository[T any] struct {
	db    db.Pool
	table string
	store *EntityStore
}

var (
	errMissingTenantScope  = errors.New("tenant scope is required")
	errMissingCompanyScope = errors.New("company scope is required")
)

// NewBaseRepository creates a base repository for the given table. table must be a
// constant identifier (e.g. "customers"); it must never be user-controlled to avoid SQL injection.
func NewBaseRepository[T any](pool db.Pool, table string) *BaseRepository[T] {
	return &BaseRepository[T]{
		db:    pool,
		table: table,
		store: NewEntityStore(pool, table, ScopePolicyForTable(table)),
	}
}

func (r *BaseRepository[T]) entityStore() *EntityStore {
	if r.store != nil {
		return r.store
	}
	return NewEntityStore(r.db, r.table, ScopePolicyForTable(r.table))
}

func normalizeTableName(name string) string {
	k := strings.ToLower(strings.TrimSpace(name))
	k = strings.ReplaceAll(k, "_", "")
	return k
}

func (r *BaseRepository[T]) requiresTenantScope() bool {
	return r.entityStore().RequiresTenantScope()
}

// pinsTenant: see the package-level pinsTenant.
func (r *BaseRepository[T]) pinsTenant(tenantID string) bool {
	return pinsTenant(r.table, r.requiresTenantScope(), tenantID)
}

func (r *BaseRepository[T]) requiresCompanyScope() bool {
	return r.entityStore().RequiresCompanyScope()
}

func (r *BaseRepository[T]) ResolveScope(ctx context.Context, tenantID, companyID *string) error {
	return r.entityStore().ResolveScope(ctx, tenantID, companyID)
}

func (r *BaseRepository[T]) injectScopeIntoModel(ctx context.Context, blob []byte) ([]byte, string, string, error) {
	var payload map[string]any
	if err := json.Unmarshal(blob, &payload); err != nil {
		return nil, "", "", err
	}

	prepared, err := r.entityStore().PrepareWritePayload(ctx, payload, EntityWritePayloadOptions{})
	if err != nil {
		return nil, "", "", err
	}

	newBlob, err := json.Marshal(prepared.Payload)
	return newBlob, prepared.TenantID, prepared.CompanyID, err
}

// ListData returns paginated rows without computing total count.

// Count returns total rows for tenant/company scope with optional filters.

// BulkCreate inserts all items in a single multi-row INSERT for better performance.

// BulkUpdate updates all items in a single transaction using a pgx.Batch,
// reducing round-trips compared to per-row individual updates.

// appendSafeFilterClauses adds comparison predicates for list/count queries using the same
// column and operator allowlist as [BaseRepository.Count].

// normalizeInValues coerces filter payloads to a flat list for SQL IN / NOT IN.
