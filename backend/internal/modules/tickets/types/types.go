package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
// lifecycle fields, the ticket number, where the ticket came from and what the
// replies on it record.
var serverFields = append(append([]string{}, lifecycleFields...), NumberField,
	"ticket_origin", "first_response_at", "last_reply_at", "last_reply_role", "reply_count")

// commentServerFields say who a comment is from and whether it reached the
// customer; the server sets them.
var commentServerFields = []string{
	"author_role", "author_profile_id", "author_name", "idempotency_key",
	"email_to", "email_status", "email_sent_at", "email_error",
}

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
		Requires:         []pluginkit.Capability{pluginkit.Capability(plugincaps.CapAuthorization)},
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
			{Name: EntityTicketComment, Table: "ticket_comments", PolicyFlags: archiveOnly, RestrictedFields: commentServerFields, AllowedFilterFields: []string{"ticket_id", "author_id", "email_status"}},
		},
		// A customer's own tickets, on the page they open without an account.
		Provides:    []pluginkit.Capability{pluginkit.Capability(plugincaps.CapCustomerTickets)},
		Permissions: []entityplugin.PermissionSpec{{Resource: "ticketcomment", Actions: []string{"create"}}},
		Functions: []string{
			"escalateTicket",
			"resolveTicket",
			"closeTicket",
			"getTicketReplyTarget",
			"resendTicketReply",
		},
	}
}
