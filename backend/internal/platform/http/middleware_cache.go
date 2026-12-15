package http

import (
	"time"
)

// cacheEntry is a generic holder for middleware results with an expiry.
type cacheEntry struct {
	allowed bool
	expiry  time.Time
}

const (
	// defaultMiddlewareCacheTTL is the standard duration for caching access/tenant checks.
	defaultMiddlewareCacheTTL = 5 * time.Minute
)
