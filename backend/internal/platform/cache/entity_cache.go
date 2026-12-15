package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// cacheCompanyID normalizes the company dimension of a list cache key. For entities
// that are NOT company-scoped (tenant-global rows, e.g. Module/TenantModule), the
// data is identical across companies, so all companies in a tenant must share one
// cache entry and one invalidation namespace. Otherwise a write in one company only
// bumps that company's version key and other companies serve stale reads until TTL.
func cacheCompanyID(entityName, companyID string) string {
	if !entitypolicy.IsCompanyScoped(entityName) {
		return ""
	}
	return companyID
}

// EntityListVersionKey returns the Redis version key used to invalidate an entity's
// list cache. Exported so external write paths compute the same key as reads/sets,
// including the non-company-scoped normalization applied here.
func EntityListVersionKey(tenantID, companyID, entityName string) string {
	return entityListVersionKey(tenantID, cacheCompanyID(entityName, companyID), entityName)
}

var readOnlyEntities = map[string]bool{
	"Category": true, "Brand": true, "TaxRule": true,
	"SystemSetting": true, "UnitOfMeasure": true,
	"Currency": true, "Module": true, "TenantModule": true,
	"Department": true, "Warehouse": true,
	"Role": true, "Permission": true, "Register": true,
}

// ReadOnlyTTL is the list-cache TTL for reference data (categories, brands,
// system settings, ...). Business documents are never list-cached: domain
// services write them through the repository, so a cached page could hide a
// new sale or show a stale status.
const ReadOnlyTTL = 5 * time.Minute

// entityListTTL returns the Redis TTL for a cacheable entity list key.
func entityListTTL(cfg config) time.Duration {
	if cfg.readOnlyTTL > 0 {
		return cfg.readOnlyTTL
	}
	return ReadOnlyTTL
}

// IsCacheableEntity returns true if the entity's lists may be cached.
func IsCacheableEntity(entityName string) bool {
	return readOnlyEntities[entityName]
}

// filterKey returns a deterministic string for filters so cache keys are stable.
// Returns (key, true) if the filters are safe to cache. Returns ("", false) if the filters
// are too complex or large, preventing Cache OOM from malicious arbitrary filter keys.
func filterKey(filters map[string]any) (string, bool) {
	if len(filters) == 0 {
		return "", true
	}
	if len(filters) > 10 {
		return "", false
	}
	keys := make([]string, 0, len(filters))
	for k := range filters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	encoded := make([]struct {
		Key   string `json:"key"`
		Type  string `json:"type"`
		Value any    `json:"value"`
	}, 0, len(keys))
	for _, k := range keys {
		// Encode the value's type alongside its rendering so distinct typed
		// values (e.g. bool true vs string "true", int 1 vs string "1") never
		// collapse to the same cache key and serve each other's rows.
		val := fmt.Sprintf("%T:%v", filters[k], filters[k])
		if len(k) > 64 || len(val) > 128 {
			return "", false
		}
		encoded = append(encoded, struct {
			Key   string `json:"key"`
			Type  string `json:"type"`
			Value any    `json:"value"`
		}{Key: k, Type: fmt.Sprintf("%T", filters[k]), Value: filters[k]})
	}
	b, err := json.Marshal(encoded)
	if err != nil || len(b) > 512 {
		return "", false
	}
	return string(b), true
}

const entityListVersionPrefix = "cache:v:"

type entityListCachePolicy struct {
	ttl time.Duration
}

type entityListCacheScope struct {
	entityName string
	tenantID   string
	companyID  string
	filterKey  string
	size       int
	offset     int
	version    int64
}

type entityListCachePayload struct {
	items []map[string]any
	total int64
}

func resolveEntityListCachePolicy(cfg config, entityName string) entityListCachePolicy {
	return entityListCachePolicy{ttl: entityListTTL(cfg)}
}

func entityListVersionKey(tenantID, companyID, entityName string) string {
	return entityListVersionPrefix + tenantID + ":" + companyID + ":" + entityName
}

func buildEntityListCacheScope(
	entityName, tenantID, companyID string,
	filters map[string]any,
	size, offset int,
	version int64,
) (entityListCacheScope, bool) {
	scope := entityListCacheScope{
		entityName: entityName,
		tenantID:   tenantID,
		// Non-company-scoped entities share one cache namespace across companies.
		companyID: cacheCompanyID(entityName, companyID),
		size:      size,
		offset:    offset,
		version:   version,
	}
	fKey, ok := filterKey(filters)
	if !ok {
		return scope, false
	}
	scope.filterKey = fKey
	return scope, true
}

func (c entityListCacheScope) dataKey() string {
	return entityListKey(c.entityName, c.tenantID, c.companyID, c.filterKey, c.size, c.offset, c.version)
}

func (c entityListCacheScope) versionKey() string {
	return entityListVersionKey(c.tenantID, c.companyID, c.entityName)
}

func encodeEntityListCachePayload(
	ctx context.Context,
	policy entityListCachePolicy,
	items []map[string]any,
	total int64,
) ([]byte, error) {
	data, err := json.Marshal(struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}{Items: items, Total: total})
	if err != nil {
		logging.LogInfraWarning(ctx, "cache.entity_list.marshal_failed", "cache.encodeEntityListCachePayload", "marshal", err)
		return nil, err
	}
	encoded, err := encodeRedisPayload(data)
	if err != nil {
		logging.LogInfraWarning(ctx, "cache.payload.encode_failed", "cache.encodeEntityListCachePayload", "encode_redis_payload", err)
		return nil, err
	}
	return encoded, nil
}

func decodeEntityListCachePayload(
	ctx context.Context,
	policy entityListCachePolicy,
	data []byte,
) (entityListCachePayload, error) {
	decoded, err := decodeRedisPayload(data)
	if err != nil {
		logging.LogInfraWarning(ctx, "cache.payload.decode_failed", "cache.decodeEntityListCachePayload", "decode_redis_payload", err)
		return entityListCachePayload{}, err
	}
	var wrapper struct {
		Items []map[string]any `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(decoded, &wrapper); err != nil {
		logging.LogInfraWarning(ctx, "cache.entity_list.unmarshal_failed", "cache.decodeEntityListCachePayload", "unmarshal_total_payload", err)
		return entityListCachePayload{}, err
	}
	return entityListCachePayload{items: wrapper.Items, total: wrapper.Total}, nil
}

func (s *Store) entityListVersion(ctx context.Context, tenantID, companyID, entityName string) int64 {
	if !s.Available() {
		return 0
	}
	rctx, cancel := s.redisContext(ctx)
	defer cancel()
	v, err := s.rdb.Get(rctx, entityListVersionKey(tenantID, cacheCompanyID(entityName, companyID), entityName)).Int64()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			s.markOfflineAfter(ctx)
			logging.InfraEvent(
				ctx, slog.LevelWarn, "cache.entity.version_get_failed",
				logging.ErrorAttr(err),
				slog.String("entity", entityName),
				slog.String("tenant_id", tenantID),
				slog.String(logging.FieldFailureLocation, "cache.Store.entityListVersion"),
				slog.String(logging.FieldFailureStep, "redis_get_version"),
			)
		}
		return 0
	}
	return v
}

// entityListKey builds the list cache key. size and offset are part of the key
// so distinct pages get distinct entries; bumping the entity version invalidates all pages.
func entityListKey(entityName, tenantID, companyID, fKey string, size, offset int, version int64) string {
	return fmt.Sprintf("entity:%s:%s:%s:%s:s%d:o%d:v%d", entityName, tenantID, companyID, fKey, size, offset, version)
}

const entityListBucket = "entity"

// GetEntityListWithTotal returns cached list and total (for short-TTL entities). For read-only entities total is 0.
// size is the effective (clamped) page size and is part of the cache key so distinct sizes get distinct entries.
// On cache miss, version is the current version at miss time; use it when calling SetEntityListWithTotal
// to avoid TOCTOU (writing stale data after an intervening invalidation).
