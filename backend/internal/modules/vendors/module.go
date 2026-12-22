package vendors

import (
	vendorsservice "github.com/LinearBits/linear-erp/internal/modules/vendors/service"
	vendorstypes "github.com/LinearBits/linear-erp/internal/modules/vendors/types"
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

type Module struct {
	pluginkit.Plugin
	svc *vendorsservice.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := vendorstypes.PluginSpec()
	svc := vendorsservice.New(deps)
	return &Module{
		Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
			Configurers: map[string]entityplugin.EntityConfigMutator{
				vendorstypes.EntityVendor: func(cfg *crud.EntityConfig) {
					cfg.NormalizeCreate = svc.NormalizeCreate
					cfg.NormalizeUpdate = svc.NormalizeUpdate
				},
				vendorstypes.EntityVendorContract: func(cfg *crud.EntityConfig) {
					entityplugin.WithCreateUpdateNormalizers(svc.NormalizeContractCreate, svc.NormalizeContractUpdate)(cfg)
					// The period check needs the stored dates too: it runs on
					// the merged document, once.
					cfg.BeforeUpdate = crud.UpdateHookFromHook(vendorsservice.NormalizeVendorContractUpdate)
				},
				vendorstypes.EntityVendorItem: svc.ConfigureItem,
			},
			Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
				vendorsservice.RegisterFunctions(registry, svc)
			}),
		}),
		svc: svc,
	}
}

var (
	_ pluginkit.Plugin              = (*Module)(nil)
	_ pluginkit.CapabilityRegistrar = (*Module)(nil)
)
