package service

import (
	"context"
	"strings"

	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type cancelReservationPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires reservation lifecycle helpers into the platform
// function registry. A persisted reservation transitions from its stored
// status with the row locked, and the new status is saved.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	aboutReservation := functions.WithRecord(reservationstypes.EntityReservation, "id")
	functions.RegisterMapLifecycleLocked(registry, "confirmReservation", "reservation",
		"reservation", plugincaps.ActionEdit, svc.deps, svc.ConfirmReservation)
	functions.RegisterTyped(registry, "cancelReservation",
		func(ctx context.Context, req cancelReservationPayload) (map[string]any, error) {
			return persistReservationAction(ctx, svc, "cancelReservation", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.CancelReservation(ctx, data, req.Reason)
				})
		},
		functions.WithPermission("reservation", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "reservation", ReasonKey: "reason"}),
	)
	functions.RegisterMapLifecycleLocked(registry, "markReservationNoShow", "reservation",
		"reservation", plugincaps.ActionEdit, svc.deps, svc.MarkReservationNoShow)
	functions.RegisterTyped(registry, "getReservationDeposit", svc.GetDeposit,
		functions.WithPermission("reservation", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "takeReservationDeposit", svc.TakeDeposit,
		functions.WithPermission("payment", plugincaps.ActionCreate), aboutReservation)
	functions.RegisterTyped(registry, "settleReservationDeposit", svc.SettleDeposit,
		functions.WithPermission("payment", plugincaps.ActionCreate), aboutReservation)
	functions.RegisterTyped(registry, "waiveReservationDeposit", svc.WaiveDeposit,
		functions.WithPermission("reservation", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "reservation", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "undoReservationDeposit", svc.UndoDeposit,
		functions.WithPermission("payment", plugincaps.ActionCreate), aboutReservation)
	functions.RegisterTyped(registry, "listReservationMessages", CustomerMail(svc.deps).MessagesOf,
		functions.WithPermission("reservation", plugincaps.ActionView), functions.WithReadOnly())
}

func persistReservationAction(
	ctx context.Context,
	svc *Service,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	key := strings.ToLower(strings.TrimSpace(action))
	return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
		EntityName:    reservationstypes.EntityReservation,
		DefaultAction: key,
		Actions:       map[string]crud.ActionFunc{key: fn},
	}, id, key)
}
