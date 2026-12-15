package cache

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	cacheHits = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_cache_hits_total",
		Help: "Total number of cache hits",
	}, []string{"bucket"})
	cacheMisses = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_cache_misses_total",
		Help: "Total number of cache misses",
	}, []string{"bucket"})
	cacheErrors = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_cache_errors_total",
		Help: "Total number of cache errors",
	}, []string{"bucket"})
)

// RecordCacheHit records a cache hit for the given key bucket. An empty bucket
// is recorded under "unknown" to keep cardinality bounded.
func RecordCacheHit(bucket string) { cacheHits.WithLabelValues(normalizeBucket(bucket)).Inc() }

// RecordCacheMiss records a cache miss for the given key bucket.
func RecordCacheMiss(bucket string) { cacheMisses.WithLabelValues(normalizeBucket(bucket)).Inc() }

// RecordCacheError records a cache error for the given key bucket.
func RecordCacheError(bucket string) { cacheErrors.WithLabelValues(normalizeBucket(bucket)).Inc() }

func normalizeBucket(bucket string) string {
	if bucket == "" {
		return "unknown"
	}
	return bucket
}
