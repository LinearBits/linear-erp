package entitystore

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DefaultSearchFields are the columns a free-text search matches on when
// neither the caller nor the entity names any.
var DefaultSearchFields = []string{"name", "title", "code", "status", "id"}

// EntityReader provides read-only access to tenant-scoped entities. Use this
// interface when your handler or service only needs to fetch, list, search,
// count, or aggregate data—never create, update, or delete. Dependencies on
// EntityReader improve testability by allowing minimal mocks.
type EntityReader interface {
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
	List(
		ctx context.Context,
		entity string,
		filters map[string]any,
		limit, offset int32,
	) ([]map[string]any, int64, error)
	ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error)
	Count(ctx context.Context, entity string, filters map[string]any) (int64, error)
	// ListWithCursor returns items, total count, and remaining count (items after this page). remaining is 0 when unknown.
	ListWithCursor(
		ctx context.Context,
		entity string,
		filters map[string]any,
		limit int32,
		cursor string,
	) (items []map[string]any, total int64, remaining int64, err error)
	// ListForUpdate is like List but uses SELECT ... FOR UPDATE for row locking inside a transaction.
	ListForUpdate(
		ctx context.Context,
		entity string,
		filters map[string]any,
		limit, offset int32,
	) ([]map[string]any, int64, error)
	Search(
		ctx context.Context,
		entity string,
		query string,
		searchFields []string,
		limit int32,
	) ([]map[string]any, error)
	SearchPage(
		ctx context.Context,
		entity string,
		query string,
		searchFields []string,
		limit, offset int32,
	) ([]map[string]any, int64, error)
	SearchPageData(
		ctx context.Context,
		entity string,
		query string,
		searchFields []string,
		limit, offset int32,
	) ([]map[string]any, error)
	SearchCount(ctx context.Context, entity string, query string, searchFields []string) (int64, error)
	// Sum returns COALESCE(SUM(column),0) for the entity table with optional filters (tenant-scoped).
	Sum(ctx context.Context, entity string, column string, filters map[string]any) (float64, error)
	// MaxUpdatedAt returns the latest updated_at for the entity with the given filters (e.g. for ETag/version).
	MaxUpdatedAt(ctx context.Context, entity string, filters map[string]any) (*time.Time, error)
}

// EntityWriter provides create/update/delete operations for tenant-scoped
// entities. Use this interface when your handler or service only needs to
// persist changes (create, update, soft delete, hard delete) without read
// operations. Combine with EntityReader when both read and write are required.
type EntityWriter interface {
	Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
	Delete(ctx context.Context, entity string, id string) (bool, error)
	HardDelete(ctx context.Context, entity string, id string) (bool, error)
}

// EntitySearcher provides advanced query operations with combined
// filters, search, and server-side grouping (QueryEntityPage,
// QueryEntityData, CountEntity). Use this interface when you need the full
// plugincaps.QueryPageParams capabilities: filters + search + groupBy +
// groupBuckets. For simple list/search, EntityReader is sufficient.
type EntitySearcher interface {
	QueryEntityPage(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error)
	QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error
	CountEntity(ctx context.Context, entity string, params plugincaps.QueryPageParams) (int64, error)
	QueryAnalytical(
		ctx context.Context,
		entity string,
		opts plugincaps.Pagination,
		filters map[string]any,
		groupBy []plugincaps.GroupOption,
		aggregations []plugincaps.AggregationOption,
	) ([]map[string]any, error)
}

// EntityArchiver provides archive/restore/void lifecycle operations for
// tenant-scoped entities. Use this interface when your handler or service
// only needs to change entity lifecycle state (archive, restore, void) without
// other read/write operations.
type EntityArchiver interface {
	// Archive sets archived=true, archived_at=NOW(), archived_by_id from context. Returns updated row or error.
	Archive(ctx context.Context, entity string, id string, reason string) (map[string]any, error)
	// Restore sets archived=false and clears archived_at, archived_by_id, archive_reason. Returns updated row or error.
	Restore(ctx context.Context, entity string, id string) (map[string]any, error)
	// Void sets voided_at=NOW(), voided_by_id, void_reason and status to voided/cancelled for transactional entities.
	Void(ctx context.Context, entity string, id string, reason string) (map[string]any, error)
}

// EntityRepository is the primary persistence interface for all tenant-scoped
// entities. It composes EntityReader, EntityWriter, EntitySearcher,
// and EntityArchiver. New code can depend on the smaller interfaces for better
// testability.
type EntityRepository interface {
	EntityReader
	EntityWriter
	EntitySearcher
	EntityArchiver

	// ResolveRegisterHome returns tenant_id and company_id for a register row in the
	// caller's JWT tenant. It does not apply X-Company-ID scope (used to align headers
	// before a normal entity Get).
	ResolveRegisterHome(ctx context.Context, registerID string) (tenantID string, companyID string, err error)
}
