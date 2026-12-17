package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubBookingCancelRunner struct{ out map[string]any }

func (s *stubBookingCancelRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != bookingsCancellationPolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
}
func (*stubBookingCancelRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubBookingCancelRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateBookingCancellationPolicy(t *testing.T) {
	exec := &stubBookingCancelRunner{out: map[string]any{"allowed": false, "reason": "non_cancellable_booking"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	data := map[string]any{"appointment_start": now.Add(4 * time.Hour).Format(time.RFC3339), "total_amount": 100.0}
	if err := evaluateBookingCancellationPolicy(context.Background(), data, now); err == nil || !strings.Contains(err.Error(), "non cancellable booking") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "refund_percent": 50.0, "cancellation_fee": 50.0, "reason": "late_cancellation"}
	if err := evaluateBookingCancellationPolicy(context.Background(), data, now); err != nil {
		t.Fatal(err)
	}
	raw, _ := data["raw_payload"].(map[string]any)
	pol, _ := raw["cancellation_policy"].(map[string]any)
	if pol["refund_percent"] != 50.0 || pol["cancellation_fee"] != 50.0 {
		t.Fatalf("unexpected cancellation_policy: %+v", pol)
	}
}
