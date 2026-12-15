package scripting

import (
	"context"
)

// CodeExecutor is the interface workflow nodes use for sandboxed JS execution.
type CodeExecutor interface {
	RunWithTimeoutMs(ctx context.Context, script string, jsonInput any, timeoutMs int) (any, error)
}
