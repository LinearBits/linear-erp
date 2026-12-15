package tips

import (
	"github.com/LinearBits/linear-erp/internal/domain/events"
	tipsservice "github.com/LinearBits/linear-erp/internal/modules/tips/service"
	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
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
	svc := tipsservice.New(deps)
	spec := tipstypes.PluginSpec()
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			tipstypes.EntityTipEntry: tipsservice.LockTipEntry,
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			tipsservice.RegisterFunctions(registry, svc)
		}),
		Subscribers: func(bus *events.Bus) {
			registerSubscribers(bus, deps.PluginEnabled, svc)
		},
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
