package auth

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	sessionsvc "github.com/LinearBits/linear-erp/internal/modules/auth/session"
)

// TestAuthModule_Shutdown_DrainsBackgroundWork asserts the pluginkit.Shutdowner
// contract at the module boundary: Shutdown must reach through to
// *Services.Drain and block until fire-and-forget goroutines (here a
// verification email send) finish before the caller proceeds to close the DB
// pool / Redis.
func TestAuthModule_Shutdown_DrainsBackgroundWork(t *testing.T) {
	svc, release := startBackgroundEmail(t)
	finished := make(chan struct{})
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(finished)
		release()
	}()

	mod := &AuthModule{svc: svc}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := mod.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	select {
	case <-finished:
	default:
		t.Fatal("expected AuthModule.Shutdown to wait for background work to finish")
	}
}

// TestAuthModule_Shutdown_RespectsCallerDeadline asserts Shutdown returns the
// context error instead of blocking forever when background work never
// completes before the shutdown deadline.
func TestAuthModule_Shutdown_RespectsCallerDeadline(t *testing.T) {
	// The email send is released only at cleanup, simulating work that
	// outlives shutdown.
	svc, _ := startBackgroundEmail(t)

	mod := &AuthModule{svc: svc}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := mod.Shutdown(ctx)
	if err == nil {
		t.Fatal("expected Shutdown to return the context deadline error")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Shutdown should return promptly once the caller deadline expires, took %v", elapsed)
	}
}

// TestAuthModule_Shutdown_NoBackgroundWorkReturnsImmediately guards the
// common case (no in-flight background goroutines) so Shutdown does not
// introduce a spurious delay on every process shutdown.
func TestAuthModule_Shutdown_NoBackgroundWorkReturnsImmediately(t *testing.T) {
	mod := &AuthModule{svc: &Services{Session: &sessionsvc.Service{}, Credentials: &credentials.Service{}}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	if err := mod.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("Shutdown with no background work should return near-instantly, took %v", elapsed)
	}
}
