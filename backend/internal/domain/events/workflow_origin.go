package events

import (
	"context"
	"strings"
)

// WorkflowOriginPayloadKey marks domain events caused by an event-triggered
// workflow run, so the workflow event listener can stop self-sustaining
// trigger loops (a workflow on X.created that creates an X).
const WorkflowOriginPayloadKey = "_workflow_origin"

// WorkflowOrigin identifies the workflow run whose writes caused an event and
// how many event-triggered hops deep that run was.
type WorkflowOrigin struct {
	WorkflowID string
	Depth      int
}

type workflowOriginCtxKey struct{}

// WithWorkflowOrigin tags ctx so events published by writes made under it
// carry the origin in their payload.
func WithWorkflowOrigin(ctx context.Context, o WorkflowOrigin) context.Context {
	return context.WithValue(ctx, workflowOriginCtxKey{}, o)
}

// WorkflowOriginFromContext returns the origin set by WithWorkflowOrigin.
func WorkflowOriginFromContext(ctx context.Context) (WorkflowOrigin, bool) {
	o, ok := ctx.Value(workflowOriginCtxKey{}).(WorkflowOrigin)
	return o, ok && o.Depth > 0
}

// StampWorkflowOrigin copies the ctx origin (if any) into an event payload.
func StampWorkflowOrigin(ctx context.Context, payload map[string]any) {
	if payload == nil {
		return
	}
	if o, ok := WorkflowOriginFromContext(ctx); ok {
		payload[WorkflowOriginPayloadKey] = map[string]any{"workflow_id": o.WorkflowID, "depth": o.Depth}
	}
}

// WorkflowOriginFromPayload reads the origin stamped by StampWorkflowOrigin,
// including after a JSON round-trip through the outbox.
func WorkflowOriginFromPayload(payload map[string]any) (WorkflowOrigin, bool) {
	raw, ok := payload[WorkflowOriginPayloadKey].(map[string]any)
	if !ok {
		return WorkflowOrigin{}, false
	}
	o := WorkflowOrigin{}
	o.WorkflowID, _ = raw["workflow_id"].(string)
	o.WorkflowID = strings.TrimSpace(o.WorkflowID)
	switch d := raw["depth"].(type) {
	case int:
		o.Depth = d
	case float64:
		o.Depth = int(d)
	}
	return o, o.Depth > 0
}
