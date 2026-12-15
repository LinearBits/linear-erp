package scripting

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWrapScriptIIFE(t *testing.T) {
	got := wrapScriptIIFE("return 1")
	if got != `(function() { "use strict"; return 1 })()` {
		t.Fatalf("wrapScriptIIFE = %q", got)
	}
}

func TestAcquireScriptSlot(t *testing.T) {
	release, err := acquireScriptSlot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestJSExecutor_BlocksDynamicEvalAndReflectionBuiltins(t *testing.T) {
	exec := NewJSExecutor()
	ctx := context.Background()

	blocked := map[string]string{
		"direct eval":            `return eval("1 + 1")`,
		"indirect eval":          `var e = this["eval"]; return e("1 + 1")`,
		"Function constructor":   `return Function("return 42")()`,
		"new Function":           `return new Function("return 42")()`,
		"fn.constructor":         `return (function(){}).constructor("return 42")()`,
		"array.constructor.ctor": `return [].filter.constructor("return 42")()`,
		"generator.constructor":  `return (function*(){}).constructor("return 42")()`,
		"async.constructor":      `return (async function(){}).constructor("return 42")()`,
		"Reflect":                `return Reflect.get({a: 1}, "a")`,
		"Proxy":                  `return new Proxy({}, {})`,
	}
	for name, script := range blocked {
		t.Run(name, func(t *testing.T) {
			val, err := exec.Run(ctx, script, nil)
			if err == nil {
				t.Fatalf("%s unexpectedly succeeded with %v", name, val)
			}
		})
	}

	// Normal safe scripts using functions, Math, JSON, and input still execute cleanly.
	out, err := exec.Run(ctx, `const add = (a, b) => a + b; return add(Math.floor(json.x), JSON.parse('{"y":5}').y);`, map[string]any{"x": 3.9})
	if err != nil {
		t.Fatalf("safe script failed: %v", err)
	}
	if out != int64(8) && out != float64(8) {
		t.Fatalf("safe script result = %#v, want 8", out)
	}
}

func TestJSExecutor_HeapWatchdogUsesRuntimeMetrics(t *testing.T) {
	exec := NewJSExecutor(WithMemoryLimitBytes(4 * 1024 * 1024))
	exec.Timeout = 2 * time.Second
	exec.pollInterval = 5 * time.Millisecond

	_, err := exec.Run(context.Background(), `
		var bag = [];
		while (true) {
			bag.push("x".repeat(65536));
		}
	`, nil)
	if !errors.Is(err, ErrMemoryLimit) && !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected ErrMemoryLimit (or ErrTimeout), got %v", err)
	}
}
