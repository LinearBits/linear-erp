package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now(context.Context) time.Time { return c.t }

func TestLifecycleBillingDates(t *testing.T) {
	svc := New(depstest.Complete(pluginkit.ServiceDeps{Clock: fixedClock{time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)}}))
	today := day("2026-09-25")
	ctx := context.Background()
	sub := func(status string, next any) map[string]any {
		return map[string]any{"customer_id": "c", "billing_cycle": "monthly", "amount": 10.0, "status": status, "next_billing_date": next}
	}
	cases := []struct {
		name     string
		run      func(map[string]any) error
		data     map[string]any
		wantNext any
	}{
		{"activate without a start bills from today", func(d map[string]any) error { return svc.ActivateSubscription(ctx, d) },
			sub("pending", nil), today},
		{"activate keeps a chosen start", func(d map[string]any) error { return svc.ActivateSubscription(ctx, d) },
			sub("pending", "2026-12-01"), "2026-12-01"},
		{"activate does not bill back periods for a past start", func(d map[string]any) error { return svc.ActivateSubscription(ctx, d) },
			sub("pending", "2016-11-01"), today},
		{"resume skips periods passed while paused", func(d map[string]any) error { return svc.ResumeSubscription(ctx, d) },
			sub("paused", "2026-08-01"), today},
		{"resume keeps a future billing date", func(d map[string]any) error { return svc.ResumeSubscription(ctx, d) },
			sub("paused", "2026-10-15"), "2026-10-15"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(tc.data); err != nil {
				t.Fatal(err)
			}
			if tc.data["status"] != "active" {
				t.Fatalf("status = %v", tc.data["status"])
			}
			if got := tc.data["next_billing_date"]; got != tc.wantNext {
				t.Fatalf("next_billing_date = %#v, want %#v", got, tc.wantNext)
			}
		})
	}
}

func TestCancelOverdueSubscription(t *testing.T) {
	svc := New(depstest.Complete(pluginkit.ServiceDeps{}))
	data := map[string]any{"customer_id": "c", "billing_cycle": "monthly", "amount": 10.0, "status": "overdue"}
	if err := svc.CancelSubscription(context.Background(), data, "unpaid"); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "cancelled" || data["cancel_reason"] != "unpaid" {
		t.Fatalf("data = %#v", data)
	}
	if err := svc.PauseSubscription(context.Background(), map[string]any{"customer_id": "c", "status": "overdue"}); err == nil {
		t.Fatal("an overdue subscription cannot be paused")
	}
}
