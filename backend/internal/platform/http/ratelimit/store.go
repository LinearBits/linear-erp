package ratelimit

// redisFailFallbackFraction is the fraction of the configured limit applied by the
// per-instance in-memory limiter when a configured Redis backend FAILS at runtime.
//
// Rationale: the in-memory fallback is per-instance, so N pods each allowing the
// full limit yields an effective global budget of limit*N. In a multi-instance
// deployment that expected distributed (Redis) limiting, a Redis outage would
// therefore loosen the global limit by the instance count. Applying only a small
// fraction (with a floor of 1) keeps the aggregate budget near the intended limit
// even with several pods, trading a little legitimate throughput for abuse safety
// during the outage. This does NOT affect the rdb==nil case (intentional single-
// instance / Redis-disabled operation) or the normal Redis-available happy path.
const redisFailFallbackFraction = 10 // 10% of the configured limit

// fallbackLimit derives the stricter per-instance budget from a configured limit.
func fallbackLimit(requestsPerMinute int) int {
	return maxInt(1, requestsPerMinute/redisFailFallbackFraction)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
