package workflowsvc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// testTrigger is the sample event a studio test run starts with
// (wftypes.TestTriggerParam): the trigger step then answers it as it answers
// the real event, webhook call, email or schedule tick.
type testTrigger struct {
	Kind string `json:"kind"`
	// ERP event.
	EventType string         `json:"eventType,omitempty"`
	EntityID  string         `json:"entityId,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
	// Webhook call.
	Method      string            `json:"method,omitempty"`
	Path        string            `json:"path,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Query       map[string]string `json:"query,omitempty"`
	Body        string            `json:"body,omitempty"`
	ContentType string            `json:"contentType,omitempty"`
	// Schedule tick.
	ScheduledAt string `json:"scheduledAt,omitempty"`
	Expression  string `json:"expression,omitempty"`
}

// takeTestTrigger removes the test trigger from run parameters, so it is
// never stored or shown as a parameter, and returns it decoded (nil when the
// parameters carry none).
func takeTestTrigger(params map[string]any) (*testTrigger, map[string]any, error) {
	raw, ok := params[wftypes.TestTriggerParam]
	if !ok {
		return nil, params, nil
	}
	rest := make(map[string]any, len(params)-1)
	for key, value := range params {
		if key != wftypes.TestTriggerParam {
			rest[key] = value
		}
	}
	if raw == nil {
		return nil, rest, nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, rest, apperr.BadRequest("the test trigger must be a JSON object")
	}
	var trigger testTrigger
	if err := json.Unmarshal(encoded, &trigger); err != nil {
		return nil, rest, apperr.BadRequest("the test trigger must be a JSON object: " + err.Error())
	}
	return &trigger, rest, nil
}

// applyTestTrigger puts the sample on the env field the trigger step reads.
// Tenant, company and the acting user come from the caller's scope, never
// from the sample.
func applyTestTrigger(ctx context.Context, env *nodes.Env, trigger *testTrigger) error {
	scope := tenant.FromContext(ctx)
	now := time.Now().UTC()
	switch trigger.Kind {
	case wftypes.TriggerKindERPEvent:
		eventType := strings.TrimSpace(trigger.EventType)
		if eventType == "" {
			return apperr.BadRequest("a test ERP event needs an eventType")
		}
		payload := trigger.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		env.ERPTrigger = &nodes.ERPTriggerData{
			EventType: eventType,
			TenantID:  scope.TenantID,
			CompanyID: scope.CompanyID,
			ActorID:   scope.UserID,
			EntityID:  strings.TrimSpace(trigger.EntityID),
			Payload: triggers.TriggerPayload(events.Event{
				Type: events.Type(eventType), TenantID: scope.TenantID, CompanyID: scope.CompanyID,
				ActorID: scope.UserID, EntityID: strings.TrimSpace(trigger.EntityID), Payload: payload, Timestamp: now,
			}),
			Timestamp:  now.Format(time.RFC3339Nano),
			TenantName: env.TenantName,
		}
		// The event itself is stored sealed, so the run lists read the name here.
		nameRunRecord(env, env.ERPTrigger.Payload)
	case wftypes.TriggerKindHTTP:
		method := strings.ToUpper(strings.TrimSpace(trigger.Method))
		if method == "" {
			method = "POST"
		}
		env.HTTPTrigger = &wfhttp.HTTPTriggerData{
			Method: method, Path: trigger.Path, URL: trigger.Path,
			Headers: trigger.Headers, QueryParams: trigger.Query,
			Body: trigger.Body, ContentType: trigger.ContentType,
		}
	case wftypes.TriggerKindSchedule:
		scheduledAt := strings.TrimSpace(trigger.ScheduledAt)
		if scheduledAt == "" {
			scheduledAt = now.Format(time.RFC3339)
		}
		env.CronTrigger = &nodes.CronTriggerData{
			ScheduledAt: scheduledAt, Expression: trigger.Expression, Timezone: env.Timezone,
		}
	default:
		return apperr.BadRequest("unknown test trigger kind " + `"` + trigger.Kind + `"`)
	}
	return nil
}
