package forecasting

import (
	forecastingservice "github.com/LinearBits/linear-erp/internal/modules/forecasting/service"
	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := forecastingtypes.PluginSpec()
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			forecastingtypes.EntityForecastModel: entityplugin.WithCreateUpdateNormalizers(
				forecastingservice.NormalizeForecastModelCreate,
				forecastingservice.NormalizeForecastModelUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			forecastingservice.RegisterFunctions(registry, forecastingservice.New(deps))
		}),
	})}
}

// RegisterCapabilities binds forecasting.product_move: the catalog carries the
// forecast rows along when it moves a product to another company.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindingsFrom(registry, "forecasting",
		pluginkit.BindCapability(plugincaps.CapForecastProductMove, forecastingservice.ProductMovePort{}),
	)
}

var (
	_ pluginkit.Plugin              = (*Module)(nil)
	_ pluginkit.CapabilityRegistrar = (*Module)(nil)
)
