package events

import (
	eventsservice "github.com/LinearBits/linear-erp/internal/modules/events/service"
	eventstypes "github.com/LinearBits/linear-erp/internal/modules/events/types"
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
	spec := eventstypes.PluginSpec()
	svc := eventsservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			eventstypes.EntityEvent: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(eventsservice.NormalizeEventCreate, eventsservice.NormalizeEventUpdate)(cfg)
				cfg.BeforeUpdate = eventsservice.ValidateEventTimesUpdate
			},
			eventstypes.EntityEventSession: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(eventsservice.NormalizeEventSessionCreate, eventsservice.NormalizeEventSessionUpdate)(cfg)
				cfg.BeforeCreate = svc.ValidateEventSessionCreate
				cfg.BeforeUpdate = svc.ValidateEventSessionUpdate
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			eventsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
