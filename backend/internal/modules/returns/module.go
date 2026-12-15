package returns

import (
	returnsrepo "github.com/LinearBits/linear-erp/internal/modules/returns/repository"
	returnsservice "github.com/LinearBits/linear-erp/internal/modules/returns/service"
	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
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
	deps pluginkit.ServiceDeps
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := returnstypes.PluginSpec()
	return &Module{
		Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
			Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
				returnsservice.RegisterFunctions(registry, NewReturnsProcessPort(deps), returnsrepo.NewRepository(deps.DB))
			}),
		}),
		deps: deps,
	}
}

var (
	_ pluginkit.Plugin              = (*Module)(nil)
	_ pluginkit.CapabilityRegistrar = (*Module)(nil)
)
