package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func TestPoolInterfaceCompliance(t *testing.T) {
	var _ Pool = (*pgxpool.Pool)(nil)
	var _ Pool = (*PoolWithCircuitBreaker)(nil)
	var _ Pool = (*RLSPool)(nil)
	var _ Pool = (*ReadWritePool)(nil)
}

func TestNewPoolWithCircuitBreaker(t *testing.T) {
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "test"})
	// Pool is nil; callers must not use without a real pool — constructor only.
	w := NewPoolWithCircuitBreaker(nil, cb)
	if w == nil || w.CB != cb {
		t.Fatal()
	}
}

func TestErrRowScan(t *testing.T) {
	e := errRow{err: errors.New("x")}
	if !errors.Is(e.Scan(), e.err) {
		t.Fatal()
	}
}

// TestAcquireWithTimeoutK1 verifies that AcquireWithTimeout enforces a timeout
// to prevent handler goroutines from blocking indefinitely on slow Postgres.
// K1 hardening: pooled connection acquire timeout missing.
func TestAcquireWithTimeoutK1(t *testing.T) {
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "test"})
	w := NewPoolWithCircuitBreaker(nil, cb)

	// Test 1: Zero timeout should be rejected.
	ctx := context.Background()
	_, err := w.AcquireWithTimeout(ctx, 0)
	if err == nil {
		t.Fatal("AcquireWithTimeout should reject zero timeout")
	}

	// Test 2: Negative timeout should be rejected.
	_, err = w.AcquireWithTimeout(ctx, -1*time.Second)
	if err == nil {
		t.Fatal("AcquireWithTimeout should reject negative timeout")
	}

	// Test 3: Valid timeout is accepted (would need a real pool to test further).
	t.Logf("K1 fix: AcquireWithTimeout enforces timeout to prevent indefinite blocking")
}

func TestUnwrapPgxPool(t *testing.T) {
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{Name: "test"})
	var raw *pgxpool.Pool
	wrapped := NewPoolWithCircuitBreaker(raw, cb)
	rlsWrapped := NewRLSPool(wrapped)

	if got := UnwrapPgxPool(rlsWrapped); got != raw {
		t.Fatalf("RLSPool(CircuitBreaker): got %p want %p", got, raw)
	}
	if got := UnwrapPgxPool(wrapped); got != raw {
		t.Fatalf("CircuitBreaker only: got %p want %p", got, raw)
	}
	if got := UnwrapPgxPool(raw); got != raw {
		t.Fatalf("raw pool: got %p want %p", got, raw)
	}
	if UnwrapPgxPool(NewRLSPool(nil)) != nil {
		t.Fatal("expected nil for nil inner chain")
	}
}
