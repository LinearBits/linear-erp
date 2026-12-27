package service

import (
	"strings"

	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type cancelEventPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires event lifecycle helpers into the platform function
// registry. A persisted event transitions from its stored status with the row
// locked, so a concurrent start and cancel cannot both apply.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "scheduleEvent", "event",
		"event", plugincaps.ActionEdit, svc.Deps(), svc.ScheduleEvent)
	functions.RegisterMapLifecycleLocked(registry, "publishEvent", "event",
		"event", plugincaps.ActionEdit, svc.Deps(), svc.PublishEvent)
	functions.RegisterMapLifecycleLocked(registry, "startEvent", "event",
		"event", plugincaps.ActionEdit, svc.Deps(), svc.StartEvent)
	functions.RegisterMapLifecycleLocked(registry, "completeEvent", "event",
		"event", plugincaps.ActionEdit, svc.Deps(), svc.CompleteEvent)
	functions.RegisterTyped(registry, "cancelEvent",
		func(ctx context.Context, req cancelEventPayload) (map[string]any, error) {
			return persistEventAction(ctx, svc.Deps(), req.ID, func(ctx context.Context, data map[string]any) error {
				if err := svc.CancelEvent(ctx, data, req.Reason); err != nil {
					return err
				}
				id := strings.TrimSpace(req.ID)
				if err := svc.cancelEventSessions(ctx, id); err != nil {
					return err
				}
				return svc.voidEventTickets(ctx, id)
			})
		},
		functions.WithPermission("event", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "event", ReasonKey: "reason"}),
	)
}

// persistEventAction locks the stored event and persists through its entity
// service, the same path schedule, publish, start and complete use, so the
// update normalizer runs on the patch.
func persistEventAction(
	ctx context.Context,
	lock pluginkit.ServiceDeps,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	return crud.ApplyEntityActionLocked(ctx, lock, crud.ApplyActionConfig{
		EntityName:    "Event",
		DefaultAction: "cancelevent",
		Actions:       map[string]crud.ActionFunc{"cancelevent": fn},
	}, id, "cancelevent")
}
