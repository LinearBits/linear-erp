package rma

import (
	"github.com/LinearBits/linear-erp/internal/domain/events"
	rmaservice "github.com/LinearBits/linear-erp/internal/modules/rma/service"
	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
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
	spec := rmatypes.PluginSpec()
	svc := rmaservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			rmatypes.EntityRmaRequest: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeRequestCreate
				cfg.NormalizeUpdate = svc.NormalizeRequestUpdate
				cfg.BeforeCreate = rmaservice.NormalizeRmaRequestCreate
				cfg.BeforeUpdate = crud.UpdateHookFromHook(rmaservice.NormalizeRmaRequestUpdate)
				// submit/approve/reject persist via CRUD Update → transactional outbox.
				cfg.StatusEvents = map[string]events.Type{
					"submitted": events.RmaSubmitted,
					"approved":  events.RmaApproved,
					"rejected":  events.RmaRejected,
				}
			},
			rmatypes.EntityRmaItem: svc.RmaItemConfig(),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			rmaservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
