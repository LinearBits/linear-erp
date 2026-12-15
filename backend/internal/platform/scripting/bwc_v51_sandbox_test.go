package scripting_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

func TestBWC303_SandboxTimeoutReturnsStructuredError(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 50 * time.Millisecond

	_, err := exec.Run(context.Background(), "while (true) {}", map[string]any{})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !errors.Is(err, scripting.ErrTimeout) {
		t.Fatalf("expected ErrTimeout sentinel, got %v", err)
	}
}

func TestBWC303_SandboxMemoryReturnsStructuredError(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 10 * time.Second
	exec.MemoryLimitBytes = 16 * 1024 * 1024

	_, err := exec.Run(context.Background(),
		"var a = []; while (true) { a.push(new Array(100000).fill(0)); }",
		map[string]any{})
	if err == nil {
		t.Fatal("expected memory limit error")
	}
	if !errors.Is(err, scripting.ErrMemoryLimit) {
		t.Fatalf("expected ErrMemoryLimit sentinel, got %v", err)
	}
}
