package plugincaps

import "sync"

var (
	taxCacheInvalidatorMu sync.RWMutex
	taxCacheInvalidator   func(tenantID string)
	taxCacheBroadcaster   func(tenantID string)
)

// SetTaxCacheBroadcaster registers how a tax change reaches the other server
// processes.
func SetTaxCacheBroadcaster(fn func(tenantID string)) {
	taxCacheInvalidatorMu.Lock()
	taxCacheBroadcaster = fn
	taxCacheInvalidatorMu.Unlock()
}

// BroadcastTaxCacheInvalidation evicts tenantID's tax cache entries on the
// other server processes.
func BroadcastTaxCacheInvalidation(tenantID string) {
	taxCacheInvalidatorMu.RLock()
	fn := taxCacheBroadcaster
	taxCacheInvalidatorMu.RUnlock()
	if fn != nil && tenantID != "" {
		fn(tenantID)
	}
}

// RegisterTaxCacheInvalidator registers the process-local tax cache eviction
// callback; it is called with "" to evict every workspace. The tax module calls this during repository wiring; the server
// bus invokes InvalidateGlobalTaxCache without importing the tax module.
func RegisterTaxCacheInvalidator(fn func(tenantID string)) {
	taxCacheInvalidatorMu.Lock()
	taxCacheInvalidator = fn
	taxCacheInvalidatorMu.Unlock()
}

// InvalidateGlobalTaxCache evicts all tax cache entries for tenantID on this
// replica. No-op when no invalidator has been registered.
func InvalidateGlobalTaxCache(tenantID string) {
	taxCacheInvalidatorMu.RLock()
	fn := taxCacheInvalidator
	taxCacheInvalidatorMu.RUnlock()
	if fn != nil && tenantID != "" {
		fn(tenantID)
	}
}

// ForgetEveryTaxCache evicts every workspace's tax cache entries on this
// replica.
func ForgetEveryTaxCache() {
	taxCacheInvalidatorMu.RLock()
	fn := taxCacheInvalidator
	taxCacheInvalidatorMu.RUnlock()
	if fn != nil {
		fn("")
	}
}
