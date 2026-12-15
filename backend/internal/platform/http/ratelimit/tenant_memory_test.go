package ratelimit

import "testing"

func TestTenantRateLimiterCloseIsIdempotent(t *testing.T) {
	rl := NewTenantRateLimiter(60)
	rl.Close()
	rl.Close()
}
