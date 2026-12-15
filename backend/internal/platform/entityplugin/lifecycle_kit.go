package entityplugin

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/lifecycle"
)

// LifecycleTransition re-exports the platform lifecycle transition shape so
// promoted entity modules can use entityplugin as their shared lifecycle kit.
type LifecycleTransition = lifecycle.Transition

// LifecycleAction describes one promoted-entity lifecycle operation.
type LifecycleAction struct {
	Transition LifecycleTransition
	Normalize  lifecycle.NormalizeFunc
}

// ApplyLifecycleAction applies the common transition guard/mutation behavior.
func ApplyLifecycleAction(ctx context.Context, data map[string]any, action LifecycleAction) error {
	return lifecycle.ApplyTransition(ctx, data, action.Transition, action.Normalize)
}
