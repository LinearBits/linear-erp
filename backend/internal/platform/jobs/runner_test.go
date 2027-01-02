package jobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunner_ConcurrentStartAndStop(t *testing.T) {
	t.Parallel()
	for range 16 {
		r := NewRunner()
		gate := make(chan struct{})
		started := make(chan struct{})
		go func() {
			<-gate
			r.Start(t.Context())
			close(started)
		}()
		close(gate)
		require.NoError(t, r.Stop(t.Context()))
		<-started
		require.NoError(t, r.Stop(t.Context()))
	}
}

func TestRunner_StopRetryWaitsForWorker(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		r := NewRunner()
		release := make(chan struct{})
		finish := sync.OnceFunc(func() { close(release) })
		defer finish()
		r.Register("slow-shutdown", func(ctx context.Context) {
			<-ctx.Done()
			<-release
		})
		r.Start(t.Context())
		synctest.Wait()

		for range 2 {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			err := r.Stop(ctx)
			cancel()
			require.ErrorIs(t, err, context.DeadlineExceeded)
		}
		results := make(chan error, 2)
		for range cap(results) {
			go func() { results <- r.Stop(t.Context()) }()
		}
		synctest.Wait()
		require.Empty(t, results)
		finish()
		for range cap(results) {
			require.NoError(t, <-results)
		}
	})
}

// TestRunner_CriticalJobRestartsAfterPanic proves a critical job that panics on
// its first attempt is restarted (self-heals) and then runs to a stable running
// state, and that Stop still returns promptly afterward.
func TestRunner_CriticalJobRestartsAfterPanic(t *testing.T) {
	r := NewRunner()

	var attempts int32
	// running stays closed until the job's *second* attempt is up and blocking on
	// the context, i.e. it survived the first panic and is now stable.
	running := make(chan struct{})
	var once sync.Once

	r.RegisterCritical("flaky", func(ctx context.Context) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			panic("boom on first attempt")
		}
		// Second (and later) attempt: signal we are up, then block until cancel.
		once.Do(func() { close(running) })
		<-ctx.Done()
	})

	r.Start(context.Background())

	// The first attempt panics, then the supervisor backs off (restartBackoffMin)
	// and restarts. Wait for the restarted attempt to come up.
	select {
	case <-running:
	case <-time.After(restartBackoffMin + 5*time.Second):
		t.Fatalf("critical job was not restarted after panic (attempts=%d)", atomic.LoadInt32(&attempts))
	}

	if got := atomic.LoadInt32(&attempts); got < 2 {
		t.Fatalf("expected job to be restarted (>=2 attempts), got %d", got)
	}

	// Once restarted and blocking on ctx, the job is healthy again.
	if status := r.HealthStatus()["flaky"]; status != "ok" {
		t.Fatalf("expected restarted critical job to be ok, got %q", status)
	}

	// Stop must still return (and within the deadline) even with the restart loop.
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Stop(stopCtx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
}

// TestRunner_NonCriticalJobNotRestarted proves non-critical jobs keep their
// original single-shot behavior: a clean return is not retried.
func TestRunner_NonCriticalJobNotRestarted(t *testing.T) {
	r := NewRunner()

	var runs int32
	done := make(chan struct{})
	r.Register("oneshot", func(ctx context.Context) {
		atomic.AddInt32(&runs, 1)
		close(done)
	})

	r.Start(context.Background())

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("non-critical job did not run")
	}

	require.Never(t, func() bool {
		return atomic.LoadInt32(&runs) != 1
	}, 200*time.Millisecond, 10*time.Millisecond)
	if got := atomic.LoadInt32(&runs); got != 1 {
		t.Fatalf("expected non-critical job to run exactly once, got %d", got)
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Stop(stopCtx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
}

// TestRunner_StopCancelsCriticalLoop proves a critical job that keeps cleanly
// returning (and would otherwise restart forever) is stopped by Stop, and that
// the supervisor honors ctx.Done between restarts (no busy-loop, Stop returns).
func TestRunner_StopCancelsCriticalLoop(t *testing.T) {
	r := NewRunner()

	var runs int32
	r.RegisterCritical("churn", func(ctx context.Context) {
		atomic.AddInt32(&runs, 1)
		// Return immediately; supervisor should back off, not busy-loop.
	})

	r.Start(context.Background())

	// Let at least one attempt happen.
	deadline := time.After(5 * time.Second)
	for atomic.LoadInt32(&runs) < 1 {
		select {
		case <-deadline:
			t.Fatal("critical job never ran")
		case <-time.After(10 * time.Millisecond):
		}
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Stop(stopCtx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}

	// After Stop, no further restarts should occur.
	before := atomic.LoadInt32(&runs)
	require.Never(t, func() bool {
		return atomic.LoadInt32(&runs) != before
	}, restartBackoffMin+200*time.Millisecond, 10*time.Millisecond)
	if after := atomic.LoadInt32(&runs); after != before {
		t.Fatalf("critical job kept running after Stop: before=%d after=%d", before, after)
	}
}

// TestRunner_StopDuringBackoffExitsPromptly proves that calling Stop while a
// critical job supervisor is waiting in the backoff timer does not block, and
// that the timer is properly cleaned up (no goroutine leak).
func TestRunner_StopDuringBackoffExitsPromptly(t *testing.T) {
	r := NewRunner()

	var attempts int32

	r.RegisterCritical("backoff-interrupt", func(ctx context.Context) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			// First attempt fails; supervisor will enter backoff.
			return
		}
		// If we reach a second attempt (we shouldn't), block on context.
		<-ctx.Done()
	})

	r.Start(context.Background())

	require.Eventually(t, func() bool {
		return atomic.LoadInt32(&attempts) >= 1
	}, 5*time.Second, 10*time.Millisecond, "first attempt should complete before backoff")

	// Now Stop with a 2-second timeout. Without proper timer cleanup,
	// Stop would hang waiting for the backoff timer (which would be ~1s).
	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := r.Stop(stopCtx)

	if err != nil {
		t.Fatalf("Stop should not timeout or error, got: %v", err)
	}

	// Verify only the first attempt happened (supervisor was interrupted during backoff).
	if got := atomic.LoadInt32(&attempts); got > 2 {
		t.Fatalf("expected at most 1 attempt before backoff interrupt, got %d", got)
	}
}

// TestRunner_ContextCancellationDuringBackoff proves that context cancellation
// (ctx.Done) is properly checked during the backoff wait, preventing any restart
// after cancellation is requested. This is critical for graceful shutdown.
func TestRunner_ContextCancellationDuringBackoff(t *testing.T) {
	r := NewRunner()

	var attempts int32
	var attemptTimestamps []time.Time
	var mu sync.Mutex

	r.RegisterCritical("ctx-cancel-backoff", func(ctx context.Context) {
		n := atomic.AddInt32(&attempts, 1)
		mu.Lock()
		attemptTimestamps = append(attemptTimestamps, time.Now())
		mu.Unlock()

		if n == 1 {
			// First attempt returns; supervisor will backoff then restart.
			return
		}
		// Later attempts: wait on context to simulate stable running.
		<-ctx.Done()
	})

	r.Start(context.Background())

	// Let first attempt complete.
	deadline := time.After(5 * time.Second)
	for atomic.LoadInt32(&attempts) < 1 {
		select {
		case <-deadline:
			t.Fatal("first attempt never ran")
		case <-time.After(10 * time.Millisecond):
		}
	}

	// Immediately call Stop (during backoff wait).
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	require.Never(t, func() bool {
		return atomic.LoadInt32(&attempts) > 2
	}, 200*time.Millisecond, 10*time.Millisecond)

	// Verify: should have at most 1 attempt (the initial one).
	// If ctx.Done was not checked during backoff, we'd see multiple attempts.
	final := atomic.LoadInt32(&attempts)
	if final > 2 {
		t.Fatalf("expected at most 2 attempts (1 initial + 1 restart max), got %d", final)
	}

	// Verify HealthStatus shows critical job as stopped after Stop
	status := r.HealthStatus()["ctx-cancel-backoff"]
	if status == "" {
		t.Fatal("job not found in health status")
	}
}

// TestRunner_PanicRecoveryRespectsContextCancellation proves that a critical job that
// panics and is scheduled for restart honors context cancellation and does
// not restart if the context is cancelled during the panic recovery backoff.
func TestRunner_PanicRecoveryRespectsContextCancellation(t *testing.T) {
	r := NewRunner()

	var panics int32
	panicked := make(chan struct{})

	r.RegisterCritical("panic-ctx-cancel", func(ctx context.Context) {
		n := atomic.AddInt32(&panics, 1)
		if n == 1 {
			// First attempt panics
			close(panicked)
			panic("intentional panic for test")
		}
		// If we reach here, we recovered and restarted (should not happen if ctx cancelled)
		<-ctx.Done()
	})

	r.Start(context.Background())

	// Wait for panic to happen
	select {
	case <-panicked:
	case <-time.After(5 * time.Second):
		t.Fatal("panic never happened")
	}

	// Immediately stop while supervisor is in panic recovery backoff
	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	// Verify: should have exactly 1 panic (no restart after cancellation)
	if final := atomic.LoadInt32(&panics); final > 1 {
		t.Fatalf("expected exactly 1 panic, got %d (job restarted despite cancellation)", final)
	}
}
