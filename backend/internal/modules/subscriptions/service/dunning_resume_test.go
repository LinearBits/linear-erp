package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// ownDunningRule answers the dunning rule as one the company published itself.
type ownDunningRule struct {
	answer map[string]any
	asked  []map[string]any
}

func (r *ownDunningRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	r.asked = append(r.asked, input)
	return &runner.Result{Output: r.answer, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*ownDunningRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*ownDunningRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (*ownDunningRule) Own(_ context.Context, key string) (bool, error) {
	return key == subscriptionsDunningPolicyLogicKey, nil
}

// unpaidSince is finance with one unpaid invoice of the subscription, due on a
// day, or none at all.
type unpaidSince struct {
	plugincaps.FinanceDocumentsPort
	due   *time.Time
	asked int
}

func (u *unpaidSince) SubscriptionOverdueSummary(_ context.Context, _, _, _ string, cutoff time.Time, _ string) (plugincaps.SubscriptionOverdueSummary, error) {
	u.asked++
	if u.due == nil || !u.due.Before(cutoff) {
		return plugincaps.SubscriptionOverdueSummary{}, nil
	}
	return plugincaps.SubscriptionOverdueSummary{HasOverdue: true, OverdueCount: 1, OldestDueDate: u.due}, nil
}

func TestResumeAsksTheCompanysOwnDunningRule(t *testing.T) {
	due := day("2026-12-01")
	paused := func() map[string]any {
		return map[string]any{
			"id": "sub-1", "customer_id": "c", "billing_cycle": "monthly", "amount": 49.0, "status": "paused",
			"raw_payload": map[string]any{"note": "kept", dunningField: map[string]any{
				"due_since": "2026-12-01", "action": "suspend", "reason": "Unpaid for two weeks", "status": "paused", "retries_made": 2,
			}},
		}
	}
	setup := func(t *testing.T, due *time.Time) (*Service, *unpaidSince) {
		t.Helper()
		deps := depstest.Complete(pluginkit.ServiceDeps{
			Clock: fixedClock{time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)}, Registry: pluginkit.NewServiceRegistry(),
		})
		finance := &unpaidSince{due: due}
		deps.Registry.Register(plugincaps.CapFinanceDocuments, finance)
		return New(deps), finance
	}
	own := func(t *testing.T, answer map[string]any) *ownDunningRule {
		t.Helper()
		rule := &ownDunningRule{answer: answer}
		runner.Register(rule)
		t.Cleanup(func() { runner.Register(nil) })
		return rule
	}
	ctx := context.Background()

	t.Run("without a rule of its own nobody looks at the invoices", func(t *testing.T) {
		svc, finance := setup(t, &due)
		data := paused()
		if err := svc.ResumeSubscription(ctx, data); err != nil || data["status"] != "active" || finance.asked != 0 {
			t.Fatalf("resumed as %v, %v; finance was asked %d times", data["status"], err, finance.asked)
		}
	})
	t.Run("a rule that pauses it keeps it paused", func(t *testing.T) {
		svc, _ := setup(t, &due)
		rule := own(t, map[string]any{"action": "suspend", "reason": "Unpaid for two weeks."})
		err := svc.ResumeSubscription(ctx, paused())
		var refusal *apperr.AppError
		if !errors.As(err, &refusal) || !strings.Contains(refusal.Message, "while invoices are unpaid: Unpaid for two weeks. Record the payment, then resume it.") {
			t.Fatalf("resumed: %v", err)
		}
		if details, _ := refusal.Details.(map[string]any); details["rule"] != subscriptionsDunningPolicyLogicKey {
			t.Errorf("the refusal leads to %v", refusal.Details)
		}
		if len(rule.asked) != 1 || rule.asked[0]["days_overdue"] != 19.0 || rule.asked[0]["failed_attempts"] != 1.0 ||
			rule.asked[0]["retries_made"] != 2.0 || rule.asked[0]["plan_amount"] != 49.0 || rule.asked[0]["billing_cycle"] != "monthly" {
			t.Fatalf("the rule was asked %v", rule.asked)
		}
	})
	t.Run("a rule that lets it go on starts it, and still counts the retries", func(t *testing.T) {
		svc, _ := setup(t, &due)
		own(t, map[string]any{"action": "grace"})
		data := paused()
		if err := svc.ResumeSubscription(ctx, data); err != nil || data["status"] != "active" {
			t.Fatalf("resumed as %v, %v", data["status"], err)
		}
		if record := dunningRecordOf(data["raw_payload"]); record.Status != "active" || record.RetriesMade != 2 {
			t.Fatalf("the record is %+v, want an active subscription with two retries", record)
		}
	})
	t.Run("once everything is paid the rule is not asked", func(t *testing.T) {
		svc, _ := setup(t, nil)
		rule := own(t, map[string]any{"action": "suspend"})
		data := paused()
		if err := svc.ResumeSubscription(ctx, data); err != nil || data["status"] != "active" || len(rule.asked) != 0 {
			t.Fatalf("resumed as %v, %v; asked %v", data["status"], err, rule.asked)
		}
		payload, _ := data["raw_payload"].(map[string]any)
		if payload["note"] != "kept" || dunningRecordOf(payload) != (dunningRecord{}) {
			t.Fatalf("the payload is %v, want the old answer gone", payload)
		}
	})
}
