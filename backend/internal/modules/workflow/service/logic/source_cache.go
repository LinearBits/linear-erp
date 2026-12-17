package logic

import (
	"context"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// DefaultCrossRequestCacheTTL matches features.companyFlagCacheTTL: writes on
	// the same replica invalidate immediately; another replica picks up changes
	// within this window.
	DefaultCrossRequestCacheTTL = 15 * time.Second
	defaultSourceCacheMax       = 2048
)

// sourceCache caches resolved production rule sources and published workflow
// table JDM documents across requests with bounded LRU+TTL storage, singleflight
// deduplication, and immediate write invalidation through rulecache.Forget.
type sourceCache struct {
	sources         *cache.LocalTTLCache[string, *Source]
	publishedTables *cache.LocalTTLCache[string, []byte]
	inheritedTables *cache.LocalTTLCache[string, []byte]
	flight          singleflight.Group
	unregister      func()
	closeOnce       sync.Once
}

func newSourceCache(ttl time.Duration, maxEntries int) *sourceCache {
	if ttl <= 0 {
		ttl = DefaultCrossRequestCacheTTL
	}
	if maxEntries <= 0 {
		maxEntries = defaultSourceCacheMax
	}
	sc := &sourceCache{
		sources:         cache.NewLocalTTLCache[string, *Source](ttl, maxEntries),
		publishedTables: cache.NewLocalTTLCache[string, []byte](ttl, maxEntries),
		inheritedTables: cache.NewLocalTTLCache[string, []byte](ttl, maxEntries),
	}
	sc.unregister = rulecache.RegisterInvalidator(sc.invalidate)
	return sc
}

func scopeCacheKey(tenantID, companyID, key string) string {
	return tenantID + "\x00" + companyID + "\x00" + key
}

func (sc *sourceCache) invalidate(tenantID, companyID string) {
	if sc == nil {
		return
	}
	var match func(string) bool
	switch {
	case tenantID == "":
		match = func(string) bool { return true }
	case companyID == "":
		prefix := tenantID + "\x00"
		match = func(k string) bool { return strings.HasPrefix(k, prefix) }
	default:
		prefix := tenantID + "\x00" + companyID + "\x00"
		match = func(k string) bool { return strings.HasPrefix(k, prefix) }
	}
	sc.sources.RemoveWhere(match)
	sc.publishedTables.RemoveWhere(match)
	sc.inheritedTables.RemoveWhere(match)
}

func (sc *sourceCache) getOrLoadSource(ctx context.Context, logicKey string, load func() (*Source, error)) (*Source, error) {
	if sc == nil {
		return load()
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" {
		return load()
	}
	key := scopeCacheKey(scope.TenantID, scope.CompanyID, logicKey)
	if hit, ok := sc.sources.Get(time.Now(), key); ok && hit != nil {
		return hit, nil
	}
	val, err, _ := sc.flight.Do("src:"+key, func() (any, error) {
		if hit, ok := sc.sources.Get(time.Now(), key); ok && hit != nil {
			return hit, nil
		}
		src, err := load()
		if err != nil {
			return nil, err
		}
		sc.sources.Set(time.Now(), key, src)
		return src, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(*Source), nil
}

func (sc *sourceCache) getOrLoadPublishedTable(ctx context.Context, tableID string, load func() ([]byte, error)) ([]byte, error) {
	if sc == nil {
		return load()
	}
	return sc.getOrLoadBytes(ctx, "pub:", sc.publishedTables, tableID, load)
}

func (sc *sourceCache) getOrLoadInheritedTable(ctx context.Context, logicKey string, load func() ([]byte, error)) ([]byte, error) {
	if sc == nil {
		return load()
	}
	return sc.getOrLoadBytes(ctx, "inh:", sc.inheritedTables, logicKey, load)
}

func (sc *sourceCache) getOrLoadBytes(
	ctx context.Context,
	flightPrefix string,
	store *cache.LocalTTLCache[string, []byte],
	itemKey string,
	load func() ([]byte, error),
) ([]byte, error) {
	if sc == nil {
		return load()
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" {
		return load()
	}
	key := scopeCacheKey(scope.TenantID, scope.CompanyID, itemKey)
	if hit, ok := store.Get(time.Now(), key); ok {
		return cloneBytes(hit), nil
	}
	val, err, _ := sc.flight.Do(flightPrefix+key, func() (any, error) {
		if hit, ok := store.Get(time.Now(), key); ok {
			return hit, nil
		}
		raw, err := load()
		if err != nil {
			return nil, err
		}
		stored := cloneBytes(raw)
		store.Set(time.Now(), key, stored)
		return stored, nil
	})
	if err != nil {
		return nil, err
	}
	return cloneBytes(val.([]byte)), nil
}

func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

func (sc *sourceCache) close() {
	if sc == nil {
		return
	}
	sc.closeOnce.Do(func() {
		if sc.unregister != nil {
			sc.unregister()
		}
		sc.sources.Close()
		sc.publishedTables.Close()
		sc.inheritedTables.Close()
	})
}
