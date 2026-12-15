package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// platform.crud
// ---------------------------------------------------------------------------

// CRUDPort is the generic data-access capability. Consumers (like the workflow
// module, custom plugins, or AI agents) use this to create, read, update, or
// delete entities neutrally without compile-time imports to the underlying
// Postgres repository.
type CRUDPort interface {
	// Readers
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error)
	Count(ctx context.Context, entity string, filters map[string]any) (int64, error)
	ListWithCursor(ctx context.Context, entity string, filters map[string]any, limit int32, cursor string) (items []map[string]any, total int64, remaining int64, err error)
	ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Search(ctx context.Context, entity string, query string, searchFields []string, limit int32) ([]map[string]any, error)
	SearchPage(ctx context.Context, entity string, query string, searchFields []string, limit, offset int32) ([]map[string]any, int64, error)
	SearchPageData(ctx context.Context, entity string, query string, searchFields []string, limit, offset int32) ([]map[string]any, error)
	SearchCount(ctx context.Context, entity string, query string, searchFields []string) (int64, error)
	Sum(ctx context.Context, entity string, column string, filters map[string]any) (float64, error)
	MaxUpdatedAt(ctx context.Context, entity string, filters map[string]any) (*time.Time, error)

	// Writers
	Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
	Delete(ctx context.Context, entity string, id string) (bool, error)
	HardDelete(ctx context.Context, entity string, id string) (bool, error)

	// Archivers
	Archive(ctx context.Context, entity string, id string, reason string) (map[string]any, error)
	Restore(ctx context.Context, entity string, id string) (map[string]any, error)
	Void(ctx context.Context, entity string, id string, reason string) (map[string]any, error)

	// Searchers
	QueryEntityPage(ctx context.Context, entity string, params QueryPageParams) (QueryPageResult, error)
	QueryEntityData(ctx context.Context, entity string, params QueryPageParams) ([]map[string]any, error)
	CountEntity(ctx context.Context, entity string, params QueryPageParams) (int64, error)
	QueryAnalytical(
		ctx context.Context,
		entity string,
		opts Pagination,
		filters map[string]any,
		groupBy []GroupOption,
		aggregations []AggregationOption,
	) ([]map[string]any, error)
}

// QueryPageParams configures generic list/filter query behaviour for optional
// advanced entity query paths (search + grouping).
type QueryPageParams struct {
	Filters            map[string]any
	Query              string
	SearchFields       []string
	GroupBy            string
	GroupValue         string
	GroupBuckets       bool
	IncludeGroupItems  bool
	Sort               string
	Limit              int32
	Offset             int32
	IncludeTotal       bool
	IncludeTotalGroups bool
	AdvancedQuery      map[string]any
	IncludeArchived    bool

	AllowFirstPageTotal bool
}

// QueryPageResult carries paginated rows, optional grouped buckets, and
// optional totals for advanced query paths.
type QueryPageResult struct {
	Items       []map[string]any
	Total       *int64
	Groups      map[string][]map[string]any
	GroupCounts map[string]int64
	GroupOrder  []string
	TotalGroups *int64
	GroupBy     string

	// FirstPageTotal is available when the first page contains all matching rows.
	FirstPageTotal *int64 `json:"-"`
}

// Pagination represents basic pagination options.
type Pagination struct {
	Page   int32
	Size   int32
	Limit  int32
	Offset int32
}

// GroupOption represents grouping for analytical queries.
type GroupOption struct {
	Field        string
	DateGrouping string
}

// AggregationOption represents aggregation for analytical queries.
type AggregationOption struct {
	Field string
	Type  string
	Alias string
}
