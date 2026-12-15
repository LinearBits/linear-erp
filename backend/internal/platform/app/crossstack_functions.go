package app

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// RegisterCrossStackFunctions wires platform lifecycle helpers that are typed on
// the frontend registry but are not owned by a single domain module.
func RegisterCrossStackFunctions(registry *functions.Registry) {
	functions.RegisterTyped(registry, "module_background_start",
		func(_ context.Context, req map[string]any) (any, error) {
			return map[string]any{"ok": true, "module": req["module"], "phase": "background_start"}, nil
		},
		functions.WithPermission("settings", platformauth.ActionView),
	)
	functions.RegisterTyped(registry, "module_shutdown",
		func(_ context.Context, req map[string]any) (any, error) {
			return map[string]any{"ok": true, "module": req["module"], "phase": "shutdown"}, nil
		},
		functions.WithPermission("settings", platformauth.ActionConfigure),
	)
}
