package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) applyReservationTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "reservation"
	transition.RequiredMessage = "reservation is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeReservationUpdate,
	})
}

// ConfirmReservation transitions a pending, draft, or scheduled reservation to
// confirmed. One whose deposit is not paid waits for it, or for somebody to let
// it go.
func (s *Service) ConfirmReservation(ctx context.Context, data map[string]any) error {
	if depositStatus(data) == depositDue {
		companyID := tenant.FromContext(ctx).CompanyID
		currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, companyID)
		if err != nil {
			return err
		}
		decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, companyID)
		if err != nil {
			return err
		}
		return logicinvoke.Refused(ctx, reservationsSeatingPolicyLogicKey,
			apperr.Validation(fmt.Sprintf("A deposit of %.*f %s is due for this reservation. Take it, or let the guest book without it, then confirm.",
				int(decimals), conv.ToFloat64(data["deposit_amount"]), currency)).
				WithDetails(map[string]any{"reason": "deposit_due"}))
	}
	if err := s.applyReservationTransition(ctx, "ConfirmReservation", data, entityplugin.LifecycleTransition{
		From:        []string{"pending", "draft", "scheduled"},
		To:          "confirmed",
		DefaultFrom: "pending",
		FromMessage: "reservation can only be confirmed from pending, draft, or scheduled status",
	}); err != nil {
		return err
	}
	return s.checkTableAvailability(ctx, conv.AsString(data["id"]), data)
}

// MarkReservationNoShow transitions a scheduled or confirmed reservation to no_show.
// The reservation time must have passed: a guest cannot miss a booking that
// has not started yet.
func (s *Service) MarkReservationNoShow(ctx context.Context, data map[string]any) error {
	if data != nil {
		at, ok := reservationTime(data["reservation_time"])
		if !ok {
			return apperr.Validation("reservation_time is required to mark a reservation no-show")
		}
		now := s.deps.Now(ctx)
		if now.Before(at) {
			return apperr.Validation("a reservation can only be marked no-show after its time has passed")
		}
		seating, err := s.seating(ctx, data)
		if err != nil {
			return err
		}
		if seating.usedLogic && seating.noShowGrace > 0 && now.Before(at.Add(seating.noShowGrace)) {
			until := at.Add(seating.noShowGrace).In(companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID))
			return logicinvoke.Refused(ctx, reservationsSeatingPolicyLogicKey, apperr.Validation(
				"The guest still has until "+until.Format("15:04")+" to arrive. Mark the no-show after that."))
		}
	}
	dropUnpaidDeposit(data)
	return s.applyReservationTransition(ctx, "MarkReservationNoShow", data, entityplugin.LifecycleTransition{
		From:           []string{"scheduled", "confirmed"},
		To:             "no_show",
		DefaultFrom:    "scheduled",
		AlreadyMessage: "reservation is already marked no-show",
		FromMessage:    "reservation can only be marked no-show from scheduled or confirmed status",
	})
}

// CancelReservation transitions a reservation to cancelled with optional reason.
func (s *Service) CancelReservation(ctx context.Context, data map[string]any, reason string) error {
	reason = strings.TrimSpace(reason)
	if data != nil && reason != "" {
		data["cancellation_reason"] = reason
	}
	dropUnpaidDeposit(data)
	if err := s.applyReservationTransition(ctx, "CancelReservation", data, entityplugin.LifecycleTransition{
		From:           []string{"pending", "draft", "scheduled", "confirmed"},
		To:             "cancelled",
		TimestampField: "cancelled_at",
		DefaultFrom:    "pending",
		FromMessage:    "cannot cancel a completed or no-show reservation",
	}); err != nil {
		return err
	}
	// Whether a deposit goes back is decided by this moment.
	data["cancelled_at"] = s.deps.Now(ctx).UTC()
	return nil
}

// dropUnpaidDeposit stops asking for a deposit nobody will pay now. One that
// was paid stays held until somebody returns or keeps it.
func dropUnpaidDeposit(data map[string]any) {
	if data != nil && depositStatus(data) == depositDue {
		data["deposit_status"], data["deposit_amount"] = nil, nil
	}
}
