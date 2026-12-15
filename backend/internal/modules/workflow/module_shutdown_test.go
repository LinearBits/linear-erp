package workflow

import (
	"context"
	"testing"
	"time"
)

// TestWorkflowModule_Shutdown_DrainsAsyncExecutions asserts the
// pluginkit.Shutdowner contract at the module boundary: Shutdown must call
// through to Service.Shutdown and block until in-flight async workflow
// executions (tracked via asyncWg) finish before returning, so the module
// registry's shutdown sequence does not close the DB pool underneath a
// still-running execution.
func TestWorkflowModule_Shutdown_DrainsAsyncExecutions(t *testing.T) {
	svc := newUnitService()
	svc.asyncWg.Add(1)
	finished := make(chan struct{})
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(finished)
		svc.asyncWg.Done()
	}()

	mod := &WorkflowModule{svc: svc}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := mod.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}

	select {
	case <-finished:
	default:
		t.Fatal("expected WorkflowModule.Shutdown to wait for in-flight async executions")
	}
}

// TestWorkflowModule_Shutdown_DoesNotBlockPastCallerDeadline asserts the
// module-boundary Shutdown honors the caller's context deadline instead of
// blocking indefinitely when an async execution never drains — mirroring
// TestService_Shutdown_DoesNotBlockPastCallerDeadline at the module layer.
func TestWorkflowModule_Shutdown_DoesNotBlockPastCallerDeadline(t *testing.T) {
	svc := newUnitService()
	svc.asyncWg.Add(1) // deliberately never Done — simulates a stuck execution.
	defer svc.asyncWg.Done()

	mod := &WorkflowModule{svc: svc}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	start := time.Now()
	if err := mod.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown must not propagate the async-drain timeout as an error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Shutdown should return promptly once the caller deadline expires, took %v", elapsed)
	}
}

// TestWorkflowModule_Shutdown_NilServiceIsNoop guards a degraded-boot path
// where the module has no service wired — Shutdown must not panic and must
// return nil (runtime stop is also skipped when runtime is nil).
func TestWorkflowModule_Shutdown_NilServiceIsNoop(t *testing.T) {
	mod := &WorkflowModule{}
	if err := mod.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown with nil service should be a no-op, got: %v", err)
	}
}
