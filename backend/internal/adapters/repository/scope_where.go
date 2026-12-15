package repository

import (
	"encoding/json"

	"github.com/jackc/pgx/v5"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// scopeWhereOpts controls optional predicates appended to the ID-scoped WHERE clause.
type scopeWhereOpts struct {
	// SkipSoftDeleteGuard omits the "AND deleted_at IS NULL" predicate (e.g. for restoring deleted rows).
	SkipSoftDeleteGuard bool
	// IncludeArchivedOrDeleted matches rows where (archived = TRUE OR deleted_at IS NOT NULL).
	// Used by the Restore path.
	IncludeArchivedOrDeleted bool
	IncludeGlobalRows        bool
	// Read marks a by-id read; every other use is a write.
	Read bool
}

// ownTenantRowOnly reports whether a caller's by-id write of the tenant entity
// is held to its own tenant's row. The tenants table has no tenant_id to scope
// by, so the row id is pinned instead, as lists pin it
// (tenant.EnforceTenantScope). A read by id is not pinned here: sign-in reads
// the tenant it is about to enter; the entity API refuses a foreign row itself.
func ownTenantRowOnly(entityKey string, scope tenant.Scope) bool {
	return entityKey == "tenant" && scope.TenantID != "" && !scope.IsSuperAdmin()
}

// buildIDScopeWhere builds a parameterized WHERE clause for a single row identified by id,
// enforcing tenant and company scope from the request context. This eliminates the boilerplate
// duplicated across Get, Update, Delete, Archive, Restore, Void, and HardDelete.
//
// Returns: where clause (without leading "WHERE "), positional args, next parameter index.
func buildIDScopeWhere(entityKey string, id string, scope tenant.Scope, opts scopeWhereOpts) (string, []any, error) {
	behavior := entitypolicy.GetBehavior(entityKey)
	idOpts := typedrepo.IDScopeWhereOptions{
		SkipSoftDeleteGuard:      opts.SkipSoftDeleteGuard,
		IncludeArchivedOrDeleted: opts.IncludeArchivedOrDeleted,
		IncludeGlobalRows:        opts.IncludeGlobalRows,
	}
	if col, owner, ok := tenantlessSetupAdminOwner(entityKey, scope); ok {
		idOpts.OwnerColumn = col
		idOpts.OwnerID = owner
	} else if !opts.Read && ownTenantRowOnly(entityKey, scope) {
		idOpts.OwnerColumn = "id"
		idOpts.OwnerID = scope.TenantID
	}
	return typedrepo.BuildIDScopeWhere(
		id,
		scope,
		typedrepo.EntityScopeBehavior{
			TenantScoped:  behavior.TenantScoped,
			CompanyScoped: behavior.CompanyScoped,
			Global:        behavior.Global,
			// Platform-seeded rows (tenant_id IS NULL) are read by every tenant
			// and written by none: a write stays on the caller's own tenant.
			IncludesNullTenantRows: opts.Read && entitypolicy.IncludesNullTenantRows(entityKey),
			Archivable:             behavior.Archivable,
			SoftDeletable:          entitypolicy.IsSoftDeletable(entityKey),
		},
		idOpts,
	)
}

// scanSingleRowJSON scans a single row_to_json result into a map.
func scanSingleRowJSON(row pgx.Row) (map[string]any, error) {
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// scanSingleEntityRowJSON scans a row and applies entity-specific read normalization.
func scanSingleEntityRowJSON(entityKey string, row pgx.Row) (map[string]any, error) {
	out, err := scanSingleRowJSON(row)
	if err != nil {
		return nil, err
	}
	return out, nil
}
