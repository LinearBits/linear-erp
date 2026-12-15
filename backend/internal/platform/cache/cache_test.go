package cache

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestStore_NilRedis_NoPanic(t *testing.T) {
	s := New(nil)

	_, ok := Get[string](context.Background(), s, "key")
	if ok {
		t.Error("Get on nil redis should return false")
	}

	Set(context.Background(), s, "key", "value", time.Minute)
	s.Invalidate(context.Background(), "key")
	s.InvalidatePattern(context.Background(), "key*")

	if s.Available() {
		t.Error("Available() should be false with nil redis")
	}
}

func TestGetOrFetch_NilStore_CallsFetchFn(t *testing.T) {
	s := New(nil)
	called := false
	val, err := GetOrFetch(context.Background(), s, "key", time.Minute, func(ctx context.Context) (string, error) {
		called = true
		return "hello", nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Error("fetchFn should have been called when store is nil")
	}
	if val != "hello" {
		t.Errorf("got %q, want %q", val, "hello")
	}
}

func TestGetOrFetch_NilStore_PropagatesError(t *testing.T) {
	s := New(nil)
	_, err := GetOrFetch(context.Background(), s, "key", time.Minute, func(ctx context.Context) (string, error) {
		return "", fmt.Errorf("db error")
	})
	if err == nil {
		t.Fatal("expected error from fetchFn to propagate")
	}
	if err.Error() != "db error" {
		t.Errorf("got error %q, want %q", err.Error(), "db error")
	}
}

func TestGetOrFetchFenced_ExpiredTokenRejectsDelayedPopulate(t *testing.T) {
	s, mr := newTestStore(t)
	ctx := context.Background()
	const key = "crud:Product:t1:p1"
	itemTTL := time.Second

	got, err := GetOrFetchFenced(ctx, s, key, itemTTL, func(context.Context) (string, error) {
		return "old", nil
	})
	if err != nil || got != "old" {
		t.Fatalf("initial GetOrFetchFenced = %q, %v", got, err)
	}
	oldToken := s.rdb.Get(ctx, cacheFenceKey(key)).Val()
	if oldToken == "" {
		t.Fatal("expected initialized fence token")
	}
	if ttl := mr.TTL(cacheFenceKey(key)); ttl <= itemTTL || ttl > cacheFenceTTL(itemTTL) {
		t.Fatalf("fence TTL = %v, want bounded TTL above item TTL", ttl)
	}

	mr.FastForward(cacheFenceTTL(itemTTL) + time.Second)
	if mr.Exists(cacheFenceKey(key)) {
		t.Fatal("expired fence token was retained")
	}
	setIfFenceToken(ctx, s, key, oldToken, "delayed-stale", itemTTL)
	if mr.Exists(key) {
		t.Fatal("a delayed writer populated the cache after its token expired")
	}

	Set(ctx, s, key, "orphan-stale", time.Hour)
	fetched := false
	got, err = GetOrFetchFenced(ctx, s, key, itemTTL, func(context.Context) (string, error) {
		fetched = true
		return "fresh", nil
	})
	if err != nil || got != "fresh" || !fetched {
		t.Fatalf("read after token expiry = %q, %v, fetched=%v", got, err, fetched)
	}
	newToken := s.rdb.Get(ctx, cacheFenceKey(key)).Val()
	if newToken == "" || newToken == oldToken {
		t.Fatalf("reinitialized token = %q, old token = %q", newToken, oldToken)
	}
}

func TestGetOrFetchFenced_FenceNamespaceDoesNotCollideWithSuffixKeys(t *testing.T) {
	for _, suffix := range []string{":fence", ":generation"} {
		t.Run(suffix, func(t *testing.T) {
			s, _ := newTestStore(t)
			ctx := context.Background()
			key := "crud:Product:t1:p1"
			suffixKey := key + suffix

			if _, err := GetOrFetchFenced(ctx, s, key, time.Minute, func(context.Context) (string, error) {
				return "primary", nil
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := GetOrFetchFenced(ctx, s, suffixKey, time.Minute, func(context.Context) (string, error) {
				return "suffix-value", nil
			}); err != nil {
				t.Fatal(err)
			}

			s.InvalidateFenced(ctx, key, time.Minute)
			fetched := false
			got, err := GetOrFetchFenced(ctx, s, suffixKey, time.Minute, func(context.Context) (string, error) {
				fetched = true
				return "unexpected", nil
			})
			if err != nil || got != "suffix-value" || fetched {
				t.Fatalf("suffix-key cache was corrupted: got=%q err=%v fetched=%v", got, err, fetched)
			}
		})
	}
}
