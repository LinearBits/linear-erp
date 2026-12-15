package cache

import (
	"context"
	"testing"
	"time"
)

func TestInvalidationsReachRedisWhileMarkedOffline(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()
	if err := mr.Set("item", "stale"); err != nil {
		t.Fatal(err)
	}
	store.markOffline()
	store.Invalidate(ctx, "item")
	if mr.Exists("item") {
		t.Fatal("Invalidate skipped the delete while the store was marked offline")
	}
	store.InvalidateEntityList(ctx, "t1", "c1", "Category")
	if got, _ := mr.Get(entityListVersionKey("t1", cacheCompanyID("Category", "c1"), "Category")); got != "1" {
		t.Fatalf("list version = %q, want 1", got)
	}
	if err := mr.Set("fenced", "stale"); err != nil {
		t.Fatal(err)
	}
	store.InvalidateFenced(ctx, "fenced", time.Minute)
	if mr.Exists("fenced") {
		t.Fatal("InvalidateFenced skipped the delete while the store was marked offline")
	}
	for _, key := range []string{"report:1", "report:2"} {
		if err := mr.Set(key, "stale"); err != nil {
			t.Fatal(err)
		}
	}
	store.InvalidatePattern(ctx, "report:*")
	if mr.Exists("report:1") || mr.Exists("report:2") {
		t.Fatal("InvalidatePattern skipped the delete while the store was marked offline")
	}
}

func TestCallerCancellationDoesNotTakeCacheOffline(t *testing.T) {
	store, _ := newTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	steps := map[string]func(){
		"Invalidate":           func() { store.Invalidate(ctx, "item") },
		"InvalidateFenced":     func() { store.InvalidateFenced(ctx, "item", time.Minute) },
		"InvalidatePattern":    func() { store.InvalidatePattern(ctx, "item:*") },
		"InvalidateEntityList": func() { store.InvalidateEntityList(ctx, "t1", "c1", "Category") },
		"Get":                  func() { Get[string](ctx, store, "item") },
		"Set":                  func() { Set(ctx, store, "item", "v", time.Minute) },
		"fence token":          func() { store.cacheFenceToken(ctx, "item", time.Minute) },
		"list version":         func() { store.entityListVersion(ctx, "t1", "c1", "Category") },
	}
	for name, step := range steps {
		step()
		if store.isOffline() {
			t.Fatalf("a cancelled caller of %s marked the cache offline", name)
		}
	}
}
