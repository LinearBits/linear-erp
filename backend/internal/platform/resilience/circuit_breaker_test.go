package resilience

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCircuitBreaker_NormalOperation(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:        "test",
		MaxFailures: 3,
	})

	err := cb.Execute(context.Background(), func(_ context.Context) error {
		return nil
	})
	if err != nil {
		t.Errorf("Execute() error = %v, want nil", err)
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("state = %v, want Closed", cb.CurrentState())
	}
}

func TestCircuitBreaker_OpensAfterMaxFailures(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:         "test",
		MaxFailures:  3,
		ResetTimeout: 5 * time.Second,
	})

	testErr := errors.New("fail")
	for i := 0; i < 3; i++ {
		_ = cb.Execute(context.Background(), func(_ context.Context) error {
			return testErr
		})
	}

	if cb.CurrentState() != StateOpen {
		t.Errorf("state = %v, want Open after 3 failures", cb.CurrentState())
	}

	err := cb.Execute(context.Background(), func(_ context.Context) error {
		return nil
	})
	if !errors.Is(err, ErrCircuitOpen) {
		t.Errorf("Execute() error = %v, want ErrCircuitOpen", err)
	}
}

func TestCircuitBreaker_RecoveryToHalfOpen(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:             "test",
		MaxFailures:      2,
		ResetTimeout:     50 * time.Millisecond,
		HalfOpenMaxCalls: 1,
	})

	testErr := errors.New("fail")
	for i := 0; i < 2; i++ {
		_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })
	}

	if cb.CurrentState() != StateOpen {
		t.Fatalf("state = %v, want Open", cb.CurrentState())
	}

	require.Eventually(t, func() bool {
		err := cb.Execute(context.Background(), func(_ context.Context) error { return nil })
		return err == nil && cb.CurrentState() == StateClosed
	}, 200*time.Millisecond, 5*time.Millisecond, "expected half-open recovery")
}

func TestCircuitBreaker_FailureResetsCount(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:        "test",
		MaxFailures: 3,
	})

	testErr := errors.New("fail")
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return nil })

	if cb.CurrentState() != StateClosed {
		t.Errorf("state = %v, want Closed (success should reset failures)", cb.CurrentState())
	}
}

// TestCircuitBreaker_SimulatedDBFailure_OpensThenRecovers simulates DB failures:
// repeated failures open the circuit; after reset timeout a success in half-open closes it.
func TestCircuitBreaker_ContextCanceled_NotCountedAsFailure(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:        "test",
		MaxFailures: 2,
	})

	for i := 0; i < 10; i++ {
		_ = cb.Execute(context.Background(), func(_ context.Context) error {
			return context.Canceled
		})
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("state = %v, want Closed (context.Canceled should not count as failure)", cb.CurrentState())
	}
}

// TestCircuitBreaker_DeadlineExceeded_CountedAsFailure verifies that
// context.DeadlineExceeded is treated as a real failure. Unlike context.Canceled
// (which signals caller abort), a deadline exceeded on the call indicates the
// upstream is too slow and the circuit should protect against it.
func TestCircuitBreaker_DeadlineExceeded_CountedAsFailure(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:        "test_deadline",
		MaxFailures: 2,
	})

	for i := 0; i < 2; i++ {
		_ = cb.Execute(context.Background(), func(_ context.Context) error {
			return context.DeadlineExceeded
		})
	}
	if cb.CurrentState() != StateOpen {
		t.Errorf("state = %v, want Open (DeadlineExceeded should count as failure)", cb.CurrentState())
	}
}

// TestCircuitBreaker_SimulatedDBFailure_OpensThenRecovers simulates DB failures:
// repeated failures open the circuit; after reset timeout a success in half-open closes it.
func TestCircuitBreaker_SimulatedDBFailure_OpensThenRecovers(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:             "db",
		MaxFailures:      2,
		ResetTimeout:     30 * time.Millisecond,
		HalfOpenMaxCalls: 1,
	})

	simulateDBError := errors.New("connection refused")
	for i := 0; i < 2; i++ {
		err := cb.Execute(context.Background(), func(_ context.Context) error {
			return simulateDBError
		})
		if !errors.Is(err, simulateDBError) {
			t.Logf("failure %d: got %v", i+1, err)
		}
	}
	if cb.CurrentState() != StateOpen {
		t.Fatalf("after 2 DB failures state = %v, want Open", cb.CurrentState())
	}

	err := cb.Execute(context.Background(), func(_ context.Context) error { return nil })
	if !errors.Is(err, ErrCircuitOpen) {
		t.Errorf("while open Execute should return ErrCircuitOpen, got %v", err)
	}

	require.Eventually(t, func() bool {
		err := cb.Execute(context.Background(), func(_ context.Context) error { return nil })
		return err == nil && cb.CurrentState() == StateClosed
	}, 200*time.Millisecond, 5*time.Millisecond, "expected half-open success after reset timeout")

	err = cb.Execute(context.Background(), func(_ context.Context) error { return nil })
	if err != nil {
		t.Errorf("half-open success Execute = %v, want nil", err)
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("after half-open success state = %v, want Closed", cb.CurrentState())
	}
}

func TestCircuitBreaker_Harden_SustainedHighErrorRateTrips(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:         "test_high_error_rate",
		MaxFailures:  3,
		ResetTimeout: 5 * time.Second,
	})

	testErr := errors.New("fail")
	// Sequence: Fail, Fail, Success, Fail -> should trip because:
	// Fail (1) -> Fail (2) -> Success (1) -> Fail (2) -> Fail (3) -> trips!
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return nil })
	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })

	if cb.CurrentState() != StateClosed {
		t.Errorf("should be closed before final failure")
	}

	_ = cb.Execute(context.Background(), func(_ context.Context) error { return testErr })

	if cb.CurrentState() != StateOpen {
		t.Errorf("state = %v, want Open on sustained 80%% error rate", cb.CurrentState())
	}
}
