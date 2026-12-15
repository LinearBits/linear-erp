package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	EntityTicket        = "Ticket"
	EntityTicketComment = "TicketComment"
)

// Statuses are the statuses stored for a ticket. The database check allows
// the same set.
var Statuses = []string{"open", "pending", "resolved", "closed"}

// Priorities are the priorities stored for a ticket. The ticket form offers
// the same set.
var Priorities = []string{"low", "normal", "high", "urgent"}

// lifecycleFields change only through escalateTicket, resolveTicket and
// closeTicket; generic creates and updates strip them.
var lifecycleFields = []string{"status", "resolved_at"}

// NumberField holds a ticket's number, TKT-000042 from the company's
// NumberSeries: assigned on create, then fixed.
const (
	NumberField  = "ticket_number"
	NumberSeries = "ticket"
	NumberPrefix = "TKT"
)

// serverFields are never written by generic creates and updates: the
// lifecycle fields and the ticket number.
var serverFields = append(append([]string{}, lifecycleFields...), NumberField)

// archiveOnly removes a record by archiving it. A void stores the status
// 'voided', which the ticket status check refuses.
const archiveOnly = pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable

// PluginSpec returns the tickets entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "tickets",
		Title:            "Helpdesk Tickets",
		Description:      "Helpdesk tickets and their comment threads",
		CatalogStatus:    "promoted",
		EnabledByDefault: false,
		Entities: []entityplugin.EntitySpec{
			{
				Name:             EntityTicket,
				Table:            "tickets",
				PolicyFlags:      archiveOnly,
				AllowedStatuses:  Statuses,
				DefaultStatus:    "open",
				RequiredFields:   []string{"subject"},
				RestrictedFields: serverFields,
				// A customer's tickets, an agent's queue, the urgent ones.
				AllowedFilterFields: []string{"customer_id", "assigned_to_id", "priority"},
				Transitions: []pluginkit.StatusTransition{
					{From: "open", To: "pending"},
					{From: "open", To: "resolved"},
					{From: "pending", To: "resolved"},
					{From: "open", To: "closed"},
					{From: "pending", To: "closed"},
					{From: "resolved", To: "closed"},
				},
			},
			// A ticket's thread is its comments: listed by ticket_id.
			{Name: EntityTicketComment, Table: "ticket_comments", PolicyFlags: archiveOnly, AllowedFilterFields: []string{"ticket_id", "author_id"}},
		},
		Functions: []string{
			"escalateTicket",
			"resolveTicket",
			"closeTicket",
		},
	}
}
