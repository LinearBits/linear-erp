package crud

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/constants"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (s *CRUDService) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "Search"+s.cfg.EntityName)

	if limit <= 0 {
		limit = constants.DefaultSearchLimit
	}
	if limit > constants.MaxSearchLimit {
		limit = constants.MaxSearchLimit
	}
	fields := s.searchFields(ctx, nil)

	// Enforce per-user row-level data scope (e.g. own/company) inside the query
	// instead of returning the full tenant result set. Without this, search is a
	// horizontal-IDOR bypass of the same restriction the List path applies.
	if scopeFilters := platformauth.ApplyDataScopeToFilters(ctx, s.cfg.EntityName, nil); len(scopeFilters) > 0 {
		if sfr, ok := s.repo.(searchFilteredRepo); ok {
			results, err := sfr.SearchFiltered(ctx, s.cfg.EntityName, query, fields, scopeFilters, int32(limit)) //nolint:gosec // limit clamped above
			if err != nil {
				return nil, logging.LogInfraErrorAndReturn(ctx, "crud.search.failed", "crud.service", "search", err)
			}
			return entitypolicy.StripSecretFieldsList(results), nil
		}
	}

	results, err := s.repo.Search(
		ctx,
		s.cfg.EntityName,
		query,
		fields,
		int32(limit),
	) //nolint:gosec // limit is clamped to 0..500
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "crud.search.failed", "crud.service", "search", err)
	}
	return entitypolicy.StripSecretFieldsList(results), nil
}

func (s *CRUDService) SearchPage(
	ctx context.Context,
	query string,
	limit, offset int,
) ([]map[string]any, int64, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "SearchPage"+s.cfg.EntityName)

	if limit <= 0 {
		limit = constants.DefaultSearchLimit
	}
	if limit > constants.MaxSearchLimit {
		limit = constants.MaxSearchLimit
	}
	fields := s.searchFields(ctx, SearchFieldsFromContext(ctx))

	// Enforce per-user row-level data scope in the query (see Search above).
	scopeFilters := platformauth.ApplyDataScopeToFilters(ctx, s.cfg.EntityName, nil)
	if len(scopeFilters) > 0 {
		if sfr, ok := s.repo.(searchPageFilteredRepo); ok {
			results, total, err := sfr.SearchPageFiltered(ctx, s.cfg.EntityName, query, fields, scopeFilters, int32(limit), int32(offset))
			if err != nil {
				return nil, 0, logging.LogInfraErrorAndReturn(ctx, "crud.search_page.failed", "crud.service", "search_page", err)
			}
			return entitypolicy.StripSecretFieldsList(results), total, nil
		}
	}

	// Try to use advanced search if the repo supports it to get total count
	type searchPageRepo interface {
		SearchPage(
			ctx context.Context,
			entity string,
			query string,
			searchFields []string,
			limit, offset int32,
		) ([]map[string]any, int64, error)
	}
	if spr, ok := s.repo.(searchPageRepo); ok {
		results, total, err := spr.SearchPage(ctx, s.cfg.EntityName, query, fields, int32(limit), int32(offset))
		if err != nil {
			return nil, 0, logging.LogInfraErrorAndReturn(
				ctx,
				"crud.search_page.failed",
				"crud.service",
				"search_page",
				err,
			)
		}
		return entitypolicy.StripSecretFieldsList(results), total, nil
	}

	// Fallback to simple search (total count will be approximate/limited)
	results, err := s.repo.Search(ctx, s.cfg.EntityName, query, fields, int32(limit))
	if err != nil {
		return nil, 0, logging.LogInfraErrorAndReturn(
			ctx,
			"crud.search_page.fallback_failed",
			"crud.service",
			"search_page",
			err,
		)
	}
	return entitypolicy.StripSecretFieldsList(results), int64(len(results)), nil
}

// searchFields are the fields a free-text search matches on: the ones the
// caller named, else the entity's, else the repository's defaults, without
// those the caller's role may not read.
func (s *CRUDService) searchFields(ctx context.Context, named []string) []string {
	fields := named
	if len(fields) == 0 {
		fields = s.cfg.SearchFields
	}
	if len(fields) == 0 {
		fields = entitystore.DefaultSearchFields
	}
	return platformauth.ReadableSearchFields(ctx, s.cfg.EntityName, fields)
}

// withReadableSearch matches the free-text search of an advanced query on the
// fields the caller named, else the entity's own search fields (a product by
// SKU or barcode, a customer by phone), never on the fields the caller's role
// may not read.
func (s *CRUDService) withReadableSearch(ctx context.Context, params plugincaps.QueryPageParams) plugincaps.QueryPageParams {
	if strings.TrimSpace(params.Query) == "" {
		return params
	}
	params.SearchFields = s.searchFields(ctx, params.SearchFields)
	return params
}

func (s *CRUDService) Count(ctx context.Context, filters map[string]any) (int64, error) {
	if s.cfg.SoftDeleteField != "" {
		// Clone so we never mutate the caller's filter map.
		filters = maps.Clone(filters)
		if filters == nil {
			filters = make(map[string]any)
		}
		if _, ok := filters[s.cfg.SoftDeleteField]; !ok {
			filters[s.cfg.SoftDeleteField] = nil
		}
	}
	return s.repo.Count(ctx, s.cfg.EntityName, filters)
}

func (s *CRUDService) ListWithCursor(
	ctx context.Context,
	filters map[string]any,
	limit int32,
	cursor string,
) ([]map[string]any, int64, int64, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "ListWithCursor"+s.cfg.EntityName)
	items, total, remaining, err := s.repo.ListWithCursor(ctx, s.cfg.EntityName, filters, limit, cursor)
	if err != nil {
		return nil, 0, 0, err
	}
	return entitypolicy.StripSecretFieldsList(items), total, remaining, nil
}

// ListData lists rows without counting them.
func (s *CRUDService) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "ListData"+s.cfg.EntityName)
	items, err := s.repo.ListData(ctx, s.cfg.EntityName, filters, limit, offset)
	if err != nil {
		return nil, err
	}
	return entitypolicy.StripSecretFieldsList(items), nil
}

func (s *CRUDService) QueryPage(
	ctx context.Context,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "QueryPage"+s.cfg.EntityName)
	if spr, ok := s.repo.(advancedQueryRepository); ok {
		res, err := spr.QueryEntityPage(ctx, s.cfg.EntityName, s.withReadableSearch(ctx, params))
		if err != nil {
			return res, err
		}
		res.Items = entitypolicy.StripSecretFieldsList(res.Items)
		// A grouped page carries its rows a second time, by group.
		for key, rows := range res.Groups {
			res.Groups[key] = entitypolicy.StripSecretFieldsList(rows)
		}
		return res, nil
	}
	return plugincaps.QueryPageResult{}, fmt.Errorf("repository does not support advanced queries")
}

func (s *CRUDService) CountAdvanced(ctx context.Context, params plugincaps.QueryPageParams) (int64, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "CountAdvanced"+s.cfg.EntityName)
	if spr, ok := s.repo.(advancedQueryRepository); ok {
		return spr.CountEntity(ctx, s.cfg.EntityName, s.withReadableSearch(ctx, params))
	}
	return 0, fmt.Errorf("repository does not support advanced queries")
}

// searchFilteredRepo and searchPageFilteredRepo are the search of a repository
// that takes extra WHERE filters (the caller's data scope) into the query.
type searchFilteredRepo interface {
	SearchFiltered(ctx context.Context, entity, query string, searchFields []string, filters map[string]any, limit int32) ([]map[string]any, error)
}

type searchPageFilteredRepo interface {
	SearchPageFiltered(ctx context.Context, entity, query string, searchFields []string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

type advancedQueryRepository interface {
	QueryEntityPage(
		ctx context.Context,
		entity string,
		params plugincaps.QueryPageParams,
	) (plugincaps.QueryPageResult, error)
	CountEntity(ctx context.Context, entity string, params plugincaps.QueryPageParams) (int64, error)
}
