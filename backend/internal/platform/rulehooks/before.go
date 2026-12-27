package rulehooks

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// done is what an action has made of its record when it is over, by the verb
// its name starts with.
var done = map[string]string{
	"acknowledge": "acknowledged", "activate": "activated", "allocate": "allocated", "approve": "approved",
	"assign": "assigned", "award": "awarded", "bill": "billed", "cancel": "cancelled", "close": "closed",
	"complete": "completed", "confirm": "confirmed", "convert": "converted", "create": "created", "decide": "decided",
	"delete": "deleted", "dispatch": "dispatched", "email": "emailed", "escalate": "escalated", "expire": "expired",
	"invoice": "invoiced", "issue": "issued", "launch": "launched", "lock": "locked", "order": "ordered",
	"pause": "paused", "pay": "paid", "post": "posted", "prepare": "prepared", "process": "processed",
	"publish": "published", "receive": "received", "redeem": "redeemed", "register": "registered",
	"reimburse": "reimbursed", "reject": "rejected", "release": "released", "remit": "remitted", "renew": "renewed",
	"reopen": "reopened", "reschedule": "rescheduled", "resolve": "resolved", "resume": "resumed",
	"reverse": "reversed", "revoke": "revoked", "schedule": "scheduled", "sell": "sold", "settle": "settled",
	"ship": "shipped", "start": "started", "stop": "stopped", "submit": "submitted", "suspend": "suspended",
	"terminate": "terminated", "train": "trained", "update": "updated", "verify": "verified", "void": "voided",
	"withdraw": "withdrawn",
}

// before says in words when the rule on an action is asked. A name made of a
// verb and a record type is turned round: "Before a purchase order is
// approved". Any other is quoted, because nothing says how its words belong
// together.
func before(function string) string {
	verb, record, _ := strings.Cut(strings.Join(recordfields.Words(function), " "), " ")
	if participle := done[strings.ToLower(verb)]; participle != "" && record != "" {
		if _, known := entityregistry.Get(strings.ReplaceAll(record, " ", "")); known {
			return "Before " + recordfields.Noun(record) + " is " + participle
		}
	}
	return "Before “" + recordfields.Phrase(function) + "”"
}
