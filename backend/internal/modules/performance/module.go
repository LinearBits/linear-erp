package performance

import (
	performanceservice "github.com/LinearBits/linear-erp/internal/modules/performance/service"
	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := performancetypes.PluginSpec()
	svc := performanceservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			performancetypes.EntityPerformanceReview: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeReviewCreate
				cfg.NormalizeUpdate = svc.NormalizeReviewUpdate
			},
			performancetypes.EntityPerformanceGoal: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeGoalCreate
				cfg.NormalizeUpdate = svc.NormalizeGoalUpdate
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			performanceservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
