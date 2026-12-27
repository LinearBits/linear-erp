// Package rulecache remembers, for the length of one business operation, what
// the rule runner read to evaluate a rule. It imports nothing of the rule
// engine, so the stores that change a rule can clear it.
package rulecache

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// One business operation (a till sale, a return, a leave request) evaluates
// the same rules many times: a 30-line sale prices 30 lines, guards 30
// minimum prices and asks the reorder rule 30 times. Each evaluation used to
// read the rule's definition again (the company's published revision, the
// tenant and platform rows behind it) and the company's zone and secrets.
//
// Cache remembers those reads for the length of one operation. It
// lives in the operation's context and nowhere else, so it ends with the
// operation (logicinvoke.WithDecisions starts one per attempt of a transaction) and is
// never shared between requests. Every entry is keyed by the tenant and
// company of the context that reads it, so an operation that works for two
// companies keeps their rules apart. Whoever changes what a rule runs
// (publish, approve, reset, restore) calls Forget, so a later
// evaluation in the same operation reads the new definition.
type Cache struct {
	mu      sync.Mutex
	entries map[string]any
}

type cacheKey struct{}

// With returns a context whose rule evaluations share one
// RequestCache. A context that already carries one keeps it: the cache is the
// operation's, and a nested step must not start over.
func With(ctx context.Context) context.Context {
	if _, ok := ctx.Value(cacheKey{}).(*Cache); ok {
		return ctx
	}
	return context.WithValue(ctx, cacheKey{}, &Cache{entries: map[string]any{}})
}

var (
	invalidatorSeq atomic.Uint64
	invalidatorsMu sync.RWMutex
	invalidators   = map[uint64]func(tenantID, companyID string){}
	// forgetNotifier lets a cross-replica pub/sub bridge (changenotify)
	// broadcast local Forget calls to other replicas without introducing a
	// database dependency in rulecache itself.
	forgetNotifierMu sync.RWMutex
	forgetNotifier   func(ctx context.Context, tenantID, companyID string)
)

// SetForgetNotifier installs an optional callback invoked on Forget (never on
// InvalidateLocal) so cross-replica invalidation propagates without loops.
func SetForgetNotifier(fn func(ctx context.Context, tenantID, companyID string)) {
	forgetNotifierMu.Lock()
	forgetNotifier = fn
	forgetNotifierMu.Unlock()
}

// InvalidateLocal notifies only in-process subscribers for (tenantID, companyID)
// without firing the cross-replica forget notifier. Used when receiving a
// remote LISTEN/NOTIFY invalidation event.
func InvalidateLocal(tenantID, companyID string) {
	t := strings.TrimSpace(tenantID)
	c := strings.TrimSpace(companyID)
	// Noted before anything is dropped: a read that finishes in between sees it.
	recent.note(t, c)
	invalidatorsMu.RLock()
	callbacks := make([]func(string, string), 0, len(invalidators))
	for _, fn := range invalidators {
		callbacks = append(callbacks, fn)
	}
	invalidatorsMu.RUnlock()
	for _, fn := range callbacks {
		fn(t, c)
	}
}

// RegisterInvalidator subscribes fn to every Forget call so cross-request
// caches (such as resolved production rule definitions) drop their entries
// immediately on rule writes. Call the returned unregister function on shutdown.
func RegisterInvalidator(fn func(tenantID, companyID string)) (unregister func()) {
	if fn == nil {
		return func() {}
	}
	id := invalidatorSeq.Add(1)
	invalidatorsMu.Lock()
	invalidators[id] = fn
	invalidatorsMu.Unlock()
	return func() {
		invalidatorsMu.Lock()
		delete(invalidators, id)
		invalidatorsMu.Unlock()
	}
}

// Forget drops everything the operation of ctx remembered about rule
// definitions and notifies cross-request rule caches for the context's scope.
// Called after a write that changes what a rule runs. A write inside a
// transaction is announced again once it is committed: until then every other
// request still reads what was there before.
func Forget(ctx context.Context) {
	if cache, ok := ctx.Value(cacheKey{}).(*Cache); ok {
		cache.mu.Lock()
		cache.entries = map[string]any{}
		cache.mu.Unlock()
	}
	announce(ctx)
	db.AfterCommit(ctx, func() { announce(ctx) })
}

func announce(ctx context.Context) {
	scope := tenant.FromContext(ctx)
	t := strings.TrimSpace(scope.TenantID)
	c := strings.TrimSpace(scope.CompanyID)
	InvalidateLocal(t, c)
	forgetNotifierMu.RLock()
	notify := forgetNotifier
	forgetNotifierMu.RUnlock()
	if notify != nil {
		notify(ctx, t, c)
	}
}

// Load returns what load answers for (kind, key) in the tenant and company
// of ctx, loading it at most once per operation. A context without a
// Cache, or without a tenant, loads every time; a failed load is not
// remembered. The value is shared by every reader of the operation: a caller
// that changes what it gets must copy it first.
func Load[T any](ctx context.Context, kind, key string, load func() (T, error)) (T, error) {
	cache, ok := ctx.Value(cacheKey{}).(*Cache)
	scope := tenant.FromContext(ctx)
	if !ok || strings.TrimSpace(scope.TenantID) == "" {
		return load()
	}
	// The NUL separators cannot occur in an id or a rule key.
	full := kind + "\x00" + scope.TenantID + "\x00" + scope.CompanyID + "\x00" + key
	cache.mu.Lock()
	hit, found := cache.entries[full]
	cache.mu.Unlock()
	if found {
		if value, ok := hit.(T); ok {
			return value, nil
		}
	}
	value, err := load()
	if err != nil {
		return value, err
	}
	cache.mu.Lock()
	cache.entries[full] = value
	cache.mu.Unlock()
	return value, nil
}
