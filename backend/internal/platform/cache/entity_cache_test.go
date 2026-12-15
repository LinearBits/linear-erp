package cache

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	return New(rdb), mr
}

// "Category" is a short-TTL (cacheable) entity per shortTTLEntities.

func TestFilterKey_TypeCollisionDistinct(t *testing.T) {
	boolKey, ok := filterKey(map[string]any{"active": true})
	if !ok {
		t.Fatal("expected bool filter to be cacheable")
	}
	strKey, ok := filterKey(map[string]any{"active": "true"})
	if !ok {
		t.Fatal("expected string filter to be cacheable")
	}
	if boolKey == strKey {
		t.Errorf("bool true and string \"true\" must not share a filter key: %q == %q", boolKey, strKey)
	}

	intKey, _ := filterKey(map[string]any{"id": 1})
	intStrKey, _ := filterKey(map[string]any{"id": "1"})
	if intKey == intStrKey {
		t.Errorf("int 1 and string \"1\" must not share a filter key: %q == %q", intKey, intStrKey)
	}
}

func TestFilterKey_Deterministic(t *testing.T) {
	a, _ := filterKey(map[string]any{"a": 1, "b": "x"})
	b, _ := filterKey(map[string]any{"b": "x", "a": 1})
	if a != b {
		t.Errorf("filterKey must be order-independent: %q != %q", a, b)
	}
}

func TestFilterKey_Bounds(t *testing.T) {
	// >10 keys rejected
	big := map[string]any{}
	for i := 0; i < 11; i++ {
		big[string(rune('a'+i))] = i
	}
	if _, ok := filterKey(big); ok {
		t.Error("expected >10 keys to be rejected")
	}

	// oversized key rejected
	longKey := make([]byte, 65)
	for i := range longKey {
		longKey[i] = 'k'
	}
	if _, ok := filterKey(map[string]any{string(longKey): 1}); ok {
		t.Error("expected >64-char key to be rejected")
	}

	// empty filters are cacheable
	if _, ok := filterKey(map[string]any{}); !ok {
		t.Error("empty filters should be cacheable")
	}
}

func TestEntityListSizeInKey(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"status": "active"}

	// cache 25 rows at size 25, offset 0
	rows25 := make([]map[string]any, 25)
	for i := range rows25 {
		rows25[i] = map[string]any{"id": i}
	}
	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows25, 25, 25, 0, v)

	// hit at size 25, offset 0
	got, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	if !ok || len(got) != 25 {
		t.Fatalf("size 25: ok=%v len=%d, want hit/25", ok, len(got))
	}

	// MISS at size 200 (different size => different key, no truncation served)
	_, _, ok, _ = s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 200, 0)
	if ok {
		t.Error("size 200 must be a cache miss when only size 25 was cached")
	}
}

func TestEntityListOffsetInKey(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"status": "active"}
	rows := []map[string]any{{"id": "p1"}}

	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows, 1, 25, 0, v)

	// hit at offset 0
	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0); !ok {
		t.Fatal("expected hit at offset 0")
	}
	// MISS at offset 25 (page 2)
	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 25); ok {
		t.Error("offset 25 must be a cache miss when only offset 0 was cached")
	}
}

func TestEntityListEmptyResultCached(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"q": "no-match"}

	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, []map[string]any{}, 0, 25, 0, v)

	got, total, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	if !ok {
		t.Fatal("empty result set should round-trip as a cache hit")
	}
	if len(got) != 0 || total != 0 {
		t.Errorf("got len=%d total=%d, want 0/0", len(got), total)
	}
}

func TestInvalidateEntityListBumpsVersion(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"status": "active"}
	rows := []map[string]any{{"id": 1}}

	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows, 1, 25, 0, v)

	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0); !ok {
		t.Fatal("expected hit before invalidation")
	}

	s.InvalidateEntityList(ctx, "t1", "c1", "Category")

	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0); ok {
		t.Error("expected miss after version bump invalidation")
	}
}

func TestSetEntityListAtomicSkipsOnVersionChange(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"status": "active"}
	rows := []map[string]any{{"id": 1}}

	// fetch version, then a concurrent write bumps it before we set
	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.InvalidateEntityList(ctx, "t1", "c1", "Category") // version now v+1

	// writing with stale expectedVersion must be skipped
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows, 1, 25, 0, v)

	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0); ok {
		t.Error("stale-version write should be skipped (CAS), expected miss")
	}

	// writing at the current version succeeds
	_, _, _, v2 := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows, 1, 25, 0, v2)
	if _, _, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 25, 0); !ok {
		t.Error("write at current version should succeed")
	}
}

func TestShortTTLWrapperRoundTrip(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{}
	rows := []map[string]any{{"id": "a"}, {"id": "b"}}

	_, _, _, v := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 50, 0)
	s.SetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, rows, 999, 50, 0, v)

	got, total, ok, _ := s.GetEntityListWithTotal(ctx, "Category", "t1", "c1", filters, 50, 0)
	if !ok {
		t.Fatal("expected hit")
	}
	if total != 999 {
		t.Errorf("total = %d, want 999 (size-independent total preserved)", total)
	}
	if len(got) != 2 {
		t.Errorf("items len = %d, want 2", len(got))
	}
}

func TestGetOrFetch_SingleflightCollapsesMisses(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	var calls int32
	fetch := func(ctx context.Context) (string, error) {
		// simulate slow backing store so concurrent callers overlap
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&calls, 1)
		return "value", nil
	}

	const n = 20
	done := make(chan string, n)
	for i := 0; i < n; i++ {
		go func() {
			v, err := GetOrFetch(ctx, s, "sf:key", time.Minute, fetch)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			done <- v
		}()
	}
	for i := 0; i < n; i++ {
		if v := <-done; v != "value" {
			t.Errorf("got %q, want value", v)
		}
	}
	if c := atomic.LoadInt32(&calls); c != 1 {
		t.Errorf("fetchFn called %d times, want 1 (singleflight should collapse)", c)
	}
}

// The shared fetch runs on the context of the request that leads the flight.
// When that client disconnected, every other request waiting on the same key
// failed with "context canceled" although its own client was still there.
func TestGetOrFetch_WaiterSurvivesACancelledLeader(t *testing.T) {
	s, _ := newTestStore(t)
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	leaderFetching := make(chan struct{})
	waiterJoined := make(chan struct{})

	fetch := func(ctx context.Context) (string, error) {
		if ctx == leaderCtx {
			close(leaderFetching)
			<-waiterJoined
			cancelLeader()
			return "", ctx.Err()
		}
		return "value", nil
	}

	leaderErr := make(chan error, 1)
	go func() {
		_, err := GetOrFetch(leaderCtx, s, "sf:cancelled-leader", time.Minute, fetch)
		leaderErr <- err
	}()
	<-leaderFetching

	waiter := make(chan error, 1)
	var got string
	go func() {
		var err error
		got, err = GetOrFetch(context.Background(), s, "sf:cancelled-leader", time.Minute, fetch)
		waiter <- err
	}()
	// Let the waiter join the flight before the leader gives up.
	time.Sleep(50 * time.Millisecond)
	close(waiterJoined)

	if err := <-leaderErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("leader err = %v, want its own cancellation", err)
	}
	if err := <-waiter; err != nil || got != "value" {
		t.Fatalf("waiter got %q, %v; want the value fetched on its own context", got, err)
	}
}

func TestGetEntityListOrFetch_SingleflightCollapsesMisses(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()
	filters := map[string]any{"status": "active"}

	var calls int32
	fetch := func(ctx context.Context, _ int64) ([]map[string]any, int64, error) {
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&calls, 1)
		return []map[string]any{{"id": "p1"}}, 1, nil
	}

	const n = 20
	done := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			_, _, err := s.GetEntityListOrFetch(ctx, "Category", "t1", "c1", filters, 25, 0, fetch)
			done <- err
		}()
	}
	for i := 0; i < n; i++ {
		if err := <-done; err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if c := atomic.LoadInt32(&calls); c != 1 {
		t.Errorf("fetchFn called %d times, want 1 (singleflight should collapse)", c)
	}
}
