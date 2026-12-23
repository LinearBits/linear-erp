package http

import (
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type tenantRouteClassification struct {
	path     string
	pathNorm string
	entity   entityRouteClassification
}

type entityRouteClassification struct {
	name   string
	path   string
	valid  bool
	scoped bool
}

type tenantLookupCache struct {
	mu         sync.RWMutex
	entries    map[string]cacheEntry
	ttl        time.Duration
	maxEntries int
}

func newTenantLookupCache(ttl time.Duration, maxEntries int) *tenantLookupCache {
	return &tenantLookupCache{
		entries:    make(map[string]cacheEntry),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

func (c *tenantLookupCache) lookup(tenantID string, now time.Time) (cacheEntry, bool) {
	c.mu.RLock()
	entry, found := c.entries[tenantID]
	c.mu.RUnlock()
	if !found || now.After(entry.expiry) {
		return cacheEntry{}, false
	}
	return entry, true
}

func (c *tenantLookupCache) store(tenantID string, allowed bool, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruneLocked(now)
	c.entries[tenantID] = cacheEntry{allowed: allowed, expiry: now.Add(c.ttl)}
}

func (c *tenantLookupCache) delete(tenantID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, tenantID)
}

func (c *tenantLookupCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

func (c *tenantLookupCache) pruneLocked(now time.Time) {
	if len(c.entries) < c.maxEntries {
		return
	}
	for k, v := range c.entries {
		if now.After(v.expiry) {
			delete(c.entries, k)
		}
	}
	if len(c.entries) < c.maxEntries {
		return
	}
	overflow := len(c.entries) - c.maxEntries + 1
	for k := range c.entries {
		delete(c.entries, k)
		overflow--
		if overflow <= 0 {
			break
		}
	}
}

func classifyTenantRoute(path string) tenantRouteClassification {
	path = strings.TrimSuffix(path, "/")
	pathNorm := path
	if strings.HasPrefix(path, "/api/v1") {
		pathNorm = "/" + strings.TrimPrefix(strings.TrimPrefix(path, "/api/v1"), "/")
	}
	return tenantRouteClassification{
		path:     path,
		pathNorm: pathNorm,
		entity:   classifyEntityRoute(pathNorm),
	}
}

func (c tenantRouteClassification) allowsWithoutTenant(scope tenant.Scope) bool {
	if c.isAuthRouteWithoutTenant() {
		return true
	}
	if c.isPlatformSuperuserRouteWithoutTenant() || isPlatformLogicAPIPath(c.pathNorm) {
		return scope.IsPlatformSuperUser()
	}
	return scope.IsPlatformSuperUser() && c.entity.allowsPlatformSuperuserWithoutTenant(c.pathNorm)
}

func (c tenantRouteClassification) isAuthRouteWithoutTenant() bool {
	return isAuthPathWithoutTenant(c.path, c.pathNorm)
}

func (c tenantRouteClassification) isPlatformSuperuserRouteWithoutTenant() bool {
	return platformSuperuserRoutesWithoutTenant[c.path] || platformSuperuserRoutesWithoutTenant[c.pathNorm]
}

func classifyEntityRoute(pathNorm string) entityRouteClassification {
	const prefix = "/entities/"
	if !strings.HasPrefix(pathNorm, prefix) {
		return entityRouteClassification{}
	}
	rest := strings.TrimPrefix(pathNorm, prefix)
	if rest == "" {
		return entityRouteClassification{}
	}
	entity := strings.Split(rest, "/")[0]
	entity = strings.Split(entity, "?")[0]
	entity = strings.TrimSpace(entity)
	if entity == "" {
		return entityRouteClassification{}
	}
	return entityRouteClassification{
		name:   entity,
		path:   prefix + entity,
		valid:  true,
		scoped: entitypolicy.IsTenantScoped(entity),
	}
}

func (c entityRouteClassification) allowsPlatformSuperuserWithoutTenant(pathNorm string) bool {
	if !c.valid {
		return false
	}
	if authPathsWithoutTenant[c.path] || authPathsWithoutTenant[pathNorm] {
		return true
	}
	if platformSuperuserCrossTenantEntities[entitypolicy.NormalizeEntity(c.name)] {
		return true
	}
	return !c.scoped
}
