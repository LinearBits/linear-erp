package cache

import (
	"context"
	"testing"
	"time"
)

func TestFilterKeysCannotCollideThroughSeparators(t *testing.T) {
	a, okA := filterKey(map[string]any{"a": "b,c=string:d"})
	b, okB := filterKey(map[string]any{"a": "b", "c": "d"})
	if !okA || !okB || a == b {
		t.Fatalf("distinct filters share a cache key: %q, %q", a, b)
	}
}

func TestFetchResultsAreIndependentMutableObjects(t *testing.T) {
	s := New(nil)
	original := map[string]any{"id": "p1", "details": map[string]any{"secret": "value"}}
	fetch := func(context.Context) (map[string]any, error) { return original, nil }
	a, err := GetOrFetch(context.Background(), s, "product:p1", time.Minute, fetch)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GetOrFetch(context.Background(), s, "product:p1", time.Minute, fetch)
	if err != nil {
		t.Fatal(err)
	}
	delete(a, "id")
	delete(a["details"].(map[string]any), "secret")
	if b["id"] != "p1" || b["details"].(map[string]any)["secret"] != "value" || original["id"] != "p1" {
		t.Fatal("field permission filtering mutated another caller's result")
	}
}

func TestEntityEmptyFetchResultIsCached(t *testing.T) {
	s, _ := newTestStore(t)
	count := 0
	fetch := func(context.Context, int64) ([]map[string]any, int64, error) {
		count++
		return []map[string]any{}, 0, nil
	}
	for i := 0; i < 2; i++ {
		if _, _, err := s.GetEntityListOrFetch(context.Background(), "Category", "t1", "c1", nil, 50, 0, fetch); err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("empty data fetched %d times", count)
	}
}

func TestReadThroughNilFetchReturnsErrorInsteadOfPanic(t *testing.T) {
	if _, err := GetOrFetch[any](context.Background(), nil, "key", time.Minute, nil); err == nil {
		t.Fatal("nil fetch callback accepted")
	}
	if _, err := GetOrFetchFenced[any](context.Background(), nil, "key", time.Minute, nil); err == nil {
		t.Fatal("nil fenced fetch callback accepted")
	}
	if value, err := GetOrFetch[any](context.Background(), New(nil), "key", time.Minute, func(context.Context) (any, error) { return nil, nil }); err != nil || value != nil {
		t.Fatalf("nil interface value rejected: %v, %v", value, err)
	}
}

func TestLocalTTLCacheExpiresAtExactDeadline(t *testing.T) {
	c := NewLocalTTLCache[string, int](time.Second, 10)
	t.Cleanup(c.Close)
	now := time.Unix(1000, 0)
	c.Set(now, "permission", 1)
	if _, ok := c.Get(now.Add(time.Second), "permission"); ok {
		t.Fatal("expired permission cache entry returned")
	}
	c.Set(now, "permission", 1)
	c.mu.Lock()
	c.pruneExpiredLocked(now.Add(time.Second))
	n := len(c.entries)
	c.mu.Unlock()
	if n != 0 {
		t.Fatal("expired permission cache entry not pruned")
	}
}
