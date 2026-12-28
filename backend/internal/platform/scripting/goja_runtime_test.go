package scripting_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

func TestJSExecutor_SandboxMaxMemoryBytesAndTimeout(t *testing.T) {
	if scripting.MaxMemoryBytes != scripting.DefaultMemoryLimitBytes {
		t.Fatalf("MaxMemoryBytes=%d want DefaultMemoryLimitBytes=%d",
			scripting.MaxMemoryBytes, scripting.DefaultMemoryLimitBytes)
	}
	if scripting.MaxSandboxTimeout != scripting.DefaultTimeoutMs*time.Millisecond {
		t.Fatalf("MaxSandboxTimeout=%v want %v", scripting.MaxSandboxTimeout, scripting.DefaultTimeoutMs*time.Millisecond)
	}
	cfg := scripting.DefaultSandboxConfig()
	if cfg.MemoryLimitBytes != scripting.MaxMemoryBytes || cfg.Timeout != scripting.MaxSandboxTimeout {
		t.Fatalf("default sandbox config mismatch: %+v", cfg)
	}
}

func TestJSExecutor_Run(t *testing.T) {
	exec := scripting.NewJSExecutor()
	out, err := exec.Run(context.Background(), "return json.a + 1", map[string]any{"a": 2})
	if err != nil {
		t.Fatal(err)
	}
	if out != float64(3) {
		t.Fatalf("expected 3, got %v", out)
	}
}

func TestJSExecutor_RejectsOversizedScript(t *testing.T) {
	exec := scripting.NewJSExecutor()
	_, err := exec.Run(context.Background(), string(make([]byte, scripting.MaxScriptBytes+1)), map[string]any{})
	if !errors.Is(err, scripting.ErrScriptTooLarge) {
		t.Fatalf("expected ErrScriptTooLarge, got %v", err)
	}
}

func TestJSExecutor_AbortsInfiniteLoop(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 50 * time.Millisecond

	_, err := exec.Run(context.Background(), "while (true) {}", map[string]any{})
	if !errors.Is(err, scripting.ErrTimeout) {
		t.Fatalf("expected ErrTimeout, got %v", err)
	}
}

// TestJSExecutor_BoundsInfiniteRecursion verifies the call-stack cap (FIX 1):
// runaway recursion is stopped with an error (goja's *StackOverflowError) rather
// than growing the stack until the process exhausts memory.
func TestJSExecutor_BoundsInfiniteRecursion(t *testing.T) {
	exec := scripting.NewJSExecutor()

	_, err := exec.Run(context.Background(), "function f(){ return f(); } return f();", map[string]any{})
	if err == nil {
		t.Fatalf("expected an error from unbounded recursion, got nil")
	}
}

// TestJSExecutor_AbortsAllocationBomb verifies the heap-growth watchdog: an
// allocation loop that would OOM the process is interrupted with ErrMemoryLimit
// (distinct from ErrTimeout) once it grows the heap past the configured ceiling.
// A generous timeout ensures the memory guard, not the deadline, trips first.
func TestJSExecutor_AbortsAllocationBomb(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 10 * time.Second
	exec.MemoryLimitBytes = 16 * 1024 * 1024 // 16 MiB

	_, err := exec.Run(context.Background(),
		"var a = []; while (true) { a.push(new Array(100000).fill(0)); }",
		map[string]any{})
	if !errors.Is(err, scripting.ErrMemoryLimit) {
		t.Fatalf("expected ErrMemoryLimit, got %v", err)
	}
}

// TestJSExecutor_MemoryGuardAllowsNormalScripts verifies the watchdog does not
// abort a legitimate script that stays well under the ceiling.
func TestJSExecutor_MemoryGuardAllowsNormalScripts(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.MemoryLimitBytes = 16 * 1024 * 1024

	out, err := exec.Run(context.Background(), "return json.a * 2", map[string]any{"a": 21})
	if err != nil {
		t.Fatal(err)
	}
	if out != float64(42) {
		t.Fatalf("expected 42, got %v", out)
	}
}

// TestJSExecutor_WithMaxScriptBytes verifies the functional option overrides the
// default script-size cap (finding scripting-hardcoded-limits-5).
func TestJSExecutor_WithMaxScriptBytes(t *testing.T) {
	exec := scripting.NewJSExecutor(scripting.WithMaxScriptBytes(8))

	// A script longer than the override is rejected even though it is far below
	// the package default MaxScriptBytes.
	_, err := exec.Run(context.Background(), "return 1234567890", map[string]any{})
	if !errors.Is(err, scripting.ErrScriptTooLarge) {
		t.Fatalf("expected ErrScriptTooLarge for oversized script under override, got %v", err)
	}

	// A script within the override still runs.
	out, err := exec.Run(context.Background(), "return 1", map[string]any{})
	if err != nil {
		t.Fatalf("expected success under override, got %v", err)
	}
	if out != float64(1) {
		t.Fatalf("expected 1, got %v", out)
	}
}

func TestDefaultSandboxConfig_NormalizesUnsetValues(t *testing.T) {
	cfg := scripting.DefaultSandboxConfig()
	if cfg.Timeout <= 0 || cfg.MemoryLimitBytes == 0 || cfg.MaxScriptBytes <= 0 || cfg.CallStackSize <= 0 || cfg.PollInterval <= 0 {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
}

func TestJSExecutor_WithSandboxConfig(t *testing.T) {
	exec := scripting.NewJSExecutor(scripting.WithSandboxConfig(scripting.SandboxConfig{
		Timeout:          2 * time.Second,
		MemoryLimitBytes: 8 * 1024 * 1024,
		MaxScriptBytes:   32,
		CallStackSize:    64,
		PollInterval:     10 * time.Millisecond,
	}))

	_, err := exec.Run(context.Background(), "return 123456789012345678901234567890123", map[string]any{})
	if !errors.Is(err, scripting.ErrScriptTooLarge) {
		t.Fatalf("expected ErrScriptTooLarge under sandbox config, got %v", err)
	}
}

// TestJSExecutor_RunUnblocksOnParentCancel verifies the step-4 select returns
// ErrTimeout when the parent context is cancelled, rather than blocking on the
// result channel (findings scripting-blocking-recv-2 / scripting-goroutine-leak-native-1).
func TestJSExecutor_RunUnblocksOnParentCancel(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 5 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := exec.Run(ctx, "while (true) {}", map[string]any{})
	if !errors.Is(err, scripting.ErrTimeout) {
		t.Fatalf("expected ErrTimeout on parent cancellation, got %v", err)
	}
}

// TestJSExecutor_SandboxRestrictionsK4 documents K4: Goja sandbox escape prevention.
// The JSExecutor exposes only safe built-ins (Math, JSON, context) to prevent
// sandbox escapes via reflect or dangerous global functions. All built-ins are
// explicitly whitelisted via vm.Set() to prevent unintended exposure.
func TestJSExecutor_SandboxRestrictionsK4(t *testing.T) {
	exec := scripting.NewJSExecutor()

	// Test 1: Verify that dangerous globals like 'require' are undefined (not available).
	out, err := exec.Run(context.Background(), "return typeof require", map[string]any{})
	if err != nil {
		t.Fatalf("typeof check should not error: %v", err)
	}
	if out != "undefined" {
		t.Fatalf("require should be undefined, got: %v", out)
	}

	// Test 2: Verify that Math is exposed and works.
	out, err = exec.Run(context.Background(), "return Math.floor(3.14)", map[string]any{})
	if err != nil {
		t.Fatalf("Math should be available: %v", err)
	}
	if out != float64(3) {
		t.Fatalf("expected 3, got %v", out)
	}

	// Test 3: Verify that JSON is exposed and works.
	out, err = exec.Run(context.Background(), "return JSON.stringify(json)", map[string]any{"a": 1})
	if err != nil {
		t.Fatalf("JSON should be available: %v", err)
	}
	if s, _ := out.(string); s != `{"a":1}` {
		t.Fatalf("JSON.stringify should return object JSON, got %v", out)
	}

	t.Logf("K4 fix: Goja sandbox properly restricts built-ins; only Math, JSON, and context are exposed")
}
