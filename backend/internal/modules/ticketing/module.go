package ticketing

import (
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	ticketingtypes "github.com/LinearBits/linear-erp/internal/modules/ticketing/types"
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
	svc *ticketingservice.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := ticketingtypes.PluginSpec()
	svc := ticketingservice.New(deps)
	return &Module{svc: svc, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			ticketingtypes.EntityTicketType: func(cfg *crud.EntityConfig) {
				entityplugin.WithCreateUpdateNormalizers(
					ticketingservice.NormalizeTicketTypeCreate,
					ticketingservice.NormalizeTicketTypeUpdate,
				)(cfg)
				cfg.BeforeCreate = svc.ValidateTicketTypeCreate
				cfg.BeforeUpdate = svc.ValidateTicketTypeUpdate
				cfg.BeforeDelete = svc.BeforeDeleteTicketType
			},
			ticketingtypes.EntityIssuedTicket: entityplugin.WithCreateUpdateNormalizers(
				ticketingservice.NormalizeIssuedTicketCreate,
				ticketingservice.NormalizeIssuedTicketUpdate,
			),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			ticketingservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)

// RegisterCapabilities publishes ticketing's side of billing admissions on
// till sales and sales invoices.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapTicketBilling, plugincaps.SourceBillingPort(m.svc)),
	)
}
