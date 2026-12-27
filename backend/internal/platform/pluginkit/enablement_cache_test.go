package pluginkit

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type countingReader struct {
	calls atomic.Int64
	set   map[string]bool
}

func (r *countingReader) EnabledPlugins(_ context.Context, _ string) (map[string]bool, error) {
	r.calls.Add(1)
	return r.set, nil
}

func (r *countingReader) CompanyEnabledPlugins(_ context.Context, _, _ string) (map[string]bool, error) {
	return nil, nil
}

func TestCachingEnablementReader_CachesWithinTTL(t *testing.T) {
	inner := &countingReader{set: map[string]bool{"sales": true}}
	c := NewCachingEnablementReader(inner, time.Minute)

	for i := 0; i < 5; i++ {
		got, err := c.EnabledPlugins(context.Background(), "tenant-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got["sales"] {
			t.Fatalf("expected sales enabled, got %v", got)
		}
	}
	if n := inner.calls.Load(); n != 1 {
		t.Fatalf("expected 1 inner load, got %d", n)
	}
}

func TestCachingEnablementReader_Invalidate(t *testing.T) {
	inner := &countingReader{set: map[string]bool{"sales": true}}
	c := NewCachingEnablementReader(inner, time.Minute)

	if _, err := c.EnabledPlugins(context.Background(), "tenant-1"); err != nil {
		t.Fatal(err)
	}
	c.Invalidate("tenant-1")
	if _, err := c.EnabledPlugins(context.Background(), "tenant-1"); err != nil {
		t.Fatal(err)
	}
	if n := inner.calls.Load(); n != 2 {
		t.Fatalf("expected 2 inner loads after invalidate, got %d", n)
	}
}

func TestCachingEnablementReader_SingleflightCollapsesConcurrentLoads(t *testing.T) {
	inner := &countingReader{set: map[string]bool{"sales": true}}
	c := NewCachingEnablementReader(inner, time.Minute)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.EnabledPlugins(context.Background(), "tenant-1")
		}()
	}
	wg.Wait()
	if n := inner.calls.Load(); n != 1 {
		t.Fatalf("expected concurrent loads collapsed to 1, got %d", n)
	}
}

// slowReader answers a transaction at once and everybody else when the gate
// opens.
type slowReader struct {
	countingReader
	gate chan struct{}
}

func (r *slowReader) EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error) {
	if db.TxFromContext(ctx) == nil {
		<-r.gate
	}
	return r.countingReader.EnabledPlugins(ctx, tenantID)
}

// A transaction may have begun before a toggle, and it holds a connection the
// request it would wait for may need.
func TestCachingEnablementReader_ATransactionReadsForItself(t *testing.T) {
	inner := &slowReader{countingReader: countingReader{set: map[string]bool{"sales": true}}, gate: make(chan struct{})}
	c := NewCachingEnablementReader(inner, time.Minute)
	open := sync.OnceFunc(func() { close(inner.gate) })
	// A transaction that waits after all is let go, and fails the count below.
	defer time.AfterFunc(5*time.Second, open).Stop()
	inTx := db.ContextWithTx(context.Background(), struct{ pgx.Tx }{})
	read := func(ctx context.Context) {
		t.Helper()
		if got, err := c.EnabledPlugins(ctx, "tenant-1"); err != nil || !got["sales"] {
			t.Fatalf("read %v, %v", got, err)
		}
	}

	waiting := make(chan struct{})
	go func() {
		defer close(waiting)
		_, _ = c.EnabledPlugins(context.Background(), "tenant-1")
	}()
	read(inTx)
	read(inTx)
	if n := inner.calls.Load(); n != 2 {
		t.Fatalf("%d reads for two questions in a transaction, want its answers not kept", n)
	}
	open()
	<-waiting
	read(inTx)
	if n := inner.calls.Load(); n != 3 {
		t.Fatalf("%d reads, want a transaction to use what another request found", n)
	}
}

func TestNewCachingEnablementReader_NilInner(t *testing.T) {
	if c := NewCachingEnablementReader(nil, time.Minute); c != nil {
		t.Fatalf("expected nil wrapper for nil inner, got %v", c)
	}
}

// blockingReader parks EnabledPlugins until released, so tests can interleave
// an Invalidate with an in-flight load.
type blockingReader struct {
	started chan struct{} // closed when a load has begun
	release chan struct{} // load returns once this closes
	calls   atomic.Int64
	mu      sync.Mutex
	sets    []map[string]bool // returned in call order; last one repeats
}

func (r *blockingReader) CompanyEnabledPlugins(context.Context, string, string) (map[string]bool, error) {
	return r.EnabledPlugins(context.Background(), "")
}

func (r *blockingReader) EnabledPlugins(context.Context, string) (map[string]bool, error) {
	n := int(r.calls.Add(1))
	if n == 1 {
		close(r.started)
		<-r.release
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := n - 1
	if idx >= len(r.sets) {
		idx = len(r.sets) - 1
	}
	return r.sets[idx], nil
}

// A toggle that commits while a load is in flight must not be masked by that
// load's stale snapshot: Invalidate bumps the tenant generation, so the
// in-flight result is served to its waiters but NOT cached, and the next read
// loads the post-toggle state.
func TestCachingEnablementReader_InvalidateDuringInflightLoadIsNotMaskedByStaleStore(t *testing.T) {
	inner := &blockingReader{
		started: make(chan struct{}),
		release: make(chan struct{}),
		sets: []map[string]bool{
			{"sales": true},  // pre-toggle snapshot, read before the toggle commits
			{"sales": false}, // post-toggle state
		},
	}
	c := NewCachingEnablementReader(inner, time.Minute)

	firstDone := make(chan map[string]bool, 1)
	go func() {
		got, err := c.EnabledPlugins(context.Background(), "tenant-1")
		if err != nil {
			t.Errorf("first load: %v", err)
		}
		firstDone <- got
	}()

	<-inner.started          // the stale load is now reading the DB
	c.Invalidate("tenant-1") // toggle commits and invalidates mid-load
	close(inner.release)     // stale load completes AFTER the invalidation

	if got := <-firstDone; !got["sales"] {
		t.Fatalf("in-flight waiters should still see the snapshot they raced with, got %v", got)
	}

	// The stale snapshot must not have been cached: this read must hit the
	// inner reader again and observe the post-toggle state.
	got, err := c.EnabledPlugins(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if got["sales"] {
		t.Fatalf("expected post-toggle state (sales disabled), got stale cached %v", got)
	}
	if n := inner.calls.Load(); n != 2 {
		t.Fatalf("expected 2 inner loads (stale + fresh), got %d", n)
	}
}

// Invalidate lets a fresh load start while the stale one is still reading. The
// fresh load stores first; the stale load must then not put its pre-toggle
// snapshot over it (it did, once the fresh store had reset the generation).
func TestCachingEnablementReader_StaleLoadFinishingLastDoesNotOverwriteTheFreshEntry(t *testing.T) {
	inner := &blockingReader{
		started: make(chan struct{}),
		release: make(chan struct{}),
		sets: []map[string]bool{
			{"sales": true},  // pre-toggle snapshot of the first, slow load
			{"sales": false}, // post-toggle state
		},
	}
	c := NewCachingEnablementReader(inner, time.Minute)

	staleDone := make(chan struct{})
	go func() {
		defer close(staleDone)
		if _, err := c.EnabledPlugins(context.Background(), "tenant-1"); err != nil {
			t.Errorf("stale load: %v", err)
		}
	}()
	<-inner.started
	c.Invalidate("tenant-1")

	// A request after the toggle loads and caches the post-toggle state while
	// the first load is still parked.
	if got, err := c.EnabledPlugins(context.Background(), "tenant-1"); err != nil || got["sales"] {
		t.Fatalf("fresh load = %v, %v; want sales disabled", got, err)
	}
	close(inner.release)
	<-staleDone

	got, err := c.EnabledPlugins(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if got["sales"] {
		t.Fatalf("the stale snapshot replaced the fresh entry: %v", got)
	}
	if n := inner.calls.Load(); n != 2 {
		t.Fatalf("expected the fresh entry to be served from cache (2 inner loads), got %d", n)
	}
}
