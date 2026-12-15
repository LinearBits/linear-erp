package scheduled

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func TestScheduledTrigger(t *testing.T) {
	res, err := ReceiveScheduledTriggerNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: map[string]any{"scheduleExpression": "0 9 * * *"},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("error: %v / %s", err, res.Error)
	}
	ts, _ := res.Outputs["timestamp"].(string)
	if !strings.Contains(ts, "T") {
		t.Fatalf("timestamp not ISO: %q", ts)
	}
	if res.Outputs["scheduleExpression"] != "0 9 * * *" {
		t.Fatalf("expr = %v", res.Outputs["scheduleExpression"])
	}
}

func TestScheduledTriggerDefaultExpr(t *testing.T) {
	res, _ := ReceiveScheduledTriggerNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
	})
	if expr := res.Outputs["scheduleExpression"].(string); expr != "manual-execution" {
		t.Fatalf("default expr = %q, want manual-execution", expr)
	}
}

func TestRegistered(t *testing.T) {
	if _, ok := nodes.Default.Create("receive-scheduled-trigger"); !ok {
		t.Fatal("receive-scheduled-trigger not registered")
	}
}

// A scheduled run reports the tick it was started for, in the schedule's
// timezone, rather than only "now" in UTC.
func TestScheduledTriggerReportsTheCronTick(t *testing.T) {
	res, err := ReceiveScheduledTriggerNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: map[string]any{"scheduleExpression": "0 9 * * *", "timezone": "Africa/Cairo"},
		Env: nodes.Env{CronTrigger: &nodes.CronTriggerData{
			ScheduledAt: "2026-10-05T09:00:00+03:00", Expression: "0 9 * * *", Timezone: "Asia/Riyadh",
		}},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("error: %v / %s", err, res.Error)
	}
	if got := res.Outputs["scheduledAt"]; got != "2026-10-05T09:00:00+03:00" {
		t.Fatalf("scheduledAt = %v, want the tick the scheduler fired", got)
	}
	if got := res.Outputs["timezone"]; got != "Asia/Riyadh" {
		t.Fatalf("timezone = %v, want the zone the scheduler evaluated the tick in", got)
	}
	ts, _ := res.Outputs["timestamp"].(string)
	if !strings.HasSuffix(ts, "Z") {
		t.Fatalf("timestamp = %q, want the actual run time in UTC", ts)
	}
}

// Outside the scheduler (manual or test run) the run itself is the tick,
// reported in the node's timezone.
func TestScheduledTriggerManualRunUsesTheNodeTimezone(t *testing.T) {
	tests := []struct {
		name     string
		zone     any
		wantZone string
	}{
		{"node timezone", "Asia/Riyadh", "Asia/Riyadh"},
		{"no timezone", nil, "UTC"},
		{"unknown timezone", "Not/AZone", "UTC"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inputs := map[string]any{"scheduleExpression": "0 9 * * *"}
			if tc.zone != nil {
				inputs["timezone"] = tc.zone
			}
			res, err := ReceiveScheduledTriggerNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Inputs: inputs, Env: nodes.Env{}})
			if err != nil || res.Error != "" {
				t.Fatalf("error: %v / %s", err, res.Error)
			}
			if got := res.Outputs["timezone"]; got != tc.wantZone {
				t.Fatalf("timezone = %v, want %s", got, tc.wantZone)
			}
			at, _ := res.Outputs["scheduledAt"].(string)
			parsed, err := time.Parse(time.RFC3339, at)
			if err != nil {
				t.Fatalf("scheduledAt %q is not RFC 3339: %v", at, err)
			}
			if time.Since(parsed) > time.Minute {
				t.Fatalf("scheduledAt = %v, want about now", parsed)
			}
		})
	}
}
