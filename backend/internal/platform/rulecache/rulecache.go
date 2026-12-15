// Package rulecache remembers, for the length of one business operation, what
// the rule runner read to evaluate a rule. It imports nothing of the rule
// engine, so the stores that change a rule can clear it.
package rulecache

import (
	"context"
	"strings"
	"sync"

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

// Forget drops everything the operation of ctx remembered about
// rule definitions. Called after a write that changes what a rule runs.
func Forget(ctx context.Context) {
	cache, ok := ctx.Value(cacheKey{}).(*Cache)
	if !ok {
		return
	}
	cache.mu.Lock()
	cache.entries = map[string]any{}
	cache.mu.Unlock()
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
