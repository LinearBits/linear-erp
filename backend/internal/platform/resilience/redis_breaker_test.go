package resilience

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisBreakerHook_ProcessHook(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:         "redis-test",
		MaxFailures:  2,
		ResetTimeout: 5 * time.Second,
	})
	hook := NewRedisBreakerHook(cb)

	nextFunc := func(ctx context.Context, cmd redis.Cmder) error {
		return cmd.Err()
	}

	process := hook.ProcessHook(nextFunc)

	// 1. Success path
	cmd := redis.NewStatusCmd(context.Background(), "ping")
	err := process(context.Background(), cmd)
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("expected StateClosed, got %v", cb.CurrentState())
	}

	// 2. redis.Nil path (should not trip the breaker)
	cmdNil := redis.NewStatusCmd(context.Background(), "get", "nonexistent")
	cmdNil.SetErr(redis.Nil)
	err = process(context.Background(), cmdNil)
	if !errors.Is(err, redis.Nil) {
		t.Errorf("expected redis.Nil, got %v", err)
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("expected StateClosed after redis.Nil, got %v", cb.CurrentState())
	}

	// 3. Failure path - Fail 1
	cmdFail := redis.NewStatusCmd(context.Background(), "get", "key")
	cmdFail.SetErr(errors.New("redis connection refused"))
	err = process(context.Background(), cmdFail)
	if err == nil {
		t.Errorf("expected error, got nil")
	}

	// Fail 2 - should trip the breaker
	err = process(context.Background(), cmdFail)
	if err == nil {
		t.Errorf("expected error, got nil")
	}

	if cb.CurrentState() != StateOpen {
		t.Errorf("expected StateOpen, got %v", cb.CurrentState())
	}

	// 4. Call when open should return ErrCircuitOpen
	err = process(context.Background(), cmd)
	if !errors.Is(err, ErrCircuitOpen) {
		t.Errorf("expected ErrCircuitOpen, got %v", err)
	}
}

func TestRedisBreakerHook_ProcessPipelineHook(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:         "redis-pipeline-test",
		MaxFailures:  2,
		ResetTimeout: 5 * time.Second,
	})
	hook := NewRedisBreakerHook(cb)

	var nextErr error
	nextFunc := func(ctx context.Context, cmds []redis.Cmder) error {
		return nextErr
	}

	process := hook.ProcessPipelineHook(nextFunc)

	// 1. Success path
	nextErr = nil
	err := process(context.Background(), nil)
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}

	// 2. redis.Nil path (should not trip)
	nextErr = redis.Nil
	err = process(context.Background(), nil)
	if !errors.Is(err, redis.Nil) {
		t.Errorf("expected redis.Nil, got %v", err)
	}
	if cb.CurrentState() != StateClosed {
		t.Errorf("expected StateClosed after redis.Nil, got %v", cb.CurrentState())
	}

	// 3. Failure path
	nextErr = errors.New("pipeline failed")
	err = process(context.Background(), nil)
	if err == nil {
		t.Errorf("expected error, got nil")
	}

	err = process(context.Background(), nil)
	if err == nil {
		t.Errorf("expected error, got nil")
	}

	if cb.CurrentState() != StateOpen {
		t.Errorf("expected StateOpen, got %v", cb.CurrentState())
	}

	// 4. When open, returns ErrCircuitOpen
	err = process(context.Background(), nil)
	if !errors.Is(err, ErrCircuitOpen) {
		t.Errorf("expected ErrCircuitOpen, got %v", err)
	}
}

func TestRedisBreakerHook_ProcessHook_MaintNotifications(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		Name:         "redis-test-maint",
		MaxFailures:  2,
		ResetTimeout: 5 * time.Second,
	})
	hook := NewRedisBreakerHook(cb)

	nextFunc := func(ctx context.Context, cmd redis.Cmder) error {
		return cmd.Err()
	}

	process := hook.ProcessHook(nextFunc)

	// Simulate "unknown subcommand maint_notifications" error
	cmd := redis.NewStatusCmd(context.Background(), "client", "maint_notifications")
	cmd.SetErr(errors.New("ERR unknown subcommand 'maint_notifications'. Try CLIENT HELP."))

	// Execute 3 times (MaxFailures is 2). The circuit breaker should remain CLOSED because the error is ignored by the breaker.
	for i := 0; i < 3; i++ {
		err := process(context.Background(), cmd)
		if err == nil {
			t.Errorf("expected error, got nil")
		}
		if !strings.Contains(err.Error(), "maint_notifications") {
			t.Errorf("expected maint_notifications error, got %v", err)
		}
	}

	if cb.CurrentState() != StateClosed {
		t.Errorf("expected StateClosed to remain closed after maint_notifications errors, got %v", cb.CurrentState())
	}
}

// After a Redis restart the first EVALSHA of every script is answered
// NOSCRIPT and the client sends the script instead. Each such answer counted
// as a failure, so a restart could open the breaker on a healthy Redis.
func TestRedisBreakerHook_NoScriptReplyIsNotAFailure(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{Name: "redis-noscript", MaxFailures: 2, ResetTimeout: 5 * time.Second})
	process := NewRedisBreakerHook(cb).ProcessHook(func(_ context.Context, cmd redis.Cmder) error { return cmd.Err() })

	noScript := errors.New("NOSCRIPT No matching script. Please use EVAL.")
	for range 5 {
		cmd := redis.NewCmd(context.Background(), "evalsha", "abc", 0)
		cmd.SetErr(noScript)
		if err := process(context.Background(), cmd); !errors.Is(err, noScript) {
			t.Fatalf("the caller must still see the reply to fall back to EVAL, got %v", err)
		}
	}
	if cb.CurrentState() != StateClosed {
		t.Fatalf("breaker state = %v after NOSCRIPT replies, want closed", cb.CurrentState())
	}
}
