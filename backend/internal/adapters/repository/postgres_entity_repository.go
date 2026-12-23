package repository

import (
	"context"
	"fmt"
	"regexp"
	"time"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	// safeColumn and safeTableName restrict identifiers used in dynamic SQL. Do not relax;
	// only alphanumeric and underscore are allowed to prevent SQL injection.
	safeColumn    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	safeTableName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

	listQueryTimeout = 30 * time.Second
)

type PostgresEntityRepository struct {
	db             db.Pool
	tableColsCache tableColumnCache
	queryEngine    *QueryEngine
	mayCreateWith  func(ctx context.Context, entityKey, field string) bool
}

// JSONB containment filters on metadata/raw_payload columns rely on GIN indexes
// created with jsonb_path_ops (the *_metadata_gin indexes of db/migrations/471_erp_baseline.sql).
// Keep filter paths aligned with those indexes for predictable list performance.

func NewPostgresEntityRepository(pool db.Pool) *PostgresEntityRepository {
	repo := &PostgresEntityRepository{
		db: pool,
	}
	repo.queryEngine = NewQueryEngine(repo)
	return repo
}

// QueryAnalytical performs complex grouping and aggregation queries using the QueryEngine.
func (r *PostgresEntityRepository) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	ctx = r.readCtx(ctx)
	return r.queryEngine.Query(ctx, entity, opts, filters, groupBy, aggregations)
}

// querier returns the active pgx.Tx if one is present in context, otherwise
// the connection pool. This enables transparent transaction participation when
// the repository is called inside a TxManager.WithTx block.
func (r *PostgresEntityRepository) querier(ctx context.Context) db.DBTX {
	return typedrepo.Querier(ctx, r.db)
}

// readCtx marks ctx for read-replica routing when the pool is a ReadWritePool.
func (r *PostgresEntityRepository) readCtx(ctx context.Context) context.Context {
	return db.WithReadOnly(ctx)
}

func withListQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, listQueryTimeout)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (r *PostgresEntityRepository) resolveTable(entity string) (string, error) {
	key := entitypolicy.NormalizeEntity(entity)
	schema, t, ok := entityregistry.GetTableRef(key)
	if !ok {
		return "", apperr.BadRequest(fmt.Sprintf("unsupported entity: %s", entity))
	}
	if !safeTableName.MatchString(t) {
		return "", fmt.Errorf("invalid table name for entity: %s", entity)
	}
	if schema != "" && schema != "public" {
		if !safeTableName.MatchString(schema) {
			return "", fmt.Errorf("invalid schema name for entity: %s", entity)
		}
		return schema + "." + t, nil
	}
	return t, nil
}

// resolveReadTable is what reads of entity select from: its table, or for the
// audit log the view that also holds the entries moved to the archive.
func (r *PostgresEntityRepository) resolveReadTable(entity string) (string, error) {
	table, err := r.resolveTable(entity)
	if err == nil && entitypolicy.NormalizeEntity(entity) == "auditlog" {
		return "audit_log_history", nil
	}
	return table, err
}

type offsetPagination struct {
	limit  int32
	offset int32
}

func normalizeOffsetPagination(limit, offset int32) (offsetPagination, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	if offset > 100000 {
		return offsetPagination{}, apperr.BadRequest("offset exceeds 100000; use cursor pagination or narrower filters")
	}
	return offsetPagination{limit: limit, offset: offset}, nil
}

func initialResultCapacity(limit int32) int {
	if limit <= 0 {
		return 0
	}
	if limit > 1000 {
		return 1000
	}
	return int(limit)
}

// normalizeEntityKey aligns entity name handling with HTTP/registry normalization.
func normalizeEntityKey(entity string) string {
	return entitypolicy.NormalizeEntity(entity)
}

// normalizeAndScopeEntityFilters applies tenant/company enforcement.
// Call this (or use compileEntityFilterQuery) before building dynamic SQL for list/count paths.
func normalizeAndScopeEntityFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	// Clone first to avoid mutating the caller's map (e.g. during retries or parallel use).
	out := make(map[string]any, len(filters))
	for k, v := range filters {
		out[k] = v
	}
	return tenant.EnforceTenantScope(ctx, entity, out)
}
