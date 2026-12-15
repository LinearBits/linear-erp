package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type cancelBookingPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// RegisterFunctions wires booking lifecycle helpers into the platform function registry.
// completeBooking also bills a priced booking on an invoice, and billBooking
// bills a completed one whose invoice was voided or credited.
// Confirm, cancel and no-show compete for the same appointment, so each runs
// with the stored row locked and transitions from its committed status.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterMapLifecycleLocked(registry, "confirmBooking", "appointment",
		"appointment", plugincaps.ActionEdit, svc.deps, svc.ConfirmBooking)
	functions.RegisterTyped(registry, "cancelBooking",
		func(ctx context.Context, req cancelBookingPayload) (map[string]any, error) {
			return persistAppointmentAction(ctx, svc.deps, "cancelBooking", req.ID,
				func(ctx context.Context, data map[string]any) error {
					return svc.CancelBooking(ctx, data, req.Reason)
				})
		},
		functions.WithPermission("appointment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "appointment", ReasonKey: "reason"}),
	)
	functions.RegisterMapLifecycleLocked(registry, "markNoShow", "appointment",
		"appointment", plugincaps.ActionEdit, svc.deps, svc.MarkNoShow)
	functions.RegisterMapLifecycleLocked(registry, "completeBooking", "appointment",
		"appointment", plugincaps.ActionEdit, svc.deps, svc.CompleteBooking)
	functions.RegisterMapLifecycleLocked(registry, "billBooking", "appointment",
		"appointment", plugincaps.ActionEdit, svc.deps, svc.BillBooking)
}

func persistAppointmentAction(
	ctx context.Context,
	lock pluginkit.ServiceDeps,
	action string,
	id string,
	fn crud.ActionFunc,
) (map[string]any, error) {
	return crud.ApplyEntityActionLocked(ctx, lock, crud.ApplyActionConfig{
		EntityName:    "Appointment",
		DefaultAction: action,
		Actions: map[string]crud.ActionFunc{
			"cancelbooking": fn,
		},
	}, id, action)
}
