package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A company's workflow takes the place of the ERP's own notice when it is sure
// to notify somebody about that very event. One that notifies only under a
// condition used to silence the notice for every other record as well.
func TestAWorkflowReplacesANoticeOnlyWhenItAlwaysSendsOne(t *testing.T) {
	step := func(id, kind string) map[string]any { return map[string]any{"id": id, "type": kind} }
	then := func(source, output, target string) map[string]any {
		return map[string]any{"source": source, "sourceOutput": output, "target": target}
	}
	notify := step("notify", "erp-send-notification")
	late := events.Event{Type: events.EntityStatusChanged, Payload: events.MarkRecordChange(
		map[string]any{"entity_type": "Ticket"}, events.RecordUpdated, "open", "escalated")}

	for name, tc := range map[string]struct {
		event, entityType, toStatus string
		steps, edges                []any
		off                         bool
		want                        bool
	}{
		"straight after the event":      {steps: []any{notify}, edges: []any{then("start", "triggered", "notify")}, want: true},
		"connected to nothing":          {steps: []any{notify}, want: true},
		"after a step that always runs": {steps: []any{step("task", "erp-create-task"), notify}, edges: []any{then("start", "", "task"), then("task", "", "notify")}, want: true},
		"only when a condition holds":   {steps: []any{step("if", "logic-condition"), notify}, edges: []any{then("start", "", "if"), then("if", "true", "notify")}},
		"behind a step behind a condition": {
			steps: []any{step("if", "logic-condition"), step("task", "erp-create-task"), notify},
			edges: []any{then("start", "", "if"), then("if", "true", "task"), then("task", "", "notify")},
		},
		"once for everybody and once on a condition": {
			steps: []any{step("if", "logic-condition"), step("more", "erp-send-notification"), notify},
			edges: []any{then("start", "", "if"), then("if", "true", "more"), then("start", "", "notify")},
			want:  true,
		},
		"only from a loop": {
			steps: []any{step("a", "erp-create-task"), step("b", "erp-create-task"), notify},
			edges: []any{then("a", "", "b"), then("b", "", "a"), then("b", "", "notify")},
		},
		"no notification at all":      {steps: []any{step("task", "erp-create-task")}, edges: []any{then("start", "", "task")}},
		"switched off":                {steps: []any{notify}, edges: []any{then("start", "", "notify")}, off: true},
		"on another event":            {event: "stock.low", steps: []any{notify}},
		"for this type of record":     {entityType: "ticket", steps: []any{notify}, want: true},
		"for another type of record":  {entityType: "ProjectTask", steps: []any{notify}},
		"when it gets this status":    {toStatus: "Escalated", steps: []any{notify}, want: true},
		"when it gets another status": {toStatus: "closed", steps: []any{notify}},
	} {
		t.Run(name, func(t *testing.T) {
			event := tc.event
			if event == "" {
				event = string(events.EntityStatusChanged)
			}
			input := func(name, value string) map[string]any { return map[string]any{"name": name, "value": value} }
			start := step("start", "receive-erp-event")
			start["inputs"] = []any{input("eventName", event), input("entityType", tc.entityType), input("toStatus", tc.toStatus)}
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Workflow", map[string]any{
				"id": "w1", "tenant_id": "t1", "company_id": "c1", "enabled": !tc.off,
				"data": map[string]any{"nodes": append([]any{start}, tc.steps...), "edges": tc.edges},
			})
			notices := newWorkflowNotices(crud.NewCRUDPort(repo), time.Now)
			if got := notices.tells(systemScope(), late); got != tc.want {
				t.Fatalf("the workflow takes the notice's place = %v, want %v", got, tc.want)
			}
		})
	}
}
