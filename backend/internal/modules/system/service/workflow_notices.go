package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const workflowNoticesTTL = time.Minute

// workflowNotices knows on which events a company's own workflows always send a
// notification. The answer is kept for a minute: a scan publishes many events
// of one kind in a row.
type workflowNotices struct {
	crud plugincaps.CRUDPort
	now  func() time.Time
	mu   sync.Mutex
	held map[string]workflowNoticesOf
}

type workflowNoticesOf struct {
	triggers []noticeTrigger
	readAt   time.Time
}

// noticeTrigger is what a workflow that sends a notification starts on: the
// event, and the record type and new status it asks for (empty: any).
type noticeTrigger struct{ event, entityType, toStatus string }

// accepts reports whether e starts the workflow, as its trigger reads the event.
func (t noticeTrigger) accepts(e events.Event) bool {
	_, status := events.RecordChangeOf(e)
	return t.event == string(e.Type) &&
		(t.entityType == "" || strings.EqualFold(strings.TrimSpace(conv.AsString(e.Payload["entity_type"])), t.entityType)) &&
		(t.toStatus == "" || strings.EqualFold(status, t.toStatus))
}

func newWorkflowNotices(crud plugincaps.CRUDPort, now func() time.Time) *workflowNotices {
	return &workflowNotices{crud: crud, now: now, held: map[string]workflowNoticesOf{}}
}

// tells reports whether a workflow of ctx's company that is switched on starts
// on event and is sure to notify somebody. When it notifies only under a
// condition, or that cannot be read, the company is told by the ERP: twice is
// better than not at all.
func (w *workflowNotices) tells(ctx context.Context, event events.Event) bool {
	scope := tenant.FromContext(ctx)
	key := scope.TenantID + "|" + scope.CompanyID
	w.mu.Lock()
	of, ok := w.held[key]
	w.mu.Unlock()
	if !ok || w.now().Sub(of.readAt) >= workflowNoticesTTL {
		rows, _, err := w.crud.List(ctx, "Workflow", pagination.SkipTotal(map[string]any{
			"enabled": true, "__fields": []string{"id", "data"},
		}), 500, 0)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "notification.read_workflows_failed", logging.ErrorAttr(err))
			return false
		}
		of = workflowNoticesOf{readAt: w.now()}
		for _, row := range rows {
			of.triggers = append(of.triggers, noticeTriggers(row["data"])...)
		}
		w.mu.Lock()
		w.held[key] = of
		w.mu.Unlock()
	}
	return slices.ContainsFunc(of.triggers, func(t noticeTrigger) bool { return t.accepts(event) })
}

// noticeTriggers are the triggers of a workflow's graph, when every run sends a
// notification: one whose step stands behind a condition, an approval or
// another named outcome of a step is not sent for every record.
func noticeTriggers(graph any) []noticeTrigger {
	data, _ := conv.JSONObject(graph)
	nodes, _ := data["nodes"].([]any)
	edges, _ := data["edges"].([]any)
	var triggers []noticeTrigger
	var notices []string
	starts := map[string]bool{}
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		id := conv.AsString(node["id"])
		switch conv.AsString(node["type"]) {
		case "receive-erp-event":
			starts[id] = true
			triggers = append(triggers, noticeTrigger{
				event: stepInput(node, "eventName"), entityType: stepInput(node, "entityType"), toStatus: stepInput(node, "toStatus"),
			})
		case "erp-send-notification":
			notices = append(notices, id)
		}
	}
	inbound := map[string][]map[string]any{}
	for _, raw := range edges {
		edge, _ := raw.(map[string]any)
		target := conv.AsString(edge["target"])
		inbound[target] = append(inbound[target], edge)
	}
	seen := map[string]bool{}
	var alwaysRuns func(id string) bool
	alwaysRuns = func(id string) bool {
		if starts[id] || len(inbound[id]) == 0 {
			return true
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		return slices.ContainsFunc(inbound[id], func(edge map[string]any) bool {
			source := conv.AsString(edge["source"])
			return (starts[source] || conv.AsString(edge["sourceOutput"]) == "") && alwaysRuns(source)
		})
	}
	if !slices.ContainsFunc(notices, alwaysRuns) {
		return nil
	}
	return triggers
}

func stepInput(node map[string]any, name string) string {
	inputs, _ := node["inputs"].([]any)
	for _, raw := range inputs {
		if input, _ := raw.(map[string]any); conv.AsString(input["name"]) == name {
			return strings.TrimSpace(conv.AsString(input["value"]))
		}
	}
	return ""
}
