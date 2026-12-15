package cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *Store) GetEntityListWithTotal(
	ctx context.Context,
	entityName, tenantID, companyID string,
	filters map[string]any,
	size, offset int,
) ([]map[string]any, int64, bool, int64) {
	if !s.Available() || !IsCacheableEntity(entityName) {
		return nil, 0, false, 0
	}

	policy := resolveEntityListCachePolicy(s.cfg, entityName)
	version := s.entityListVersion(ctx, tenantID, companyID, entityName)
	scope, ok := buildEntityListCacheScope(entityName, tenantID, companyID, filters, size, offset, version)
	if !ok {
		return nil, 0, false, version
	}
	rctx, cancel := s.redisContext(ctx)
	defer cancel()
	data, err := s.rdb.Get(rctx, scope.dataKey()).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			RecordCacheError(entityListBucket)
			logging.InfraEvent(
				ctx, slog.LevelWarn, "cache.entity_list.get_failed",
				logging.ErrorAttr(err),
				slog.String("entity", entityName),
				slog.String("tenant_id", tenantID),
				slog.String(logging.FieldFailureLocation, "cache.Store.GetEntityListWithTotal"),
				slog.String(logging.FieldFailureStep, "redis_get_data"),
			)
		} else {
			RecordCacheMiss(entityListBucket)
		}
		return nil, 0, false, version
	}

	payload, err := decodeEntityListCachePayload(ctx, policy, data)
	if err != nil {
		RecordCacheError(entityListBucket)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.entity_list.decode_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "cache.Store.GetEntityListWithTotal"),
			slog.String(logging.FieldFailureStep, "decode"),
			slog.String("entity", entityName),
		)
		return nil, 0, false, version
	}

	RecordCacheHit(entityListBucket)
	return payload.items, payload.total, true, version
}

type entityListFetchResult struct {
	items   []map[string]any
	total   int64
	version int64
}

// GetEntityListOrFetch returns a cached list (for this page/offset) or loads via
// singleflight so concurrent cache misses for the same key collapse to one DB query.
func (s *Store) GetEntityListOrFetch(
	ctx context.Context,
	entityName, tenantID, companyID string,
	filters map[string]any,
	size, offset int,
	fetchFn func(ctx context.Context, version int64) ([]map[string]any, int64, error),
) ([]map[string]any, int64, error) {
	if s == nil || fetchFn == nil {
		return nil, 0, fmt.Errorf("cache store or fetchFn is nil")
	}
	// Capture the version on the first call so we don't need a second Redis RTT on miss.
	cached, total, ok, version := s.GetEntityListWithTotal(ctx, entityName, tenantID, companyID, filters, size, offset)
	if ok {
		return cached, total, nil
	}
	if !s.Available() || !IsCacheableEntity(entityName) {
		return fetchFn(ctx, version)
	}
	scope, ok := buildEntityListCacheScope(entityName, tenantID, companyID, filters, size, offset, version)
	if !ok {
		return fetchFn(ctx, version)
	}
	policy := resolveEntityListCachePolicy(s.cfg, entityName)
	sfKey := scope.dataKey()
	res, err := s.flight(ctx, sfKey, func() (any, error) {
		if cached, total, ok, v2 := s.GetEntityListWithTotal(ctx, entityName, tenantID, companyID, filters, size, offset); ok {
			return entityListFetchResult{items: cached, total: total, version: v2}, nil
		}
		items, total, err := fetchFn(ctx, version)
		if err != nil {
			return nil, err
		}
		s.setEntityListWithScope(ctx, scope, policy, entityListCachePayload{items: items, total: total}, version)
		return entityListFetchResult{items: items, total: total, version: version}, nil
	})
	if err != nil {
		return nil, 0, err
	}
	out, ok := res.(entityListFetchResult)
	if !ok {
		return nil, 0, fmt.Errorf("unexpected entity list fetch result type")
	}
	items, err := cloneFetchResult(out.items)
	return items, out.total, err
}

// InvalidateEntityList bumps the version for (tenantID, entityName) so all list cache
// entries for that tenant+entity are logically invalidated. No SCAN; use on write events.
// Like Invalidate, it is sent while the store is marked offline.
func (s *Store) InvalidateEntityList(ctx context.Context, tenantID, companyID, entityName string) {
	if s == nil || s.rdb == nil {
		return
	}
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if err := s.executeRedis(opCtx, func(ctx context.Context) error {
		return s.rdb.Incr(ctx, entityListVersionKey(tenantID, cacheCompanyID(entityName, companyID), entityName)).Err()
	}); err != nil {
		s.markOfflineAfter(ctx)
		lctx := logging.WithOperation(ctx, "cache", "entity_list")
		logging.InfraEvent(
			lctx, slog.LevelWarn, "cache.version_bump.failed",
			slog.String("entity", entityName),
			slog.String("tenant_id", tenantID),
			logging.ErrorAttr(err),
		)
	}
}

// setEntityListAtomicScript atomically checks that the version has not changed since the fetch,
// then sets the cache entry. Returns 1 if written, 0 if version changed (skip to avoid stale data).
const setEntityListAtomicScript = `
local verKey = KEYS[1]
local expectedVer = tonumber(ARGV[1])
local dataKey = ARGV[2]
local data = ARGV[3]
local ttl = tonumber(ARGV[4])
local current = redis.call('GET', verKey)
local currentVer = tonumber(current or '0')
if currentVer == expectedVer then
  redis.call('SETEX', dataKey, ttl, data)
  return 1
else
  return 0
end
`

// SetEntityListWithTotal writes a list cache entry. total is used for short-TTL entities (Product, Customer).
// The write is an atomic check-and-set on expectedVersion; if the version changed since fetch it is
// skipped to avoid stale data. Use the version returned by GetEntityListWithTotal on cache miss.
func (s *Store) SetEntityListWithTotal(
	ctx context.Context,
	entityName, tenantID, companyID string,
	filters map[string]any,
	items []map[string]any,
	total int64,
	size, offset int,
	expectedVersion int64,
) {
	if !s.Available() || !IsCacheableEntity(entityName) {
		return
	}
	scope, ok := buildEntityListCacheScope(entityName, tenantID, companyID, filters, size, offset, expectedVersion)
	if !ok {
		return
	}
	s.setEntityListWithScope(
		ctx,
		scope,
		resolveEntityListCachePolicy(s.cfg, entityName),
		entityListCachePayload{items: items, total: total},
		expectedVersion,
	)
}

func (s *Store) setEntityListWithScope(
	ctx context.Context,
	scope entityListCacheScope,
	policy entityListCachePolicy,
	payload entityListCachePayload,
	expectedVersion int64,
) {
	encoded, err := encodeEntityListCachePayload(ctx, policy, payload.items, payload.total)
	if err != nil {
		return
	}
	if _, err := s.setEntityListAtomic(ctx, scope, encoded, policy.ttl, expectedVersion); err != nil {
		s.logEntityListSetFailure(ctx, scope, err)
	}
}

func (s *Store) setEntityListAtomic(
	ctx context.Context,
	scope entityListCacheScope,
	encoded []byte,
	ttl time.Duration,
	expectedVersion int64,
) (bool, error) {
	rctx, cancel := s.redisContext(ctx)
	defer cancel()
	n, err := s.rdb.Eval(
		rctx,
		setEntityListAtomicScript,
		[]string{scope.versionKey()},
		expectedVersion,
		scope.dataKey(),
		encoded,
		int64(ttl.Seconds()),
	).Int64()
	if err != nil {
		s.markOfflineAfter(ctx)
		return false, err
	}
	return n != 0, nil
}

func (s *Store) logEntityListSetFailure(ctx context.Context, scope entityListCacheScope, err error) {
	lctx := logging.WithOperation(ctx, "cache", "entity_list")
	logging.InfraEvent(
		lctx, slog.LevelWarn, "cache.entity_list.set_failed",
		slog.String("entity", scope.entityName),
		slog.String("tenant", scope.tenantID),
		logging.ErrorAttr(err),
	)
}
