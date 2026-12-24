package ratelimit

import (
	"testing"
	"time"
)

func TestKeyedRateLimiter_CloseStopsSweepLoop(t *testing.T) {
	limiter := newKeyedRateLimiter(10 * time.Millisecond)
	first := limiter.allow("k1", 2)
	second := limiter.allow("k1", 2)
	third := limiter.allow("k1", 2)
	if !first || !second || third {
		t.Fatal("unexpected allow sequence")
	}

	// Close must be idempotent and stop the background sweep goroutine promptly.
	limiter.Close()
	limiter.Close()
	select {
	case <-limiter.doneCh:
	case <-time.After(time.Second):
		t.Fatal("keyedRateLimiter sweepLoop goroutine did not exit after Close()")
	}
}

func TestCloseIntegrationFallbacks_StopsAndClearsLimiters(t *testing.T) {
	w := 37 * time.Millisecond
	limiter := integrationRateLimitFallback(w)
	CloseIntegrationFallbacks()
	select {
	case <-limiter.doneCh:
	case <-time.After(time.Second):
		t.Fatal("integration fallback sweeper did not exit after CloseIntegrationFallbacks()")
	}
	integrationFallbackMu.Lock()
	remaining := len(integrationFallbacks)
	integrationFallbackMu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected 0 remaining integration fallbacks, got %d", remaining)
	}
}
