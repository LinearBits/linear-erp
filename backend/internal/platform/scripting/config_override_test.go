package scripting

// GAP-113: Sandbox config override — verify that an explicitly supplied
// SandboxConfig is applied in full by WithSandboxConfig, overriding all
// default values together rather than partially.

import (
	"testing"
	"time"
)

func TestWithSandboxConfig_AppliesAllOverrides(t *testing.T) {
	wantTimeout := 42 * time.Millisecond
	wantMemory := uint64(8 * 1024 * 1024)
	wantMaxScript := 4096
	wantCallStack := 256

	exec := NewJSExecutor(WithSandboxConfig(SandboxConfig{
		Timeout:          wantTimeout,
		MemoryLimitBytes: wantMemory,
		MaxScriptBytes:   wantMaxScript,
		CallStackSize:    wantCallStack,
	}))

	got := exec.sandboxConfig()
	if got.Timeout != wantTimeout {
		t.Errorf("Timeout: got %v, want %v", got.Timeout, wantTimeout)
	}
	if got.MemoryLimitBytes != wantMemory {
		t.Errorf("MemoryLimitBytes: got %d, want %d", got.MemoryLimitBytes, wantMemory)
	}
	if got.MaxScriptBytes != wantMaxScript {
		t.Errorf("MaxScriptBytes: got %d, want %d", got.MaxScriptBytes, wantMaxScript)
	}
	if got.CallStackSize != wantCallStack {
		t.Errorf("CallStackSize: got %d, want %d", got.CallStackSize, wantCallStack)
	}
}

// GAP-113: a zero-value SandboxConfig must be normalised to defaults by WithSandboxConfig.
func TestWithSandboxConfig_ZeroValueFallsBackToDefaults(t *testing.T) {
	defaults := DefaultSandboxConfig()
	exec := NewJSExecutor(WithSandboxConfig(SandboxConfig{}))
	got := exec.sandboxConfig()
	if got.Timeout != defaults.Timeout {
		t.Errorf("zero timeout not normalised: got %v, want %v", got.Timeout, defaults.Timeout)
	}
	if got.MemoryLimitBytes != defaults.MemoryLimitBytes {
		t.Errorf("zero memory not normalised: got %d, want %d", got.MemoryLimitBytes, defaults.MemoryLimitBytes)
	}
}
