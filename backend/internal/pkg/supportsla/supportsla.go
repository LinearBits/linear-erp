// Package supportsla is when a help-desk ticket or support case is due: its
// first reply and its resolution. The targets are the ones the support screens
// show (web modules/operations/support/lib/sla.ts): those the company's
// support.sla_policy rule stored on the record, else the standard hours of its
// priority.
package supportsla

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

type targets struct{ reply, resolve float64 }

var standardHours = map[string]targets{
	"urgent": {1, 4},
	"high":   {4, 24},
	"normal": {24, 72},
	"low":    {24, 120},
}

// Due is when an open record's two clocks run out. A zero time is unknown (the
// record has no opening time).
type Due struct {
	FirstReply time.Time
	Resolution time.Time
	// EscalationRole is the role the company's rule names for late work.
	EscalationRole string
}

// Of reads a ticket or case row.
func Of(row map[string]any) Due {
	opened := conv.ToTime(row["opened_at"])
	if opened.IsZero() {
		opened = conv.ToTime(row["created_at"])
	}
	hours, ok := standardHours[strings.ToLower(strings.TrimSpace(conv.AsString(row["priority"])))]
	if !ok {
		hours = standardHours["normal"]
	}
	payload, _ := conv.JSONObject(row["raw_payload"])
	policy, _ := conv.JSONObject(payload["sla_policy"])
	if h := conv.ToFloat64(policy["first_response_hours"]); h > 0 {
		hours.reply = h
	}
	if h := conv.ToFloat64(policy["resolution_hours"]); h > 0 {
		hours.resolve = h
	}
	due := Due{
		FirstReply:     conv.ToTime(policy["first_response_due_at"]),
		Resolution:     conv.ToTime(policy["resolution_due_at"]),
		EscalationRole: strings.TrimSpace(conv.AsString(policy["escalation_role"])),
	}
	if opened.IsZero() {
		return Due{EscalationRole: due.EscalationRole}
	}
	after := func(h float64) time.Time { return opened.UTC().Add(time.Duration(h * float64(time.Hour))) }
	if due.FirstReply.IsZero() {
		due.FirstReply = after(hours.reply)
	}
	if due.Resolution.IsZero() {
		due.Resolution = after(hours.resolve)
	}
	return due
}
