package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityTicketType   = "TicketType"
	EntityIssuedTicket = "IssuedTicket"
)

// IssuedTicketStatuses are the statuses stored for an issued ticket. The
// database check allows the same set.
var IssuedTicketStatuses = []string{"issued", "checked_in", "voided"}

// archiveOnly removes a record by archiving it: its statuses have no
// voided, so a void would store a status the entity does not have.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the ticketing entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "ticketing",
		Title:            "Event Ticketing",
		Description:      "Ticket types for events and the tickets issued against them",
		CatalogStatus:    "promoted",
		EnabledByDefault: true,
		Permissions:      []entityplugin.PermissionSpec{{Resource: "issuedticket", Actions: []string{"edit"}}},
		Provides:         []pluginkit.Capability{pluginkit.Capability(plugincaps.CapTicketBilling)},
		// Inventory chooses the units of a ticket type sold as a tracked product.
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization},
		Uses:     []pluginkit.Capability{plugincaps.CapInventoryStock},
		Entities: []entityplugin.EntitySpec{
			// Ticket types are managed through generic CRUD; issued tickets are
			// written only by issueTicket, redeemTicket and voidTicket.
			{Name: EntityTicketType, Table: "ticket_types", PolicyFlags: archiveOnly, AllowedFilterFields: []string{"event_id", "product_id"}},
			{
				Name:            EntityIssuedTicket,
				Table:           "issued_tickets",
				ReadOnly:        true,
				AllowedStatuses: IssuedTicketStatuses,
				DefaultStatus:   "issued",
				RequiredFields:  []string{"ticket_type_id", "event_id", "ticket_code"},
				// The door looks a ticket up by its code; a type, an event and a
				// customer each list their tickets.
				// A sale or an invoice lists the tickets it billed.
				AllowedFilterFields: []string{"ticket_type_id", "event_id", "customer_id", "ticket_code", "sale_id", "invoice_id"},
				Transitions: []pluginkit.StatusTransition{
					{From: "issued", To: "checked_in"},
					{From: "issued", To: "voided"},
				},
			},
		},
		Functions: []string{
			"issueTicket",
			"redeemTicket",
			"voidTicket",
		},
	}
}
