package scripting

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A result past what a child may hand back is reported as too large at once,
// not after the child, blocked writing the rest, is killed at its deadline.
func TestIsolatedRun_OversizedResultIsRefusedPromptly(t *testing.T) {
	useTestRunner(t)
	exec := NewJSExecutor()
	exec.Timeout = 5 * time.Second
	start := time.Now()
	_, err := exec.Run(context.Background(), "return 'a'.repeat(17 * 1024 * 1024)", nil)
	if !errors.Is(err, ErrResultTooLarge) {
		t.Fatalf("err = %v, want ErrResultTooLarge", err)
	}
	if elapsed := time.Since(start); elapsed > exec.Timeout {
		t.Fatalf("the caller waited %s", elapsed)
	}
}
