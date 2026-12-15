package execution

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

// prepareNodeRunEnv returns the context and the environment one node executes
// with, for a full run and a single-node run alike. Run parameters are exposed
// to scripts through the context; base is the run's environment (the
// executor's, or the one a single-node request supplied).
func (e *Executor) prepareNodeRunEnv(ctx context.Context, _ wftypes.Node, base any) (context.Context, any, error) {
	env, ok := base.(nodes.Env)
	if ok && len(env.Parameters) > 0 {
		return context.WithValue(ctx, scripting.ContextVariablesKey, env.Parameters), base, nil
	}
	return ctx, base, nil
}
