package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyEventTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "event"
	transition.RequiredMessage = "event is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{
		Transition: transition,
		Normalize:  normalizeEventUpdateFields,
	})
}

// ScheduleEvent transitions a draft event to scheduled.
func (s *Service) ScheduleEvent(ctx context.Context, data map[string]any) error {
	return s.applyEventTransition(ctx, "ScheduleEvent", data, entityplugin.LifecycleTransition{
		From:        []string{"draft"},
		To:          "scheduled",
		DefaultFrom: "draft",
		FromMessage: "event can only be scheduled from draft status",
	})
}

// PublishEvent transitions a draft or scheduled event to published.
func (s *Service) PublishEvent(ctx context.Context, data map[string]any) error {
	return s.applyEventTransition(ctx, "PublishEvent", data, entityplugin.LifecycleTransition{
		From:        []string{"draft", "scheduled"},
		To:          "published",
		DefaultFrom: "draft",
		FromMessage: "event can only be published from draft or scheduled status",
	})
}

// StartEvent transitions a published event to active (in progress).
func (s *Service) StartEvent(ctx context.Context, data map[string]any) error {
	return s.applyEventTransition(ctx, "StartEvent", data, entityplugin.LifecycleTransition{
		From:        []string{"published"},
		To:          "active",
		DefaultFrom: "published",
		FromMessage: "event can only be started from published status",
	})
}

// CompleteEvent transitions an active event to completed. The events table has
// no completion timestamp; updated_at records when it was completed.
func (s *Service) CompleteEvent(ctx context.Context, data map[string]any) error {
	return s.applyEventTransition(ctx, "CompleteEvent", data, entityplugin.LifecycleTransition{
		From:        []string{"active"},
		To:          "completed",
		DefaultFrom: "active",
		FromMessage: "only active events can be completed",
	})
}

// CancelEvent transitions an event to cancelled with optional reason.
func (s *Service) CancelEvent(ctx context.Context, data map[string]any, reason string) error {
	reason = strings.TrimSpace(reason)
	if data != nil && reason != "" {
		data["cancel_reason"] = reason
	}
	return s.applyEventTransition(ctx, "CancelEvent", data, entityplugin.LifecycleTransition{
		From:        []string{"draft", "scheduled", "published", "active"},
		To:          "cancelled",
		DefaultFrom: "draft",
		FromMessage: "cannot cancel a completed event",
	})
}
