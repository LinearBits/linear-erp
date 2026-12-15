// Package scheduled provides the "receive-scheduled-trigger" node: a trigger
// that surfaces when the run started, the cron tick it was started for and the
// schedule that produced it.
package scheduled

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type ReceiveScheduledTriggerNode struct{}

// manualExpression is reported when the node runs without a schedule (the
// studio's manual trigger uses this node too).
const manualExpression = "manual-execution"

var receiveScheduledTriggerType = nodes.NodeType{
	ID: "receive-scheduled-trigger", Name: "Receive Scheduled Trigger", Type: "receive-scheduled-trigger", Category: nodes.CategoryTrigger,
	Description: "Starts the workflow on a cron schedule; surfaces the run time, the scheduled tick and the schedule.", Icon: "clock",
	Tags: []string{"Parameter", "Scheduled"},
	Inputs: []nodes.Parameter{
		{Name: "scheduleExpression", Type: "string",
			Description: "Cron expression: minute hour day-of-month month day-of-week (e.g. '0 9 * * MON-FRI'), or @hourly, @daily, @weekly, @monthly, @yearly. Empty: the workflow is only started by hand.",
			Hidden:      true, Value: "0 0 * * *"},
		{Name: "timezone", Type: "string",
			Description: "IANA timezone the schedule is evaluated in (e.g. 'Asia/Riyadh'). Defaults to the company timezone, then UTC.",
			Hidden:      true},
	},
	Outputs: []nodes.Parameter{
		{Name: "timestamp", Type: "date", Description: "Actual execution timestamp (ISO-8601, UTC)"},
		{Name: "scheduledAt", Type: "date", Description: "The scheduled tick this run was started for (ISO-8601, in the schedule's timezone)"},
		{Name: "timezone", Type: "string", Description: "IANA timezone the schedule is evaluated in"},
		{Name: "scheduleExpression", Type: "string", Description: "The schedule expression", Hidden: true},
	},
}

func (ReceiveScheduledTriggerNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	expr, _ := nc.Inputs["scheduleExpression"].(string)
	if expr == "" {
		expr = manualExpression
	}
	now := time.Now()
	zone, _ := nc.Inputs["timezone"].(string)
	scheduledAt := ""
	if env, ok := nc.Env.(nodes.Env); ok {
		switch {
		case env.CronTrigger != nil:
			scheduledAt, zone = env.CronTrigger.ScheduledAt, env.CronTrigger.Timezone
		case strings.TrimSpace(zone) == "":
			// The schedule's zone defaults to the company's.
			zone = env.Timezone
		}
	}
	loc := time.UTC
	if zone = strings.TrimSpace(zone); zone != "" {
		if named, err := time.LoadLocation(zone); err == nil {
			loc = named
		}
	}
	if scheduledAt == "" {
		// Not started by the scheduler (manual or test run): the run itself is the tick.
		scheduledAt = now.In(loc).Format(time.RFC3339)
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"timestamp":          now.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
		"scheduledAt":        scheduledAt,
		"timezone":           loc.String(),
		"scheduleExpression": expr,
	}}, nil
}

func init() {
	nodes.Register[ReceiveScheduledTriggerNode](receiveScheduledTriggerType)
}
