package service

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const (
	// dunningField is where a subscription's raw_payload keeps its
	// dunningRecord.
	dunningField = "dunning"

	// askAgainAfterDays is how long a customer who was asked to pay is left
	// alone while the rule goes on answering the same.
	askAgainAfterDays = 7
)

// dunningRecord is what the company's own dunning rule last made of a
// subscription with unpaid invoices. The rule is asked every day, and the
// customer is written to only about something new.
type dunningRecord struct {
	// DueSince is the day the oldest unpaid invoice fell due.
	DueSince string `json:"due_since"`
	Action   string `json:"action,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Status is what the answer made of the subscription.
	Status string `json:"status,omitempty"`
	// ResumeWhenPaid starts a paused subscription again once nothing is unpaid.
	ResumeWhenPaid bool `json:"resume_when_paid,omitempty"`
	// RetriesMade is how often the customer was asked to pay again, AskedOn the
	// last day they were.
	RetriesMade int    `json:"retries_made,omitempty"`
	AskedOn     string `json:"asked_on,omitempty"`
	// Problem says why the customer could not be written to.
	Problem string `json:"problem,omitempty"`
}

func dunningRecordOf(rawPayload any) dunningRecord {
	var out dunningRecord
	payload, _ := conv.JSONObject(rawPayload)
	if kept, err := json.Marshal(payload[dunningField]); err == nil {
		_ = json.Unmarshal(kept, &out)
	}
	return out
}

// about is the record of the debt that fell due on due: an older one that was
// paid meanwhile does not count, but a pause goes on until all is paid.
func (r dunningRecord) about(due time.Time) dunningRecord {
	day := due.Format(time.DateOnly)
	if r.DueSince == day {
		return r
	}
	out := dunningRecord{DueSince: day}
	if r.Status == subscriptionStatusPaused {
		out.Status, out.Reason, out.ResumeWhenPaid = r.Status, r.Reason, r.ResumeWhenPaid
	}
	return out
}

// retriesBefore is how often the customer was asked to pay again before today. A
// letter counts once its week is over, so the rule answers the same as long as
// it is waited for, however often it is asked.
func (r dunningRecord) retriesBefore(today time.Time) int {
	if r.RetriesMade > 0 && !r.askedLongAgo(today) {
		return r.RetriesMade - 1
	}
	return r.RetriesMade
}

// next is the record once the rule answered again and the subscription has
// status, and whether the customer is written to: to pay again when that is a
// new answer and every week that it stays the answer, and about anything new
// the rule wants them to know.
func (r dunningRecord) next(answer dunningPolicyResult, status string, today time.Time) (out dunningRecord, write bool) {
	out = dunningRecord{DueSince: r.DueSince, RetriesMade: r.RetriesMade, AskedOn: r.AskedOn}
	paused := status == subscriptionStatusPaused
	if !answer.usedLogic {
		if paused && r.Status == status {
			return r, false
		}
		return out, false
	}
	out.Action, out.Reason, out.Status = answer.action, answer.reason, status
	// Only another pause says anew how it ends.
	out.ResumeWhenPaid = paused && (answer.resumeWhenPaid || (r.ResumeWhenPaid && answer.action != dunningSuspend))
	fresh := out.Action != r.Action || out.Reason != r.Reason
	if answer.action == dunningRetry && (fresh || r.askedLongAgo(today)) {
		write = true
		out.RetriesMade++
		out.AskedOn = today.Format(time.DateOnly)
	}
	if answer.notifyCustomer && (fresh || out.Status != r.Status) {
		write = true
	}
	if !write {
		out.Problem = r.Problem
	}
	return out, write
}

func (r dunningRecord) askedLongAgo(today time.Time) bool {
	asked, err := time.Parse(time.DateOnly, r.AskedOn)
	return err != nil || !today.Before(asked.AddDate(0, 0, askAgainAfterDays))
}

// dunningPatch is what changes of a subscription's raw_payload: the record (nil
// removes a stored one) and the rule's decision. It is nil when both are stored
// as they are.
func dunningPatch(rawPayload any, record *dunningRecord, decisions []logicinvoke.Decision) map[string]any {
	stored := dunningRecordOf(rawPayload)
	if record != nil && record.Action == "" && record.Status == "" && record.RetriesMade == 0 {
		record = nil
	}
	patch := map[string]any{}
	switch {
	case record != nil && *record != stored:
		patch[dunningField] = record
	case record == nil && stored != dunningRecord{}:
		patch[dunningField] = nil
	}
	before := logicinvoke.DecisionsFromPayload(rawPayload)
	if merged := logicinvoke.MergeDecisions(before, decisions...); !slices.Equal(merged, before) {
		patch[logicinvoke.DecisionsField] = merged
	}
	if len(patch) == 0 {
		return nil
	}
	return patch
}
