package scripting_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

// TestMemoryWatchdog_ConcurrentIsolation verifies that a concurrent script that
// exceeds the memory limit is cancelled with ErrMemoryLimit while sibling
// scripts running at the same time complete successfully and return correct
// results. This tests GAP-114: the per-execution memory watchdog must not
// affect peer executions when it fires.
func TestMemoryWatchdog_ConcurrentIsolation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping memory-watchdog concurrency test in -short mode")
	}

	const peers = 4

	var wg sync.WaitGroup
	normalErrs := make([]error, peers)
	normalOuts := make([]any, peers)
	var bombErr error

	// Start the allocation bomb in its own goroutine. We cap memory tightly
	// so it is killed quickly, avoiding a long test run.
	wg.Add(1)
	go func() {
		defer wg.Done()
		bomb := scripting.NewJSExecutor()
		bomb.Timeout = 10 * time.Second
		bomb.MemoryLimitBytes = 2 * 1024 * 1024 // 2 MiB — will exceed quickly
		_, bombErr = bomb.Run(context.Background(),
			"var a = []; while(true){ a.push(new Array(10000).fill(1)); }",
			map[string]any{})
	}()

	// Start peer scripts that do legitimate work concurrently with the bomb.
	for i := 0; i < peers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			exec := scripting.NewJSExecutor()
			exec.Timeout = 5 * time.Second
			exec.MemoryLimitBytes = 64 * 1024 * 1024 // 64 MiB — plenty
			runCtx := context.WithValue(context.Background(), scripting.ContextVariablesKey, map[string]any{"n": i + 1})
			out, err := exec.Run(runCtx,
				"return context.n * 2",
				nil)
			normalErrs[i] = err
			normalOuts[i] = out
		}()
	}

	wg.Wait()

	// The bomb must have been killed by the memory watchdog.
	if !errors.Is(bombErr, scripting.ErrMemoryLimit) {
		t.Errorf("expected bomb to fail with ErrMemoryLimit, got: %v", bombErr)
	}

	// Peer scripts must all have completed successfully.
	for i := 0; i < peers; i++ {
		if normalErrs[i] != nil {
			t.Errorf("peer %d failed with: %v", i, normalErrs[i])
		}
		want := float64((i + 1) * 2)
		if normalOuts[i] != want {
			t.Errorf("peer %d: expected %v, got %v", i, want, normalOuts[i])
		}
	}
}
