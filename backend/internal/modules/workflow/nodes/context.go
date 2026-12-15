package nodes

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func ExecutionContext(ctx context.Context, operation string) context.Context {
	if ctx != nil {
		return ctx
	}
	return logging.RootContext("workflow", operation)
}
