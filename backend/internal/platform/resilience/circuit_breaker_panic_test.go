package resilience

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A half-open probe that panics is a failed probe: the breaker reopens and,
// after the cooldown, lets the next probe through instead of refusing every
// call for the rest of the process.
func TestCircuitBreaker_PanickingProbeDoesNotWedgeTheBreaker(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{Name: "panic-probe", MaxFailures: 1, ResetTimeout: 20 * time.Millisecond, HalfOpenMaxCalls: 1})
	boom := errors.New("down")
	_ = cb.Execute(context.Background(), func(context.Context) error { return boom })

	time.Sleep(30 * time.Millisecond)
	func() {
		defer func() { _ = recover() }()
		_ = cb.Execute(context.Background(), func(context.Context) error { panic("probe blew up") })
	}()

	time.Sleep(30 * time.Millisecond)
	ran := false
	err := cb.Execute(context.Background(), func(context.Context) error { ran = true; return nil })
	if err != nil || !ran {
		t.Fatalf("the probe after a panicked one was refused: ran=%v err=%v", ran, err)
	}
}

func TestInMemoryRateLimiter_StopTwice(t *testing.T) {
	l := NewInMemoryRateLimiter()
	l.Stop()
	l.Stop()
}

func TestIsAuthRateLimitKey_MFA(t *testing.T) {
	if !isAuthRateLimitKey("mfa:verify:user-1") {
		t.Fatal("an MFA limit must fail closed when Redis is down")
	}
	if isAuthRateLimitKey("export:company-1") {
		t.Fatal("an export limit must degrade, not fail closed")
	}
}
