package b2b

import (
	"context"

	b2bservice "github.com/LinearBits/linear-erp/internal/modules/b2b/service"
	b2btypes "github.com/LinearBits/linear-erp/internal/modules/b2b/types"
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
	spec := b2btypes.PluginSpec()
	svc := b2bservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			b2btypes.EntityB2bContract: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(b2bservice.NormalizeB2bContractCreate, b2bservice.NormalizeB2bContractUpdate)(cfg)
				cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					if err := b2bservice.NormalizeB2bContractUpdate(ctx, data); err != nil {
						return err
					}
					return svc.GuardActiveContractUpdate(ctx, id, data)
				}
			},
			b2btypes.EntityB2bTier: entityplugin.WithCreateUpdateNormalizers(
				b2bservice.NormalizeB2bTierCreate,
				b2bservice.NormalizeB2bTierUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			b2bservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
