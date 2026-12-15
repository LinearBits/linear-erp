package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func TestIsClientSQLError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"no rows", pgx.ErrNoRows, true},
		{"unique violation", &pgconn.PgError{Code: "23505"}, true},
		{"fk violation", &pgconn.PgError{Code: "23503"}, true},
		{"invalid input syntax", &pgconn.PgError{Code: "22P02"}, true},
		{"admin shutdown", &pgconn.PgError{Code: "57P01"}, false},
		{"deadlock", &pgconn.PgError{Code: "40P01"}, false},
		{"network err", errors.New("connection reset by peer"), false},
	}
	for _, tc := range cases {
		if got := isClientSQLError(tc.err); got != tc.want {
			t.Errorf("%s: isClientSQLError(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}

func TestRLSPoolExecuteCB_ClientSQLErrorsDoNotOpenCircuit(t *testing.T) {
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             "test-rls-cb",
		MaxFailures:      2,
		ResetTimeout:     time.Minute,
		HalfOpenMaxCalls: 1,
	})
	pool := NewRLSPool(NewPoolWithCircuitBreaker(nil, cb))
	ctx := context.Background()

	dupErr := &pgconn.PgError{Code: "23505"}
	for i := 0; i < 5; i++ {
		err := pool.executeCB(ctx, func(context.Context) error { return dupErr })
		if !errors.Is(err, dupErr) {
			t.Fatalf("call %d returned %v, want %v", i, err, dupErr)
		}
		if cb.CurrentState() != resilience.StateClosed {
			t.Fatalf("client SQL error tripped circuit breaker on call %d", i)
		}
	}

	infraErr := errors.New("dial tcp: connection refused")
	for i := 0; i < 2; i++ {
		_ = pool.executeCB(ctx, func(context.Context) error { return infraErr })
	}
	if cb.CurrentState() != resilience.StateOpen {
		t.Fatalf("expected circuit breaker to open on repeated infra failures")
	}

	// Open circuit must fail fast even before calling fn.
	called := false
	err := pool.executeCB(ctx, func(context.Context) error {
		called = true
		return nil
	})
	if called {
		t.Fatalf("expected open breaker to short-circuit executeCB")
	}
	if !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("expected ErrCircuitOpen, got %v", err)
	}
}
