package triggers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// handleEvent persists matching workflow runs before the outbox acknowledges
// delivery. Failed submissions return an error so the outbox retries; the
// execution deduplication key prevents duplicate runs on redelivery.
func (el *EventListener) handleEvent(ctx context.Context, event events.Event) error {
	if event.TenantID == "" {
		return nil
	}

	// A missing gate is a configuration failure: retain the outbox delivery so
	// it can run after the gate is repaired.
	if el.pluginEnabled == nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.event_listener.plugin_enabled_unconfigured",
			slog.String("event_type", string(event.Type)),
			slog.String("tenant_id", event.TenantID),
			slog.String(logging.FieldFailureLocation, "workflow.EventListener.handleEvent"),
			slog.String(logging.FieldFailureReason, "plugin_enabled_callback_nil"),
		)
		return errPluginGateUnconfigured
	}
	if enabled, err := el.pluginEnabled(ctx, event.TenantID, "workflow"); err != nil || !enabled {
		return err
	}

	scopedCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID:  event.TenantID,
		CompanyID: event.CompanyID,
	})

	origin, hasOrigin := events.WorkflowOriginFromPayload(event.Payload)
	if !hasOrigin {
		origin = events.WorkflowOrigin{}
	}

	triggers, err := el.matchingTriggers(scopedCtx, event)
	if err != nil {
		return err
	}
	// The event came from this workflow's own writes.
	triggers = slices.DeleteFunc(triggers, func(t EventTrigger) bool {
		return origin.WorkflowID != "" && origin.WorkflowID == t.WorkflowID
	})
	if len(triggers) == 0 {
		return nil
	}
	// An event at the end of a chain of event-triggered runs starts nothing
	// more (the loop guard), but each workflow it would have started gets a
	// skipped run saying so: a silent drop looks like a trigger that never
	// fired.
	tooDeep := origin.Depth >= maxWorkflowEventDepth
	if tooDeep {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.event_listener.trigger_depth_exceeded",
			slog.String("event_type", string(event.Type)),
			slog.String("origin_workflow_id", origin.WorkflowID),
			slog.Int("depth", origin.Depth),
			slog.String(logging.FieldFailureLocation, "workflow.EventListener.handleEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
	}

	triggerData := nodes.ERPTriggerData{
		EventType: string(event.Type),
		TenantID:  event.TenantID,
		CompanyID: event.CompanyID,
		ActorID:   event.ActorID,
		EntityID:  event.EntityID,
		Payload:   TriggerPayload(event),
		Timestamp: event.Timestamp.UTC().Format(time.RFC3339Nano),
	}
	// Names are a convenience for templates: a failed lookup leaves them
	// blank rather than holding the run back.
	if names, err := el.svc.TriggerNames(scopedCtx, event.ActorID); err == nil {
		triggerData.ActorEmail, triggerData.ActorName, triggerData.TenantName = names.ActorEmail, names.ActorName, names.TenantName
	} else {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.event_listener.trigger_names_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.EventListener.handleEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
	}

	for _, t := range triggers {
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-el.stop:
			return errListenerStopped
		default:
		}
		td := triggerData
		td.EntityType = t.EntityType
		runCtx := scopedCtx
		if event.CompanyID == "" && t.CompanyID != "" {
			// A tenant-wide event runs each company's workflow in that company.
			td.CompanyID = t.CompanyID
			runCtx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: t.CompanyID})
		}
		if tooDeep {
			if err := el.svc.RecordSkippedERPTrigger(runCtx, t.WorkflowID, td,
				triggerIdempotencyKey(t.WorkflowID, &td), depthExceededReason(origin)); err != nil {
				return err
			}
			continue
		}
		if err := el.svc.QueueERPTrigger(runCtx, t.WorkflowID, td,
			events.WorkflowOrigin{WorkflowID: t.WorkflowID, Depth: origin.Depth + 1},
			triggerIdempotencyKey(t.WorkflowID, &td)); err != nil {
			return err
		}
	}
	return nil
}

var errPluginGateUnconfigured = errors.New("workflow event listener plugin gate is not configured")

// depthExceededReason is the error of the skipped run an event too deep in a
// chain of workflow runs leaves on each workflow it would have started.
func depthExceededReason(origin events.WorkflowOrigin) string {
	return fmt.Sprintf("Skipped to stop a loop: the event that would have started this run was itself caused by a chain of %d workflow runs, the most the engine follows. Check whether these workflows trigger each other.", origin.Depth)
}

// errListenerStopped fails a delivery that arrives during shutdown so the
// outbox redelivers it after restart.
var errListenerStopped = errors.New("workflow event listener stopped")

// Stop unsubscribes the wildcard handler and cancels cache refreshes.
func (el *EventListener) Stop() {
	if el.subscription != nil {
		el.subscription.Unsubscribe()
	}
	// Close stop channel once; ignore if already closed.
	select {
	case <-el.stop:
	default:
		close(el.stop)
	}
	if el.runCancel != nil {
		el.runCancel()
	}
}

// Payload keys every ERP trigger carries, whatever the emitting module put in
// the event: workflows can address the record and the user behind an event
// without knowing which module published it.
const (
	PayloadEntityID   = "entity_id"
	PayloadEntityType = "entity_type"
	PayloadActorID    = "actor_id"
	// PayloadName is the record's display name, so `{{entity.name}}` (what the
	// designer suggests) names a customer or an employee too: the emitter's own
	// name, else the first of payloadNameSources it set.
	PayloadName = "name"
)

// payloadNameSources are the fields records name themselves by when they have no `name`.
var payloadNameSources = []string{"full_name", "display_name", "title"}

// TriggerPayload returns the payload a workflow receives for an event: the
// emitter's payload without its secrets (redact.EventPayload) plus
// PayloadEntityID, PayloadEntityType and PayloadActorID, and PayloadName when
// the record has a name under another field. Values the emitter set are kept;
// the event is not modified.
func TriggerPayload(event events.Event) map[string]any {
	payload := redact.EventPayload(event.Payload)
	if payload == nil {
		payload = make(map[string]any, 3)
	}
	defaults := map[string]string{
		PayloadEntityID:   event.EntityID,
		PayloadEntityType: "",
		PayloadActorID:    event.ActorID,
	}
	for key, value := range defaults {
		if _, set := payload[key]; !set {
			payload[key] = value
		}
	}
	if _, set := payload[PayloadName]; !set {
		for _, key := range payloadNameSources {
			if name, ok := payload[key].(string); ok && strings.TrimSpace(name) != "" {
				payload[PayloadName] = name
				break
			}
		}
	}
	return payload
}

// TriggerScope builds a tenant.Scope for an ERP-triggered workflow run. It prefers the
// trigger's own tenant/company (the scope the workflow was looked up under, and always
// populated) and falls back to the workflow's fields for callers without trigger data.
// wf.TenantID/wf.CompanyID are not populated by WorkflowStore.ListWorkflows (see
// workflowSelectCols), so the trigger's scope is the reliable one.
//
// The scope carries no user: the run is the workflow's, not the actor's. The
// user who caused the event is data (ERPTriggerData.ActorID); making them the
// scope user would apply their private-workflow visibility to the lookup and
// hide the workflow from its own trigger.
func TriggerScope(wf wftypes.Workflow, trigger *nodes.ERPTriggerData) tenant.Scope {
	s := tenant.Scope{TenantID: wf.TenantID, CompanyID: wf.CompanyID}
	if trigger != nil {
		if trigger.TenantID != "" {
			s.TenantID = trigger.TenantID
		}
		if trigger.CompanyID != "" {
			s.CompanyID = trigger.CompanyID
		}
	}
	return s
}

func triggerIdempotencyKey(workflowID string, trigger *nodes.ERPTriggerData) string {
	if trigger == nil {
		return ""
	}
	return fmt.Sprintf("%s:%s:%s:%s", trigger.EventType, trigger.EntityID, workflowID, trigger.Timestamp)
}
