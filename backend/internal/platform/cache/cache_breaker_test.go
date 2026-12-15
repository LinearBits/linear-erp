package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func TestStore_CircuitBreakerOpen_SkipsRedisGet(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             "cache-test",
		MaxFailures:      1,
		ResetTimeout:     time.Minute,
		HalfOpenMaxCalls: 1,
	})
	s := New(rdb).Configure(WithCircuitBreaker(cb))

	ctx := context.Background()
	mr.SetError("forced redis failure")
	_, _ = Get[string](ctx, s, "missing-key")
	_, _ = Get[string](ctx, s, "missing-key")

	// Breaker should now be open; further gets must miss without panicking.
	val, ok := Get[string](ctx, s, "missing-key")
	if ok || val != "" {
		t.Fatalf("expected cache miss through open breaker, got %q ok=%v", val, ok)
	}
}

func TestStore_CircuitBreakerOpen_SkipsRedisSet(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             "cache-test-set",
		MaxFailures:      1,
		ResetTimeout:     time.Minute,
		HalfOpenMaxCalls: 1,
	})
	s := New(rdb).Configure(WithCircuitBreaker(cb))
	ctx := context.Background()

	mr.SetError("forced redis failure")
	Set(ctx, s, "k", "v", time.Minute)
	Set(ctx, s, "k", "v", time.Minute)

	if err := cb.Execute(ctx, func(ctx context.Context) error {
		return errors.New("probe")
	}); !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("expected open breaker, got %v", err)
	}
}
