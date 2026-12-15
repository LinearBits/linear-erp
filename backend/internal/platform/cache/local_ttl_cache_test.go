package cache

import (
	"testing"
	"time"
)

func TestLocalTTLCache_GetSetExpiry(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	t.Cleanup(c.Close)
	now := time.Unix(1000, 0)

	c.Set(now, "a", 42)
	if v, ok := c.Get(now, "a"); !ok || v != 42 {
		t.Fatalf("Get(a) = %d,%v want 42,true", v, ok)
	}

	// after TTL it must be expired
	later := now.Add(time.Minute + time.Second)
	if _, ok := c.Get(later, "a"); ok {
		t.Error("expected key to be expired after TTL")
	}

	// missing key
	if _, ok := c.Get(now, "missing"); ok {
		t.Error("missing key should return false")
	}
}

func TestLocalTTLCache_EnforceMaxEvictsLRU(t *testing.T) {
	c := NewLocalTTLCache[int, int](time.Minute, 3)
	t.Cleanup(c.Close)
	now := time.Unix(2000, 0)

	c.Set(now, 1, 1)
	c.Set(now, 2, 2)
	c.Set(now, 3, 3)
	c.Set(now, 4, 4)

	if _, ok := c.Get(now, 1); ok {
		t.Fatal("expected oldest key 1 evicted")
	}
	if _, ok := c.Get(now, 4); !ok {
		t.Fatal("expected newest key 4 present")
	}
}

func TestLocalTTLCache_ExpiredKeyRemovedOnGet(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	t.Cleanup(c.Close)
	now := time.Unix(3000, 0)
	c.Set(now, "stale", 1)

	later := now.Add(2 * time.Minute)
	if _, ok := c.Get(later, "stale"); ok {
		t.Error("stale entry should be removed on Get after expiry")
	}
}

func TestLocalTTLCache_RemoveWhere(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	t.Cleanup(c.Close)
	now := time.Unix(4000, 0)
	c.Set(now, "keep:1", 1)
	c.Set(now, "drop:1", 2)
	c.Set(now, "drop:2", 3)

	c.RemoveWhere(func(k string) bool {
		return len(k) >= 4 && k[:4] == "drop"
	})

	if _, ok := c.Get(now, "keep:1"); !ok {
		t.Error("keep:1 should remain")
	}
	if _, ok := c.Get(now, "drop:1"); ok {
		t.Error("drop:1 should be removed")
	}
	if _, ok := c.Get(now, "drop:2"); ok {
		t.Error("drop:2 should be removed")
	}
}

func TestLocalTTLCache_DefaultMax(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 0)
	t.Cleanup(c.Close)
	if c.maxEntries != 10_000 {
		t.Errorf("default maxEntries = %d, want 10000", c.maxEntries)
	}
}

func TestLocalTTLCache_PruneExpiredLocked(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	t.Cleanup(c.Close)
	now := time.Unix(5000, 0)
	c.Set(now, "temp", 1)

	c.mu.Lock()
	c.pruneExpiredLocked(now.Add(2 * time.Minute))
	c.mu.Unlock()

	if _, ok := c.Get(now.Add(2*time.Minute), "temp"); ok {
		t.Fatal("expected expired key removed by pruneExpiredLocked")
	}
}

func TestLocalTTLCache_StartsBackgroundPruner(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	t.Cleanup(c.Close)
	if c.stopBackground == nil {
		t.Fatal("expected stopBackground channel for background pruner")
	}
}

func TestLocalTTLCache_CloseIsIdempotent(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Minute, 100)
	c.Close()
	c.Close()
}
