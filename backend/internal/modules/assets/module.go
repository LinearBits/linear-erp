package assets

import (
	"context"
	"time"

	assetsservice "github.com/LinearBits/linear-erp/internal/modules/assets/service"
	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Symmetry tier: promoted-entity — asset categories, depreciation schedules
// and the fixed-asset lifecycle functions.

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct{ pluginkit.Plugin }

// RegisterJobs hands the server the nightly depreciation: the embedded
// interface does not show that the plugin has any.
func (m *Module) RegisterJobs(deps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	if jobs, ok := m.Plugin.(pluginkit.JobRegistrar); ok {
		jobs.RegisterJobs(deps, register)
	}
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := assetstypes.PluginSpec()
	svc := assetsservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			assetstypes.EntityAssetCategory: entityplugin.WithCreateUpdateNormalizers(
				assetsservice.NormalizeAssetCategoryCreate,
				assetsservice.NormalizeAssetCategoryUpdate,
			),
			assetstypes.EntityDepreciationSchedule: entityplugin.WithCreateUpdateNormalizers(
				assetsservice.NormalizeDepreciationScheduleCreate,
				assetsservice.NormalizeDepreciationScheduleUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			assetsservice.RegisterFunctions(registry, svc)
		}),
		Jobs: func(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
			depreciation := assetsservice.NewDepreciationJob(jdeps.EffectivePool(deps.DB), svc, deps.IsPluginEnabled)
			register(pluginkit.BackgroundJobSpec{
				Name: "depreciation-run",
				Run: func(ctx context.Context) {
					// 03:00 UTC daily on one replica; depreciates every company through last month.
					jobs.RunDailyAt(ctx, jdeps.EffectivePool(deps.DB), "depreciation-run", jobs.AdvisoryLockKeyDepreciation, 3*time.Hour, depreciation.RunDaily)
				},
			})
		},
	})}
}

var (
	_ pluginkit.Plugin       = (*Module)(nil)
	_ pluginkit.JobRegistrar = (*Module)(nil)
)
