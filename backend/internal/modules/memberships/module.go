package memberships

import (
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	membershipstypes "github.com/LinearBits/linear-erp/internal/modules/memberships/types"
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
	spec := membershipstypes.PluginSpec()
	svc := membershipsservice.New(deps)
	return &Module{Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			membershipstypes.EntityMember: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					membershipsservice.NormalizeMemberCreate,
					membershipsservice.NormalizeMemberUpdate,
				)(cfg)
				cfg.BeforeUpdate = crud.UpdateHookFromHook(membershipsservice.CheckMemberDates)
				// A member is known by its number; the name is optional and the
				// platform's default search fields have no other member column.
				cfg.SearchFields = []string{"member_number", "name", "email", "phone", "id"}
			},
			membershipstypes.EntityMembershipTier: entityplugin.WithCreateUpdateNormalizers(
				membershipsservice.NormalizeMembershipTierCreate,
				membershipsservice.NormalizeMembershipTierUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			membershipsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)
