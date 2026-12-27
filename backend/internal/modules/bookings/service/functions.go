package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type cancelBookingPayload struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
	// CancelledBy is who called it off, as the cancellation rule reads it:
	// "customer" or "staff". Left out, it is the customer, except where a
	// workflow cancels: that is the company's own doing.
	CancelledBy string `json:"cancelled_by"`
}

// cancelledFor marks ctx with who called a booking off.
func cancelledFor(ctx context.Context, by string) (context.Context, error) {
	switch strings.ToLower(strings.TrimSpace(by)) {
	case "customer":
		return ctx, nil
	case "staff":
		return byStaff(ctx), nil
	case "":
		if _, workflow := events.WorkflowOriginFromContext(ctx); workflow {
			return byStaff(ctx), nil
		}
		return ctx, nil
	}
	return nil, apperr.Validation("cancelled_by is customer or staff")
}

type cancelForCustomerPayload struct {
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
			ctx, err := cancelledFor(ctx, req.CancelledBy)
			if err != nil {
				return nil, err
			}
			return svc.CancelAppointment(ctx, req.ID, req.Reason)
		},
		functions.WithPermission("appointment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "appointment", ReasonKey: "reason"}),
	)
	// A workflow sends an action no more than the record and a reason, so what
	// it calls off for the customer has an action of its own.
	functions.RegisterTyped(registry, "cancelBookingForCustomer",
		func(ctx context.Context, req cancelForCustomerPayload) (map[string]any, error) {
			return svc.CancelAppointment(ctx, req.ID, req.Reason)
		},
		functions.WithPermission("appointment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "appointment", ReasonKey: "reason"}),
	)
	functions.RegisterMapLifecycleLocked(registry, "markNoShow", "appointment",
		"appointment", plugincaps.ActionEdit, svc.deps, svc.MarkNoShow)
	registerBilling(registry, svc, "completeBooking", svc.completeBooking)
	registerBilling(registry, svc, "billBooking", svc.billCompleted)
	functions.RegisterTyped(registry, "getBookingCancellation", svc.GetCancellation,
		functions.WithPermission("appointment", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, settleAction, svc.SettleCancellation,
		functions.WithPermission("appointment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "appointment", ReasonKey: "reason", ActionKey: "outcome", Actions: settleOutcomes,
		}))
	functions.RegisterTyped(registry, "listAppointmentMessages", CustomerMail(svc.deps, nil).MessagesOf,
		functions.WithPermission("appointment", plugincaps.ActionView), functions.WithReadOnly())
}

// billBookingPayload names a booking to bill. A service sold as a product
// tracked by serial number or batch ships the units named here; inventory
// chooses the ones left out, and the warehouse when none is named.
type billBookingPayload struct {
	ID string `json:"id"`
	plugincaps.UnitPick
}

// registerBilling registers a lifecycle function of the locked appointment
// that may raise its invoice.
func registerBilling(registry *functions.Registry, svc *Service, name string, bill func(context.Context, map[string]any, plugincaps.UnitPick) error) {
	functions.RegisterTyped(registry, name,
		func(ctx context.Context, req billBookingPayload) (map[string]any, error) {
			return persistAppointmentAction(ctx, svc.deps, name, req.ID, func(ctx context.Context, data map[string]any) error {
				return bill(ctx, data, req.UnitPick)
			})
		},
		functions.WithPermission("appointment", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "appointment"}),
	)
}

// CancelAppointment cancels the stored appointment with its row locked.
func (s *Service) CancelAppointment(ctx context.Context, id, reason string) (map[string]any, error) {
	return persistAppointmentAction(ctx, s.deps, "cancelBooking", id, func(ctx context.Context, data map[string]any) error {
		return s.CancelBooking(ctx, data, reason)
	})
}

const settleAction = "settleBookingCancellation"

// settleSuffix ends the outcomes of settleAction where they stand among the
// other actions on a booking: "close" alone would close the booking.
const settleSuffix = "_cancellation"

var settleOutcomes = []string{"apply" + settleSuffix, "forgive" + settleSuffix, "close" + settleSuffix, "reopen" + settleSuffix}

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
		Actions:       map[string]crud.ActionFunc{strings.ToLower(action): fn},
	}, id, action)
}
