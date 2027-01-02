package tickets

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	ticketsservice "github.com/LinearBits/linear-erp/internal/modules/tickets/service"
	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/assignmentnotice"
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
	svc *ticketsservice.Service
}

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := ticketstypes.PluginSpec()
	svc := ticketsservice.New(deps)
	svc.RegisterMail()
	assigned := assignmentnotice.Notifier{
		Deps: deps, Entity: ticketstypes.EntityTicket, Noun: "Ticket", NumberField: "ticket_number", Link: "/support/ticket?id=",
	}
	return &Module{svc: svc, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			ticketstypes.EntityTicket: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeNewTicket
				cfg.NormalizeUpdate = svc.NormalizeTicketChange
				cfg.BeforeCreate = svc.OpenedAtBeforeCreate
				cfg.AfterCreate = assigned.Created
				cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
					return errors.Join(svc.OpenedAtBeforeUpdate(ctx, id, data), assigned.Updating(ctx, id, data))
				}
				cfg.EventCreated = events.TicketCreated
				cfg.StatusEvents = map[string]events.Type{
					"resolved": events.TicketResolved,
					"closed":   events.TicketClosed,
				}
				// assigned_to_id is a user of this company, not any id.
				entityplugin.WithPartyRefs(deps.CRUD, ticketstypes.EntityTicket,
					entityplugin.PartyRef{Field: "assigned_to_id", Kind: entityplugin.PartyUser, Label: "assignee"},
				)(cfg)
			},
			ticketstypes.EntityTicketComment: func(cfg *crud.EntityConfig) {
				cfg.NormalizeCreate = svc.NormalizeNewTicketComment
				cfg.AfterCreate = svc.RecordReply
				cfg.NormalizeUpdate = svc.NormalizeTicketCommentChange
				cfg.AfterUpdate = svc.SyncReplyOnCommentUpdate
				cfg.AfterLifecycle = svc.SyncReplyOnCommentLifecycle
			},
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			ticketsservice.RegisterFunctions(registry, svc)
		}),
	})}
}

var _ pluginkit.Plugin = (*Module)(nil)

// RegisterCapabilities publishes a customer's own tickets.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapCustomerTickets, plugincaps.CustomerTicketsPort(m.svc)),
	)
}
