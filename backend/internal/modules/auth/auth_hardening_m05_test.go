package auth

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func TestInMemoryLimiterKeepsLongWindows(t *testing.T) {
	rl := resilience.NewInMemoryRateLimiter()
	defer rl.Stop()
	ctx := context.Background()
	if ok, _ := rl.Allow(ctx, "k", 1, 15*time.Minute); !ok {
		t.Fatal("first hit must be allowed")
	}
	if n, _ := rl.Count(ctx, "k", 15*time.Minute); n != 1 {
		t.Fatalf("Count = %d, want 1", n)
	}
	if ok, _ := rl.Allow(ctx, "k", 1, 15*time.Minute); ok {
		t.Fatal("second hit must be limited")
	}
}
