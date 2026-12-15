package scheduling

import (
	schedulingservice "github.com/LinearBits/linear-erp/internal/modules/scheduling/service"
	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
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
	spec := schedulingtypes.PluginSpec()
	svc := schedulingservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			schedulingtypes.EntitySchedule: svc.ConfigureSchedule,
			schedulingtypes.EntityShift:    svc.ConfigureShift,
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			schedulingservice.RegisterFunctions(registry, svc)
		}),
		Subscribers: svc.RegisterSubscribers,
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
