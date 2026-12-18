package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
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

// ConfirmReservation transitions a pending, draft, or scheduled reservation to confirmed.
func (s *Service) ConfirmReservation(ctx context.Context, data map[string]any) error {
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
		seating := evaluateReservationSeatingPolicy(ctx, conv.ToInt(data["party_size"]), at, conv.AsString(data["area"]))
		if seating.usedLogic && seating.noShowGrace > 0 && now.Before(at.Add(seating.noShowGrace)) {
			return apperr.Validation("no-show grace period has not elapsed under company seating policy")
		}
	}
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
	return s.applyReservationTransition(ctx, "CancelReservation", data, entityplugin.LifecycleTransition{
		From:           []string{"pending", "draft", "scheduled", "confirmed"},
		To:             "cancelled",
		TimestampField: "cancelled_at",
		DefaultFrom:    "pending",
		FromMessage:    "cannot cancel a completed or no-show reservation",
	})
}
