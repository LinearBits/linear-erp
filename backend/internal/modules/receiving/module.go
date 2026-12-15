package receiving

import (
	receivingservice "github.com/LinearBits/linear-erp/internal/modules/receiving/service"
	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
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
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	return &Module{
		Plugin: entityplugin.NewPromotedModule(deps, receivingtypes.PluginSpec(), pluginManifest, entityplugin.PromotedOptions{
			Functions: func(r any) {
				receivingservice.RegisterFunctions(functions.MustRegistry(r, "receiving"), NewReceiver(deps))
			},
		}),
	}
}

var _ pluginkit.Plugin = (*Module)(nil)
