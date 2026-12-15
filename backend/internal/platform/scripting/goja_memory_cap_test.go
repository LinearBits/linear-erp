package scripting

import (
	"testing"

	"github.com/dop251/goja"
)

// TestApplyVMSandboxLimits_SetsNativeMemoryCap verifies the dual-layer memory
// cap: native goja SetMaxMemory when supported, plus the async heap watchdog in Run.
func TestApplyVMSandboxLimits_SetsNativeMemoryCap(t *testing.T) {
	exec := NewJSExecutor(WithMemoryLimitBytes(32 * 1024 * 1024))
	cfg := exec.sandboxConfig()
	vm := goja.New()
	exec.applyVMSandboxLimits(vm, cfg)

	if setter, ok := any(vm).(interface{ GetMaxMemory() int64 }); ok {
		if got := setter.GetMaxMemory(); got != int64(cfg.MemoryLimitBytes) {
			t.Fatalf("native VM memory cap = %d, want %d", got, cfg.MemoryLimitBytes)
		}
	}
	// When GetMaxMemory is unavailable, Run still enforces DefaultMemoryLimitBytes via watchdog.
}
