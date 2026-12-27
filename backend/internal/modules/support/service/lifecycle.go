package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func (s *Service) applySupportCaseTransition(ctx context.Context, spanName string, data map[string]any, transition entityplugin.LifecycleTransition, after func(context.Context) error) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = "support case"
	transition.RequiredMessage = "support case is required"
	if err := entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{Transition: transition}); err != nil {
		observability.RecordSpanError(span, err)
		return err
	}
	return after(ctx)
}

// EscalateSupportCase bumps priority and moves an open case to pending review.
func (s *Service) EscalateSupportCase(ctx context.Context, data map[string]any) error {
	return s.applySupportCaseTransition(ctx, "EscalateSupportCase", data, entityplugin.LifecycleTransition{
		From:            []string{"open", "pending"},
		To:              "pending",
		DefaultFrom:     "open",
		AllowIdempotent: true,
		FromMessage:     "cannot escalate a resolved or closed case",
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
		if err := NormalizeSupportCaseUpdate(ctx, data); err != nil {
			return err
		}
		s.applySLAPolicy(ctx, data)
		return s.tellEscalationRole(ctx, data)
	})
}

// ResolveSupportCase transitions an open or pending case to resolved with optional notes.
func (s *Service) ResolveSupportCase(ctx context.Context, data map[string]any, resolution string) error {
	return s.applySupportCaseTransition(ctx, "ResolveSupportCase", data, entityplugin.LifecycleTransition{
		From:           []string{"open", "pending"},
		To:             "resolved",
		TimestampField: "resolved_at",
		DefaultFrom:    "open",
		FromMessage:    "support case can only be resolved from open or pending status",
	}, func(ctx context.Context) error {
		resolution = strings.TrimSpace(resolution)
		if resolution != "" {
			data["resolution"] = resolution
		}
		return NormalizeSupportCaseUpdate(ctx, data)
	})
}

// CloseSupportCase transitions a case to closed with optional resolution notes.
// Closing an unresolved case resolves it now; a resolved case keeps the time
// it was resolved and its resolution, with the closing note after it.
func (s *Service) CloseSupportCase(ctx context.Context, data map[string]any, resolution string) error {
	transition := entityplugin.LifecycleTransition{
		From:        []string{"open", "pending", "resolved"},
		To:          "closed",
		DefaultFrom: "open",
		FromMessage: "support case cannot be closed from current status",
	}
	if entityplugin.IsBlank(data["resolved_at"]) {
		transition.TimestampField = "resolved_at"
	}
	return s.applySupportCaseTransition(ctx, "CloseSupportCase", data, transition, func(ctx context.Context) error {
		addClosingNote(data, resolution)
		return NormalizeSupportCaseUpdate(ctx, data)
	})
}

// addClosingNote keeps the resolution a resolved case already has and adds
// the closing note after it; closing an unresolved case makes the note its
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
