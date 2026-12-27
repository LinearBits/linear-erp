package rulecache

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Shared keeps what production runs between requests, per tenant and company,
// and drops it when Forget says that it changed. A change counts for every
// request that begins after it: a read that began before the change, or inside
// a transaction whose snapshot may be older than it, answers its own caller
// and is not kept for the others.
type Shared[V any] struct {
	entries    *cache.LocalTTLCache[string, V]
	flight     singleflight.Group
	unregister func()
	closeOnce  sync.Once
}

// NewShared returns a cache of at most maxEntries values. ttl bounds how long
// a value lives when no change is heard of (a replica that lost its listener).
func NewShared[V any](ttl time.Duration, maxEntries int) *Shared[V] {
	s := &Shared[V]{entries: cache.NewLocalTTLCache[string, V](ttl, maxEntries)}
	s.unregister = RegisterInvalidator(s.drop)
	return s
}

func (s *Shared[V]) drop(tenantID, companyID string) {
	prefix := scopePrefix(tenantID, companyID)
	s.entries.RemoveWhere(func(key string) bool { return strings.HasPrefix(key, prefix) })
}

// Load returns the value of key for the tenant and company of ctx, reading it
// when it is not kept. Errors are not kept. A nil Shared keeps nothing.
func (s *Shared[V]) Load(ctx context.Context, key string, load func() (V, error)) (V, error) {
	scope := tenant.FromContext(ctx)
	if s == nil || strings.TrimSpace(scope.TenantID) == "" {
		return load()
	}
	full := scope.TenantID + sep + scope.CompanyID + sep + key
	if hit, ok := s.entries.Get(time.Now(), full); ok {
		return hit, nil
	}
	began := time.Now()
	inTx := db.TxFromContext(ctx) != nil
	if inTx {
		var known bool
		if began, known = db.TxBegan(ctx); !known {
			began = time.Now().Add(-oldestSnapshot)
		}
	}
	seen := recent.last(scope.TenantID, scope.CompanyID)
	if seen.After(began) {
		return load()
	}
	keep := func() (V, error) {
		value, err := load()
		overtaken := func() bool { return recent.last(scope.TenantID, scope.CompanyID).After(began) }
		if err != nil || overtaken() {
			return value, err
		}
		s.entries.Set(time.Now(), full, value)
		// A change that came in between was noted before it dropped anything.
		if overtaken() {
			s.entries.RemoveWhere(func(key string) bool { return key == full })
		}
		return value, nil
	}
	// A transaction holds a connection. Waiting with it for a request that may
	// be waiting for a connection could stop them both.
	if inTx {
		return keep()
	}
	// The change a read follows is part of what it is shared under, so a
	// request that begins after a change never waits for a read from before it.
	flight := full + sep + strconv.FormatInt(seen.UnixNano(), 36)
	own := false
	got, err, _ := s.flight.Do(flight, func() (any, error) {
		own = true
		return keep()
	})
	if err != nil && !own {
		// The request this one waited for failed, which may be its own affair:
		// its caller went away.
		return keep()
	}
	value, _ := got.(V)
	return value, err
}

// Close ends the cache's work.
func (s *Shared[V]) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.unregister()
		s.entries.Close()
	})
}

// The separator cannot occur in an id or a rule key.
const sep = "\x00"

func scopePrefix(tenantID, companyID string) string {
	switch {
	case tenantID == "":
		return ""
	case companyID == "":
		return tenantID + sep
	}
	return tenantID + sep + companyID + sep
}

// oldestSnapshot is how far back a running transaction may still be reading.
const oldestSnapshot = time.Minute

// recent remembers when a scope last changed, for as long as a transaction
// from before the change may be running.
var recent = changes{at: map[string]time.Time{}}

type changes struct {
	mu sync.Mutex
	at map[string]time.Time
}

func (c *changes) note(tenantID, companyID string) {
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	for scope, at := range c.at {
		if now.Sub(at) > oldestSnapshot {
			delete(c.at, scope)
		}
	}
	c.at[scopePrefix(tenantID, companyID)] = now
}

// last is the latest change that touched the scope, zero when none is recent.
func (c *changes) last(tenantID, companyID string) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	var latest time.Time
	for _, scope := range []string{"", scopePrefix(tenantID, ""), scopePrefix(tenantID, companyID)} {
		if at := c.at[scope]; at.After(latest) {
			latest = at
		}
	}
	return latest
}
