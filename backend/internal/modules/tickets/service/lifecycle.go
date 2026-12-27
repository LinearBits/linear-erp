package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applyTicketCaseTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition, after func(context.Context) error) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "ticket"
	transition.RequiredMessage = "ticket is required"
	if err := entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{Transition: transition}); err != nil {
		observability.RecordSpanError(span, err)
		return err
	}
	return after(ctx)
}

// EscalateTicket bumps priority and moves an open ticket to pending review.
func (s *Service) EscalateTicket(ctx context.Context, data map[string]any) error {
	return s.applyTicketCaseTransition(ctx, "EscalateTicket", data, entityplugin.LifecycleTransition{
		From:            []string{"open", "pending"},
		To:              "pending",
		DefaultFrom:     "open",
		AllowIdempotent: true,
		FromMessage:     "cannot escalate a resolved or closed ticket",
	}, func(ctx context.Context) error {
		priority := strings.ToLower(strings.TrimSpace(conv.AsString(data["priority"])))
		switch priority {
		case "", "low", "normal":
			data["priority"] = "high"
		case "high":
			data["priority"] = "urgent"
		case "urgent", "critical":
			data["priority"] = priority
		default:
			data["priority"] = "high"
		}
		if err := NormalizeTicketUpdate(ctx, data); err != nil {
			return err
		}
		s.applySLAPolicy(ctx, data)
		return s.tellEscalationRole(ctx, data)
	})
}

// ResolveTicket transitions an open or pending ticket to resolved with optional notes.
func (s *Service) ResolveTicket(ctx context.Context, data map[string]any, resolution string) error {
	return s.applyTicketCaseTransition(ctx, "ResolveTicket", data, entityplugin.LifecycleTransition{
		From:           []string{"open", "pending"},
		To:             "resolved",
		TimestampField: "resolved_at",
		DefaultFrom:    "open",
		FromMessage:    "ticket can only be resolved from open or pending status",
	}, func(ctx context.Context) error {
		resolution = strings.TrimSpace(resolution)
		if resolution != "" {
			data["resolution"] = resolution
		}
		return NormalizeTicketUpdate(ctx, data)
	})
}

// CloseTicket transitions a ticket to closed with optional resolution notes.
// Closing an unresolved ticket resolves it now; a resolved ticket keeps the
// time it was resolved and its resolution, with the closing note after it.
func (s *Service) CloseTicket(ctx context.Context, data map[string]any, resolution string) error {
	transition := entityplugin.LifecycleTransition{
		From:        []string{"open", "pending", "resolved"},
		To:          "closed",
		DefaultFrom: "open",
		FromMessage: "ticket cannot be closed from current status",
	}
	if entityplugin.IsBlank(data["resolved_at"]) {
		transition.TimestampField = "resolved_at"
	}
	return s.applyTicketCaseTransition(ctx, "CloseTicket", data, transition, func(ctx context.Context) error {
		addClosingNote(data, resolution)
		return NormalizeTicketUpdate(ctx, data)
	})
}

// addClosingNote keeps the resolution a resolved ticket already has and adds
// the closing note after it; closing an unresolved ticket makes the note its
// resolution.
func addClosingNote(data map[string]any, note string) {
	note = strings.TrimSpace(note)
	if note == "" {
		return
	}
	if prior := strings.TrimSpace(conv.AsString(data["resolution"])); prior != "" && prior != note {
		data["resolution"] = prior + "\n\n" + note
		return
	}
	data["resolution"] = note
}
