package training

import (
	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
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
	spec := trainingtypes.PluginSpec()
	svc := trainingservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			trainingtypes.EntityTrainingCourse: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeCourseCreate
				cfg.NormalizeUpdate = svc.NormalizeCourseUpdate
			},
			trainingtypes.EntityTrainingEnrollment: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeEnrollmentCreate
				cfg.NormalizeUpdate = svc.NormalizeEnrollmentUpdate
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			trainingservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
