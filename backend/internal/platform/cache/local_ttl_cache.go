package cache

import (
	"container/list"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"
)

const defaultPruneInterval = time.Minute

// LocalTTLCache is a small in-process keyed cache with per-entry TTL and a hard max size,
// suitable for middleware hot paths (e.g. company access decisions).
type LocalTTLCache[K comparable, V any] struct {
	// Mutex not RWMutex: LRU touch on Get requires exclusive access.
	mu             sync.Mutex
	entries        map[K]localTTLSlot[V]
	lru            *list.List
	lruIndex       map[K]*list.Element
	ttl            time.Duration
	maxEntries     int
	pruneInterval  time.Duration
	stopBackground chan struct{}
	backgroundOnce sync.Once
	closeOnce      sync.Once
}

type localTTLSlot[V any] struct {
	value  V
	expiry time.Time
}

type lruEntry[K comparable, V any] struct {
	key  K
	slot localTTLSlot[V]
}

// NewLocalTTLCache returns a cache where each Set stores value until now+ttl.
// Expired entries are lazily removed on Get, and a background worker periodically
// reclaims stale keys so Set can stay on the hot path.
func NewLocalTTLCache[K comparable, V any](ttl time.Duration, maxEntries int) *LocalTTLCache[K, V] {
	if maxEntries <= 0 {
		maxEntries = 10_000
	}
	c := &LocalTTLCache[K, V]{
		entries:        make(map[K]localTTLSlot[V]),
		lru:            list.New(),
		lruIndex:       make(map[K]*list.Element),
		ttl:            ttl,
		maxEntries:     maxEntries,
		pruneInterval:  defaultPruneInterval,
		stopBackground: make(chan struct{}),
	}
	c.startBackgroundPruner()
	return c
}

func (c *LocalTTLCache[K, V]) startBackgroundPruner() {
	c.backgroundOnce.Do(func() {
		safe.GoFunc("erp.cache.local_ttl.pruner", func() {
			ticker := time.NewTicker(c.pruneInterval)
			defer ticker.Stop()
			for {
				select {
				case <-c.stopBackground:
					return
				case now := <-ticker.C:
					c.mu.Lock()
					c.pruneExpiredLocked(now)
					c.mu.Unlock()
				}
			}
		})
	})
}

// Get returns (value, true) when key is present and unexpired.
func (c *LocalTTLCache[K, V]) Get(now time.Time, key K) (V, bool) {
	var zero V
	c.mu.Lock()
	defer c.mu.Unlock()
	slot, ok := c.entries[key]
	if !ok {
		return zero, false
	}
	if !now.Before(slot.expiry) {
		c.removeKeyLocked(key)
		return zero, false
	}
	c.touchLRULocked(key)
	return slot.value, true
}

// Set stores value visible until now+c.ttl (overwrites prior slot).
func (c *LocalTTLCache[K, V]) Set(now time.Time, key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = localTTLSlot[V]{value: value, expiry: now.Add(c.ttl)}
	c.touchLRULocked(key)
	c.enforceMaxLocked()
}

// RemoveWhere deletes keys for which pred returns true.
func (c *LocalTTLCache[K, V]) RemoveWhere(pred func(K) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if pred(k) {
			c.removeKeyLocked(k)
		}
	}
}

// RemoveWhereValue deletes entries whose value pred returns true for.
func (c *LocalTTLCache[K, V]) RemoveWhereValue(pred func(V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, slot := range c.entries {
		if pred(slot.value) {
			c.removeKeyLocked(k)
		}
	}
}

func (c *LocalTTLCache[K, V]) pruneExpiredLocked(now time.Time) {
	for k, slot := range c.entries {
		if !now.Before(slot.expiry) {
			c.removeKeyLocked(k)
		}
	}
}

func (c *LocalTTLCache[K, V]) enforceMaxLocked() {
	for len(c.entries) > c.maxEntries {
		back := c.lru.Back()
		if back == nil {
			return
		}
		entry := back.Value.(lruEntry[K, V])
		c.removeKeyLocked(entry.key)
	}
}

func (c *LocalTTLCache[K, V]) touchLRULocked(key K) {
	if el, ok := c.lruIndex[key]; ok {
		c.lru.MoveToFront(el)
		el.Value = lruEntry[K, V]{key: key, slot: c.entries[key]}
		return
	}
	el := c.lru.PushFront(lruEntry[K, V]{key: key, slot: c.entries[key]})
	c.lruIndex[key] = el
}

func (c *LocalTTLCache[K, V]) removeKeyLocked(key K) {
	delete(c.entries, key)
	if el, ok := c.lruIndex[key]; ok {
		c.lru.Remove(el)
		delete(c.lruIndex, key)
	}
}

// Close stops the background pruner. It is safe to call more than once.
func (c *LocalTTLCache[K, V]) Close() {
	c.closeOnce.Do(func() {
		close(c.stopBackground)
	})
}
