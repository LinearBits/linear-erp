package scripting

import (
	"context"
	"fmt"

	"github.com/dop251/goja"
)

func wrapScriptIIFE(script string) string {
	return fmt.Sprintf(`(function() { "use strict"; %s })()`, script)
}

func acquireScriptSlot(ctx context.Context) (func(), error) {
	select {
	case scriptSem <- struct{}{}:
		return func() { <-scriptSem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// deepCopyForVM recursively clones JSON-shaped data (maps and slices) so values
// bound into the goja VM by reference cannot be mutated back into the caller's
// input or the shared workflow parameter map. Scalars are immutable and returned
// as-is; non-map/slice values (structs, pointers) are passed through unchanged —
// callers bind JSON-decoded data (map[string]any) so nested aliasing is covered.
func deepCopyForVM(v any) any {
	switch t := v.(type) {
	case map[string]any:
		cp := make(map[string]any, len(t))
		for k, val := range t {
			cp[k] = deepCopyForVM(val)
		}
		return cp
	case []any:
		cp := make([]any, len(t))
		for i, val := range t {
			cp[i] = deepCopyForVM(val)
		}
		return cp
	default:
		return v
	}
}

// applyVMSandboxLimits configures goja resource bounds before script execution.
// goja does not expose SetMaxMemory in this version; the per-execution heap ceiling
// is enforced asynchronously by the heap-growth watchdog in Run.
func (e *JSExecutor) applyVMSandboxLimits(vm *goja.Runtime, cfg SandboxConfig) {
	vm.SetMaxCallStackSize(cfg.CallStackSize)
	if setter, ok := any(vm).(interface{ SetMaxMemory(int64) }); ok {
		setter.SetMaxMemory(int64(cfg.MemoryLimitBytes))
	}
}
