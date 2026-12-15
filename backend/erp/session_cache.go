package erp

import (
	"container/list"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

const (
	sessionClaimsCacheTTL = 10 * time.Second
	sessionClaimsCacheMax = 4096
)

// sessionKind names which way a request reached ERP (see
// resolveRequestSessionClaims).
type sessionKind uint8

const (
	sessionPlatform sessionKind = iota + 1
	sessionWorkspace
	sessionUnscoped
)

type sessionKey struct {
	kind      sessionKind
	email     string
	profileID string
	tenantID  string
	companyID string
	delegated bool
}

type cachedSessionClaims struct {
	claims    *claims.Claims
	expiresAt time.Time
	order     *list.Element
}

// sessionClaimsCache spares a member's burst of requests the account lookup.
// Entries live briefly, and anything that changes a member's access (joining
// a workspace, provisioning one) forgets their entries at once.
type sessionClaimsCache struct {
	mu         sync.RWMutex
	entries    map[sessionKey]cachedSessionClaims
	order      list.List
	generation uint64
}

func newSessionClaimsCache() *sessionClaimsCache {
	return &sessionClaimsCache{entries: make(map[sessionKey]cachedSessionClaims)}
}

func (c *sessionClaimsCache) get(key sessionKey, now time.Time) (*claims.Claims, uint64) {
	if c == nil {
		return nil, 0
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	generation := c.generation
	c.mu.RUnlock()
	if !ok || !now.Before(entry.expiresAt) {
		return nil, generation
	}
	cp := *entry.claims
	cp.Companies = slices.Clone(entry.claims.Companies)
	cp.IssuedAt = jwt.NewNumericDate(now)
	return &cp, generation
}

func (c *sessionClaimsCache) set(key sessionKey, cl *claims.Claims, now time.Time, generation uint64) {
	if c == nil || cl == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if generation != c.generation {
		return
	}
	if entry, ok := c.entries[key]; ok {
		if expiresAt := now.Add(sessionClaimsCacheTTL); entry.expiresAt.After(expiresAt) {
			return
		}
		c.remove(key, entry)
	} else if len(c.entries) >= sessionClaimsCacheMax {
		oldest := c.order.Front().Value.(sessionKey)
		c.remove(oldest, c.entries[oldest])
	}
	cp := *cl
	cp.Companies = slices.Clone(cl.Companies)
	c.entries[key] = cachedSessionClaims{
		claims: &cp, expiresAt: now.Add(sessionClaimsCacheTTL), order: c.order.PushBack(key),
	}
}

func (c *sessionClaimsCache) remove(key sessionKey, entry cachedSessionClaims) {
	c.order.Remove(entry.order)
	delete(c.entries, key)
}

// forget drops every cached session of the member with this email.
func (c *sessionClaimsCache) forget(email string) {
	if c == nil || email == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	for k, entry := range c.entries {
		if k.email == email {
			c.remove(k, entry)
		}
	}
}

// forgetTenant drops cached workspace/platform sessions scoped to tenantID.
func (c *sessionClaimsCache) forgetTenant(tenantID string) {
	if c == nil || tenantID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	for k, entry := range c.entries {
		if k.tenantID == tenantID {
			c.remove(k, entry)
		}
	}
}

// forgetAll drops all cached session claims across all tenants and members.
func (c *sessionClaimsCache) forgetAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation++
	clear(c.entries)
	c.order.Init()
}
