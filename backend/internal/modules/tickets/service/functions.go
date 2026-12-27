package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type closeTicketPayload struct {
	ID         string `json:"id"`
	Resolution string `json:"resolution"`
}

// RegisterFunctions wires ticket lifecycle helpers into the platform function
// registry. A persisted ticket transitions from its stored status with the row
// locked, so concurrent resolve and close cannot both apply.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	registerReplyFunctions(registry, svc)
	functions.RegisterTyped(registry, "escalateTicket",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return persistTicketAction(ctx, svc, "escalateTicket", req.ID, svc.EscalateTicket)
		},
		functions.WithPermission("ticket", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "ticket"}),
	)
	functions.RegisterTyped(registry, "resolveTicket",
		func(ctx context.Context, req closeTicketPayload) (map[string]any, error) {
			return persistTicketAction(ctx, svc, "resolveTicket", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.ResolveTicket(ctx, data, req.Resolution)
				})
		},
		functions.WithPermission("ticket", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "ticket", ReasonKey: "resolution"}),
	)
	functions.RegisterTyped(registry, "closeTicket",
		func(ctx context.Context, req closeTicketPayload) (map[string]any, error) {
			return persistTicketAction(ctx, svc, "closeTicket", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.CloseTicket(ctx, data, req.Resolution)
				})
		},
		functions.WithPermission("ticket", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "ticket", ReasonKey: "resolution"}),
	)
}

func registerReplyFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "getTicketReplyTarget",
		func(ctx context.Context, req struct {
			TicketID string `json:"ticket_id"`
		}) (*ReplyTarget, error) {
			return svc.TicketReplyTarget(ctx, req.TicketID)
		},
		functions.WithPermission("ticketcomment", plugincaps.ActionCreate),
		functions.WithReadOnly(),
	)
	functions.RegisterTyped(registry, "resendTicketReply",
		func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
			return svc.ResendTicketReply(ctx, req.ID)
		},
		functions.WithPermission("ticketcomment", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "ticketComment"}),
	)
}

func persistTicketAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	// Persist through the registered entity service so NormalizeTicketUpdate
	// runs on the patch. Passing the CRUD port would skip that normalizer.
	key := strings.ToLower(strings.TrimSpace(action))
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    "Ticket",
		DefaultAction: key,
		Actions:       map[string]crud.ActionFunc{key: fn},
	}, id, key)
}
