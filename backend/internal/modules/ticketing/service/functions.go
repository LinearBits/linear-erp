package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires ticket selling and redemption into the platform
// function registry. issueTicket sells one new ticket of a ticket type
// ({"ticket_type_id", "customer_id"?, "name"?, "event_id"?, and for a type
// sold as a tracked product "warehouse_id"?, "serial_numbers"?, "batches"?});
// redeemTicket runs with the stored ticket row locked so two concurrent scans
// cannot both admit it. voidTicket ({"id", "reason"}) voids an unused ticket
// and returns its unit to the ticket type.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapFunc(registry, "issueTicket", func(ctx context.Context, payload map[string]any) (any, error) {
		return svc.IssueNewTicket(ctx, payload)
	}, functions.WithPermission("issuedticket", plugincaps.ActionEdit), functions.WithRecord("TicketType", "ticket_type_id"))
	functions.RegisterMapLifecycleLocked(registry, "redeemTicket", "issuedTicket",
		"issuedticket", plugincaps.ActionEdit, svc.deps, svc.RedeemTicket)
	functions.RegisterTyped(registry, "voidTicket", svc.VoidTicket,
		functions.WithPermission("issuedticket", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "issuedTicket", ReasonKey: "reason", ReasonRequired: true}))
}
