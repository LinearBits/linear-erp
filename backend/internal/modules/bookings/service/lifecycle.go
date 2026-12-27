package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyBookingTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "appointment"
	transition.RequiredMessage = "appointment is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  NormalizeAppointmentUpdate,
	})
}

// ConfirmBooking transitions a draft or scheduled appointment to confirmed.
func (s *Service) ConfirmBooking(ctx context.Context, data map[string]any) error {
	return s.applyBookingTransition(ctx, "ConfirmBooking", data, entityplugin.LifecycleTransition{
		From:        []string{"draft", "scheduled"},
		To:          "confirmed",
		DefaultFrom: "scheduled",
		FromMessage: "appointment can only be confirmed from draft or scheduled status",
	})
}

// CancelBooking transitions an appointment to cancelled with optional reason.
func (s *Service) CancelBooking(ctx context.Context, data map[string]any, reason string) error {
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	if err := s.evaluateCancellationPolicy(policyCtx, data, s.deps.Now(policyCtx)); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if data != nil && reason != "" {
		data["cancellation_reason"] = reason
	}
	if err := s.applyBookingTransition(policyCtx, "CancelBooking", data, entityplugin.LifecycleTransition{
		From:           []string{"draft", "scheduled", "confirmed"},
		To:             "cancelled",
		TimestampField: "cancelled_at",
		DefaultFrom:    "scheduled",
		FromMessage:    "cannot cancel a completed, no-show, or already cancelled appointment",
	}); err != nil {
		return err
	}
	if data != nil {
		if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
			data["raw_payload"] = raw
		}
	}
	return nil
}

// MarkNoShow transitions a scheduled or confirmed appointment to no_show once
// its start time (plus a grace period) has passed, and charges the company's
// no-show fee when it asks one. A cancellation rule of the company's that names
// no-shows decides about them instead: what it asks waits for staff, like the
// fee of a cancelled booking.
func (s *Service) MarkNoShow(ctx context.Context, data map[string]any) error {
	var answer *cancellationAnswer
	asked, decisions := logicinvoke.WithDecisions(ctx)
	if data != nil {
		start, err := parseAppointmentTime(data, "appointment_start")
		if err != nil {
			return err
		}
		if err := checkNoShowTiming(map[string]any{"status": "no_show"}, start, s.deps.Now(ctx)); err != nil {
			return err
		}
		if answer, err = s.askAboutNoShow(asked, data); err != nil {
			return err
		}
	}
	if err := s.applyBookingTransition(ctx, "MarkNoShow", data, entityplugin.LifecycleTransition{
		From:           []string{"scheduled", "confirmed"},
		To:             "no_show",
		TimestampField: "no_show_at",
		DefaultFrom:    "scheduled",
		AlreadyMessage: "appointment is already marked no-show",
		FromMessage:    "appointment can only be marked no-show from scheduled or confirmed status",
	}); err != nil {
		return err
	}
	if answer == nil {
		s.chargeNoShow(ctx, data)
		return nil
	}
	terms, err := s.termsOf(ctx, data, answer)
	if err != nil {
		return err
	}
	if terms != nil {
		terms.record(data)
		keepSaid(data, terms.said())
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
	return nil
}
