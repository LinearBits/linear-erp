package plugincaps

import "sync"

// TaxCacheInvalidationChannel is the Redis pub/sub channel used to broadcast
// tax cache invalidation events to all running instances.
const TaxCacheInvalidationChannel = "tax:cache:invalidate"

var (
	taxCacheInvalidatorMu sync.RWMutex
	taxCacheInvalidator   func(tenantID string)
)

// RegisterTaxCacheInvalidator registers the process-local tax cache eviction
// callback. The tax module calls this during repository wiring; platform HTTP
// subscribers invoke InvalidateGlobalTaxCache without importing the tax module.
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
