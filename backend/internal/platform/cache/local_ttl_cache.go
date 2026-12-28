package cache

import (
	"time"

	"github.com/LinearBits/linear-bits/shared/ttlcache"
)

// LocalTTLCache is a small in-process keyed cache with per-entry TTL and a hard
// max size backed by shared/ttlcache.TTLCache (zero background goroutines).
type LocalTTLCache[K comparable, V any] struct {
	inner      *ttlcache.TTLCache[K, V]
	ttl        time.Duration
	maxEntries int
}

// NewLocalTTLCache returns a cache where each Set stores value until now+ttl.
// Expired entries are lazily removed on Get and evicted on Set capacity pressure.
func NewLocalTTLCache[K comparable, V any](ttl time.Duration, maxEntries int) *LocalTTLCache[K, V] {
	if maxEntries <= 0 {
		maxEntries = 10_000
	}
	return &LocalTTLCache[K, V]{
		inner:      ttlcache.New[K, V](maxEntries),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

// Get returns (value, true) when key is present and unexpired at now.
func (c *LocalTTLCache[K, V]) Get(now time.Time, key K) (V, bool) {
	return c.inner.GetAt(now, key)
}

// Set stores value visible until now+c.ttl (overwrites prior slot).
func (c *LocalTTLCache[K, V]) Set(now time.Time, key K, value V) {
	c.inner.SetAt(now, key, value, c.ttl)
}

// RemoveWhere deletes keys for which pred returns true.
func (c *LocalTTLCache[K, V]) RemoveWhere(pred func(K) bool) {
	if pred == nil {
		return
	}
	c.inner.DeleteWhere(func(k K, _ V) bool { return pred(k) })
}

// RemoveWhereValue deletes entries whose value pred returns true for.
func (c *LocalTTLCache[K, V]) RemoveWhereValue(pred func(V) bool) {
	if pred == nil {
		return
	}
	c.inner.DeleteWhere(func(_ K, v V) bool { return pred(v) })
}

// Close is retained as an idempotent no-op now that LocalTTLCache spawns no
// background pruner goroutines.
func (c *LocalTTLCache[K, V]) Close() {}
