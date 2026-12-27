package memberships

import (
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	membershipstypes "github.com/LinearBits/linear-erp/internal/modules/memberships/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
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

type Module struct {
	pluginkit.Plugin
	svc *membershipsservice.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := membershipstypes.PluginSpec()
	svc := membershipsservice.New(deps)
	return &Module{svc: svc, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			membershipstypes.EntityMember: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					membershipsservice.NormalizeMemberCreate,
					membershipsservice.NormalizeMemberUpdate,
				)(cfg)
				cfg.BeforeCreate = svc.RuleMemberCreate
				cfg.BeforeUpdate = svc.RuleMemberUpdate
				// A member is known by its number; the name is optional and the
				// platform's default search fields have no other member column.
				cfg.SearchFields = []string{"member_number", "name", "email", "phone", "id"}
			},
			membershipstypes.EntityMembershipTier: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					membershipsservice.NormalizeMembershipTierCreate,
					membershipsservice.NormalizeMembershipTierUpdate,
				)(cfg)
				cfg.BeforeUpdate = crud.UpdateHookFromHook(membershipsservice.CheckTierTerms)
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			membershipsservice.RegisterFunctions(registry, svc)
		}),
		Subscribers: svc.RegisterSubscribers,
	})}
}

var (
	_ pluginkit.Plugin              = (*Module)(nil)
	_ pluginkit.CapabilityRegistrar = (*Module)(nil)
)

// RegisterCapabilities publishes how an invoice starts the memberships it
// bills, and how points move a member up.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapMembershipBilling, plugincaps.SourceBillingPort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapMembershipTiers, plugincaps.MembershipTiersPort(m.svc)),
	)
}
