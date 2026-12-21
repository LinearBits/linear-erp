package crud

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type crudPort struct {
	repo entitystore.EntityRepository
}

// NewCRUDPort adapts the generic EntityRepository into the neutral CRUD capability port
// required by the plugin service registry.
func NewCRUDPort(repo entitystore.EntityRepository) plugincaps.CRUDPort {
	return crudPort{repo: repo}
}

func (p crudPort) Get(ctx context.Context, entity string, id string) (map[string]any, error) {
	return p.repo.Get(ctx, entity, id)
}

func (p crudPort) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.List(ctx, entity, filters, limit, offset)
}

func (p crudPort) Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error) {
	return p.repo.Create(ctx, entity, payload)
}

func (p crudPort) Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error) {
	return p.repo.Update(ctx, entity, id, payload)
}

func (p crudPort) Delete(ctx context.Context, entity string, id string) (bool, error) {
	return p.repo.Delete(ctx, entity, id)
}

func (p crudPort) Archive(ctx context.Context, entity string, id string, reason string) (map[string]any, error) {
	return p.repo.Archive(ctx, entity, id, reason)
}

func (p crudPort) Restore(ctx context.Context, entity string, id string) (map[string]any, error) {
	return p.repo.Restore(ctx, entity, id)
}

func (p crudPort) Void(ctx context.Context, entity string, id string, reason string) (map[string]any, error) {
	return p.repo.Void(ctx, entity, id, reason)
}

func (p crudPort) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	return p.repo.ListData(ctx, entity, filters, limit, offset)
}

func (p crudPort) Count(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	return p.repo.Count(ctx, entity, filters)
}

func (p crudPort) ListWithCursor(ctx context.Context, entity string, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	return p.repo.ListWithCursor(ctx, entity, filters, limit, cursor)
}

func (p crudPort) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.ListForUpdate(ctx, entity, filters, limit, offset)
}

func (p crudPort) Search(ctx context.Context, entity string, query string, searchFields []string, limit int32) ([]map[string]any, error) {
	return p.repo.Search(ctx, entity, query, searchFields, limit)
}

func (p crudPort) SearchPage(ctx context.Context, entity string, query string, searchFields []string, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.SearchPage(ctx, entity, query, searchFields, limit, offset)
}

// SearchFiltered and SearchPageFiltered are Search and SearchPage inside extra
// WHERE filters (the caller's data scope). CRUDService looks for them on its
// repository, and that is this port: without them here a search was never
// scoped in the query. A repository that cannot take the filters searches
// without, as the service does when it finds no such method.
func (p crudPort) SearchFiltered(ctx context.Context, entity, query string, searchFields []string, filters map[string]any, limit int32) ([]map[string]any, error) {
	if repo, ok := p.repo.(searchFilteredRepo); ok {
		return repo.SearchFiltered(ctx, entity, query, searchFields, filters, limit)
	}
	return p.repo.Search(ctx, entity, query, searchFields, limit)
}

func (p crudPort) SearchPageFiltered(ctx context.Context, entity, query string, searchFields []string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if repo, ok := p.repo.(searchPageFilteredRepo); ok {
		return repo.SearchPageFiltered(ctx, entity, query, searchFields, filters, limit, offset)
	}
	return p.repo.SearchPage(ctx, entity, query, searchFields, limit, offset)
}

func (p crudPort) SearchPageData(ctx context.Context, entity string, query string, searchFields []string, limit, offset int32) ([]map[string]any, error) {
	return p.repo.SearchPageData(ctx, entity, query, searchFields, limit, offset)
}

func (p crudPort) SearchCount(ctx context.Context, entity string, query string, searchFields []string) (int64, error) {
	return p.repo.SearchCount(ctx, entity, query, searchFields)
}

func (p crudPort) Sum(ctx context.Context, entity string, column string, filters map[string]any) (float64, error) {
	return p.repo.Sum(ctx, entity, column, filters)
}

func (p crudPort) MaxUpdatedAt(ctx context.Context, entity string, filters map[string]any) (*time.Time, error) {
	return p.repo.MaxUpdatedAt(ctx, entity, filters)
}

func (p crudPort) HardDelete(ctx context.Context, entity string, id string) (bool, error) {
	return p.repo.HardDelete(ctx, entity, id)
}

func (p crudPort) QueryEntityPage(ctx context.Context, entity string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	return p.repo.QueryEntityPage(ctx, entity, params)
}

func (p crudPort) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams) ([]map[string]any, error) {
	var results []map[string]any
	err := p.repo.QueryEntityData(ctx, entity, params, func(row map[string]any) error {
		results = append(results, row)
		return nil
	})
	return results, err
}

func (p crudPort) CountEntity(ctx context.Context, entity string, params plugincaps.QueryPageParams) (int64, error) {
	return p.repo.CountEntity(ctx, entity, params)
}

func (p crudPort) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return p.repo.QueryAnalytical(ctx, entity, opts, filters, groupBy, aggregations)
}

// ReadEach and WriteEach send several statements in one round trip when the
// repository can (plugincaps.EntityBatcher).
func (p crudPort) ReadEach(ctx context.Context, reads []plugincaps.EntityRead) ([]plugincaps.EntityReadResult, error) {
	return plugincaps.ReadEach(ctx, p.repo, reads)
}

func (p crudPort) WriteEach(ctx context.Context, writes []plugincaps.EntityWrite) (int, error) {
	return plugincaps.WriteEach(ctx, p.repo, writes)
}

func (p crudPort) Unwrap() entitystore.EntityRepository {
	return p.repo
}
