package nodes

import "github.com/LinearBits/linear-erp/internal/platform/scripting"

// CodeExecutorFrom returns a sandboxed JavaScript executor from a node
// environment. It accepts either Env or a bare CodeExecutor, and nil when
// neither is present.
func CodeExecutorFrom(env any) scripting.CodeExecutor {
	if env == nil {
		return nil
	}
	if e, ok := env.(Env); ok && e.JS != nil {
		if exec, ok := e.JS.(scripting.CodeExecutor); ok {
			return exec
		}
	}
	if exec, ok := env.(scripting.CodeExecutor); ok {
		return exec
	}
	return nil
}
