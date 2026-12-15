package nodes

import (
	"errors"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

const (
	// DefaultScriptTimeoutMs is how long a code node's script may run when the
	// node sets no timeout.
	DefaultScriptTimeoutMs = 500
	// MaxScriptTimeoutMs keeps a script well inside the executor's per-node
	// time budget.
	MaxScriptTimeoutMs = 60_000
)

// RunScript runs a code node's script in the sandboxed JavaScript executor of
// the node's environment, with input bound to the global "json", under the
// node's optional "timeout" input (whole milliseconds, 1 to
// MaxScriptTimeoutMs). It returns the script's value in plain JSON shape.
//
// When the timeout is invalid, no executor is configured, or the script
// throws or times out, it returns the failed result for the node to return as
// it is. A script failure reported only in an output would let the run finish
// as completed with every downstream step silently skipped; the "error"
// output still carries the message for nodes that continue on error.
func RunScript(nc NodeContext, nodeID, script string, input any) (any, *NodeResult) {
	timeoutMs := DefaultScriptTimeoutMs
	if raw := nc.Inputs["timeout"]; raw != nil {
		var ok bool
		if timeoutMs, ok = ToInt(raw); !ok || timeoutMs < 1 || timeoutMs > MaxScriptTimeoutMs {
			return nil, &NodeResult{Error: fmt.Sprintf("Invalid timeout: expected a whole number of milliseconds from 1 to %d", MaxScriptTimeoutMs)}
		}
	}
	executor := CodeExecutorFrom(nc.Env)
	if executor == nil {
		return nil, &NodeResult{Error: "Code execution is not configured on this server."}
	}
	started := time.Now()
	value, err := executor.RunWithTimeoutMs(ExecutionContext(nc.Ctx, nodeID), script, input, timeoutMs)
	if err != nil {
		message := scriptError(err, timeoutMs, time.Since(started))
		return nil, &NodeResult{Error: "Script failed: " + message, Outputs: map[string]any{"error": message}}
	}
	return NormalizeValue(value), nil
}

// scriptError words why a script did not finish. The platform stops every
// script after scripting.MaxSandboxTimeout, however long a timeout the step
// was given. A script stopped there, before its own timeout was up, is told
// which limit it ran into: "timed out" alone would send the author of a step
// with a 30 second timeout looking for a script that runs 30 seconds.
func scriptError(err error, timeoutMs int, elapsed time.Duration) string {
	limit := scripting.MaxSandboxTimeout
	if !errors.Is(err, scripting.ErrTimeout) || elapsed < limit || elapsed >= time.Duration(timeoutMs)*time.Millisecond {
		return err.Error()
	}
	return fmt.Sprintf("%s: the platform stops every script after %d ms, although this step's timeout is %d ms",
		err.Error(), limit.Milliseconds(), timeoutMs)
}
