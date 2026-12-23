package service

import (
	"context"
	"log/slog"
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

// workflowNotices knows which events a company's own workflows already send a
// notification on. The answer is kept for a minute: a scan publishes many
// events of one kind in a row.
type workflowNotices struct {
	crud plugincaps.CRUDPort
	now  func() time.Time
	mu   sync.Mutex
	held map[string]workflowNoticesOf
}

type workflowNoticesOf struct {
	events map[string]bool
	readAt time.Time
}

func newWorkflowNotices(crud plugincaps.CRUDPort, now func() time.Time) *workflowNotices {
	return &workflowNotices{crud: crud, now: now, held: map[string]workflowNoticesOf{}}
}

// tells reports whether a workflow of ctx's company that is switched on starts
// on event and notifies somebody. When that cannot be read the company is told
// by the ERP: twice is better than not at all.
func (w *workflowNotices) tells(ctx context.Context, event events.Type) bool {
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
		of = workflowNoticesOf{events: map[string]bool{}, readAt: w.now()}
		for _, row := range rows {
			for name := range notifiedEvents(row["data"]) {
				of.events[name] = true
			}
		}
		w.mu.Lock()
		w.held[key] = of
		w.mu.Unlock()
	}
	return of.events[string(event)]
}

// notifiedEvents are the events a workflow's graph starts on, when it has a
// step that sends a notification.
func notifiedEvents(graph any) map[string]bool {
	data, _ := conv.JSONObject(graph)
	nodes, _ := data["nodes"].([]any)
	starts, notifies := map[string]bool{}, false
	for _, raw := range nodes {
		node, _ := raw.(map[string]any)
		switch conv.AsString(node["type"]) {
		case "receive-erp-event":
			inputs, _ := node["inputs"].([]any)
			for _, rawInput := range inputs {
				if input, _ := rawInput.(map[string]any); conv.AsString(input["name"]) == "eventName" {
					starts[strings.TrimSpace(conv.AsString(input["value"]))] = true
				}
			}
		case "erp-send-notification":
			notifies = true
		}
	}
	if !notifies {
		return nil
	}
	return starts
}
