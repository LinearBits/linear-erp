package pluginkit

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// DefaultEnablementCacheTTL is the freshness window for the per-tenant
// enablement cache. The enabled set changes only on an explicit admin toggle,
// so a short TTL keeps the hot request path off the DB while bounding staleness
// after a toggle that did not go through Invalidate (e.g. a direct DB write).
const DefaultEnablementCacheTTL = 15 * time.Second

// DefaultEnablementCacheMaxSize is the maximum number of tenants that can be
// held in memory simultaneously. The LRU eviction policy drops the least-recently
// used tenant when the limit is reached, preventing unbounded memory growth in
// large multi-tenant deployments.
const DefaultEnablementCacheMaxSize = 5000

// EnablementInvalidatePubSubChannel is the Redis pub/sub channel name used to
// broadcast enablement cache invalidations across server instances. Every
// instance that writes an enablement toggle MUST publish to this channel so all
// replicas flush their stale cached data within the next read cycle.
const EnablementInvalidatePubSubChannel = "linearbits:plugin:enablement:invalidate"

// cachedEnablement is one tenant's enabled-plugin snapshot with its expiry.
type cachedEnablement struct {
	set       map[string]bool
	expiresAt time.Time
	usedAt    time.Time // for LRU eviction ordering
}

// CachingEnablementReader wraps an EnablementReader with a short-TTL per-tenant
// cache, singleflight load collapsing, and LRU eviction so the in-memory map
// stays bounded regardless of tenant count.
//
// Writers MUST call Invalidate(tenantID) after persisting a toggle so the next
// read reflects the change immediately rather than waiting out the TTL.
// In multi-instance deployments, writers should ALSO publish to
// EnablementInvalidatePubSubChannel so all replicas are notified.
type CachingEnablementReader struct {
	inner   EnablementReader
	ttl     time.Duration
	maxSize int

	mu      sync.Mutex
	entries map[string]*cachedEnablement
	lruKeys []string // unordered key roster; usedAt on each entry drives LRU eviction
	// invalidations counts Invalidate calls per tenant while a load could be in
	// flight. A load snapshots the counter before reading the DB and only stores
	// its result if the counter is unchanged, so a toggle that lands mid-load can
	// never be overwritten by the stale pre-toggle snapshot for a full TTL.
	// Entries are removed once a load commits at the same generation, keeping the
	// map bounded by in-flight/just-invalidated tenants.
	invalidations map[string]uint64

	group singleflight.Group

	// be-enablement-cache-no-metrics: atomic hit/miss counters for observability.
	hits   atomic.Int64
	misses atomic.Int64
}

// EnablementCacheStats holds accumulated cache hit/miss counts.
type EnablementCacheStats struct {
	Hits   int64
	Misses int64
}

// GetStats returns a snapshot of the cache hit/miss counters.
func (c *CachingEnablementReader) GetStats() EnablementCacheStats {
	return EnablementCacheStats{
		Hits:   c.hits.Load(),
		Misses: c.misses.Load(),
	}
}

// NewCachingEnablementReader wraps inner with a bounded, LRU-evicting cache.
// A ttl <= 0 uses DefaultEnablementCacheTTL.
// A maxSize <= 0 uses DefaultEnablementCacheMaxSize.
// Returns nil if inner is nil so callers can pass through a missing reader.
func NewCachingEnablementReader(inner EnablementReader, ttl time.Duration) *CachingEnablementReader {
	return NewCachingEnablementReaderWithOptions(inner, ttl, DefaultEnablementCacheMaxSize)
}

// NewCachingEnablementReaderWithOptions is like NewCachingEnablementReader but
// allows callers to override the maximum cache size.
func NewCachingEnablementReaderWithOptions(inner EnablementReader, ttl time.Duration, maxSize int) *CachingEnablementReader {
	if inner == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = DefaultEnablementCacheTTL
	}
	if maxSize <= 0 {
		maxSize = DefaultEnablementCacheMaxSize
	}
	return &CachingEnablementReader{
		inner:         inner,
		ttl:           ttl,
		maxSize:       maxSize,
		entries:       make(map[string]*cachedEnablement),
		invalidations: make(map[string]uint64),
	}
}

// EnabledPlugins returns the tenant's enabled set, serving a fresh cache entry
// when present and otherwise loading via the wrapped reader under singleflight.
//
// The returned map is a clone. Callers may read it without mutating the cache.
func (c *CachingEnablementReader) EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error) {
	now := time.Now()

	c.mu.Lock()
	if e, ok := c.entries[tenantID]; ok && now.Before(e.expiresAt) {
		e.usedAt = now
		c.mu.Unlock()
		observability.RecordEnablementCacheHit()
		return cloneBoolMap(e.set), nil
	}
	c.mu.Unlock()

	v, err, _ := c.group.Do(tenantID, func() (any, error) {
		// Re-check inside the flight in case another goroutine populated the
		// cache while this one waited to become the leader.
		c.mu.Lock()
		if e, ok := c.entries[tenantID]; ok && time.Now().Before(e.expiresAt) {
			e.usedAt = time.Now()
			c.mu.Unlock()
			observability.RecordEnablementCacheHit()
			return cloneBoolMap(e.set), nil
		}
		// Snapshot the invalidation generation BEFORE reading the DB so a toggle
		// that commits (and invalidates) while this load runs is detected below.
		gen := c.invalidations[tenantID]
		c.mu.Unlock()
		observability.RecordEnablementCacheMiss()

		// Detach from the leader request's context: this load is shared by all
		// concurrent waiters for the same tenant via singleflight, so a single
		// cancelled/timed-out request must not fail the shared load for everyone.
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		set, err := c.inner.EnabledPlugins(loadCtx, tenantID)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "enablement_cache.load_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "CachingEnablementReader.EnabledPlugins"),
				slog.String(logging.FieldFailureStep, "inner_load"),
				slog.String("tenant_id", tenantID),
			)
			return nil, err
		}

		c.mu.Lock()
		// The generation is kept, not reset, after a store: Invalidate lets a
		// fresh load start beside a stale one still in flight, and once the
		// fresh load had reset the counter the stale one matched its own
		// snapshot again and overwrote the fresh entry. One counter per tenant
		// that ever toggled is all the map holds.
		if c.invalidations[tenantID] == gen {
			c.storeUnderLock(tenantID, set)
		}
		// else: Invalidate ran mid-load — the snapshot predates the toggle. Serve
		// it to the waiters that started before the toggle, but do NOT cache it;
		// the next request loads the post-toggle state.
		c.mu.Unlock()
		return set, nil
	})
	if err != nil {
		return nil, err
	}
	// Record this access for LRU recency. singleflight collapses concurrent
	// waiters onto the leader's load, so without this only the leader's store
	// time is tracked and a hot tenant served entirely through the shared flight
	// looks cold to evictLRUUnderLock.
	c.mu.Lock()
	if e, ok := c.entries[tenantID]; ok {
		e.usedAt = time.Now()
	}
	c.mu.Unlock()
	set, ok := v.(map[string]bool)
	if !ok {
		return nil, fmt.Errorf("enablement cache: unexpected cached type %T", v)
	}
	return cloneBoolMap(set), nil
}

// storeUnderLock inserts or updates the cache entry for tenantID and evicts the
// LRU entry when the maximum size would be exceeded. Callers MUST hold c.mu.
func (c *CachingEnablementReader) storeUnderLock(tenantID string, set map[string]bool) {
	now := time.Now()
	if _, exists := c.entries[tenantID]; !exists {
		// New entry: evict LRU if at capacity.
		if len(c.entries) >= c.maxSize {
			c.evictLRUUnderLock()
		}
		c.lruKeys = append(c.lruKeys, tenantID)
	}
	c.entries[tenantID] = &cachedEnablement{set: cloneBoolMap(set), expiresAt: now.Add(c.ttl), usedAt: now}
}

func cloneBoolMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// evictLRUUnderLock removes the least-recently-used entry. Callers MUST hold c.mu.
func (c *CachingEnablementReader) evictLRUUnderLock() {
	if len(c.lruKeys) == 0 {
		return
	}
	// Find the key with the oldest usedAt among all tracked keys.
	oldest := 0
	for i := 1; i < len(c.lruKeys); i++ {
		k := c.lruKeys[i]
		if e, ok := c.entries[k]; ok {
			if oe, ok2 := c.entries[c.lruKeys[oldest]]; ok2 {
				if e.usedAt.Before(oe.usedAt) {
					oldest = i
				}
			}
		}
	}
	evictKey := c.lruKeys[oldest]
	delete(c.entries, evictKey)
	// Remove from lruKeys slice.
	c.lruKeys = append(c.lruKeys[:oldest], c.lruKeys[oldest+1:]...)
}

// CompanyEnabledPlugins delegates to the wrapped reader. Company-level overrides
// are not cached (they are infrequently toggled, and the cache key would need
// tenant+company dimensions; the tenant TTL cache already covers the hot path).
func (c *CachingEnablementReader) CompanyEnabledPlugins(ctx context.Context, tenantID, companyID string) (map[string]bool, error) {
	if c == nil || c.inner == nil {
		return nil, nil
	}
	set, err := c.inner.CompanyEnabledPlugins(ctx, tenantID, companyID)
	if err != nil || set == nil {
		return set, err
	}
	return cloneBoolMap(set), nil
}

// Invalidate drops the cached entry for a tenant. Call after persisting a
// toggle so the next read reflects the new enablement immediately.
//
// Beyond dropping the entry it also (a) bumps the tenant's invalidation
// generation so an in-flight load that read the DB before the toggle committed
// cannot re-cache its stale snapshot, and (b) forgets the singleflight key so
// callers arriving after the toggle start a fresh load instead of joining a
// stale in-flight one.
func (c *CachingEnablementReader) Invalidate(tenantID string) {
	c.mu.Lock()
	delete(c.entries, tenantID)
	c.invalidations[tenantID]++
	// Remove from LRU tracking.
	for i, k := range c.lruKeys {
		if k == tenantID {
			c.lruKeys = append(c.lruKeys[:i], c.lruKeys[i+1:]...)
			break
		}
	}
	c.mu.Unlock()
	c.group.Forget(tenantID)
}

// InvalidationSubscriber subscribes to a Redis pub/sub channel and calls
// Invalidate on any published tenant ID. Run it in a goroutine during startup
// to propagate enablement toggle invalidations across multiple server instances.
//
// Usage:
//
//	go StartInvalidationSubscriber(ctx, rdb, cachingReader, slogger)
type InvalidationPublisher interface {
	Publish(ctx context.Context, channel, message string) error
}

// PublishInvalidation publishes a tenant-level invalidation event to all
// subscriber instances via the given publisher. Call this after writing an
// enablement toggle to the DB.
func PublishInvalidation(ctx context.Context, pub InvalidationPublisher, tenantID string) error {
	if pub == nil || tenantID == "" {
		return nil
	}
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(time.Duration(attempt) * 50 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		err = pub.Publish(ctx, EnablementInvalidatePubSubChannel, tenantID)
		if err == nil {
			return nil
		}
	}
	logging.InfraEvent(
		ctx, slog.LevelError, "enablement_cache.publish_invalidation_failed",
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "PublishInvalidation"),
		slog.String(logging.FieldFailureStep, "publish"),
		slog.String("tenant_id", tenantID),
	)
	return fmt.Errorf("plugin enablement: failed to publish invalidation for tenant %q: %w", tenantID, err)
}

// InvalidationSubscriberFunc is a function that subscribes to Redis pub/sub
// and calls Invalidate on received messages. Implementations are in infra_redis.go
// to avoid importing redis from the plugin package.
type InvalidationSubscriberFunc func(ctx context.Context, channel string, onMsg func(tenantID string))

// StartInvalidationSubscriber listens on EnablementInvalidatePubSubChannel and
// invalidates cache entries as they arrive. It blocks until ctx is cancelled.
// log is optional (pass nil to disable logging).
func StartInvalidationSubscriber(
	ctx context.Context,
	subscribe InvalidationSubscriberFunc,
	cache *CachingEnablementReader,
	log *slog.Logger,
) {
	if subscribe == nil || cache == nil {
		return
	}
	subscribe(ctx, EnablementInvalidatePubSubChannel, func(tenantID string) {
		if tenantID == "" {
			return
		}
		cache.Invalidate(tenantID)
		if log != nil {
			log.DebugContext(ctx, "plugin enablement cache invalidated via pub/sub",
				slog.String("tenant_id", tenantID),
			)
		}
	})
}
