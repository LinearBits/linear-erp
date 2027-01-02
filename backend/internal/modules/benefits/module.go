package benefits

import (
	benefitsservice "github.com/LinearBits/linear-erp/internal/modules/benefits/service"
	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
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
	spec := benefitstypes.PluginSpec()
	svc := benefitsservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			benefitstypes.EntityBenefitPlan: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizePlanCreate
				cfg.NormalizeUpdate = svc.NormalizePlanUpdate
				cfg.AfterLifecycle = svc.ValidatePlanLifecycle
			},
			benefitstypes.EntityBenefitEnrollment: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeEnrollmentCreate
				cfg.NormalizeUpdate = svc.NormalizeEnrollmentUpdate
				cfg.AfterLifecycle = svc.ValidateEnrollmentLifecycle
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			benefitsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
