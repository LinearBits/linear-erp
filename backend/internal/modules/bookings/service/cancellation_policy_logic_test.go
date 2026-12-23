package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubBookingCancelRunner struct {
	out       map[string]any
	lastInput map[string]any
}

func (s *stubBookingCancelRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != bookingsCancellationPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.lastInput = input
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

func TestCancelBookingResolvesServicePriceAndCustomerTier(t *testing.T) {
	exec := &stubBookingCancelRunner{
		out: map[string]any{
			"allowed":          true,
			"refund_percent":   50.0,
			"cancellation_fee": 60.0,
			"reason":           "late_cancellation",
		},
	}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	deps, repo := depstest.Stored(t,
		"BookingService", map[string]any{"id": "svc-1", "name": "Consultation", "price": 120.0},
	)
	repo.Seed("Customer", map[string]any{"id": "cust-1", "name": "Ada", "loyalty_tier": "VIP"})
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	deps.Clock = pluginkit.FixedClock{Fixed: now}
	svc := New(deps)

	appt := map[string]any{
		"id":                "apt-1",
		"status":            "confirmed",
		"service_id":        "svc-1",
		"customer_id":       "cust-1",
		"currency":          "USD",
		"appointment_start": now.Add(4 * time.Hour).Format(time.RFC3339),
	}
	if err := svc.CancelBooking(context.Background(), appt, "Customer delayed"); err != nil {
		t.Fatal(err)
	}
	if got := exec.lastInput["booking_amount"]; got != 120.0 {
		t.Fatalf("expected booking_amount=120 from BookingService, got %v", got)
	}
	if got := exec.lastInput["customer_tier"]; got != "vip" {
		t.Fatalf("expected customer_tier=vip from Customer.loyalty_tier, got %v", got)
	}
	raw, _ := appt["raw_payload"].(map[string]any)
	pol, _ := raw["cancellation_policy"].(map[string]any)
	if pol["refund_percent"] != 50.0 || pol["cancellation_fee"] != 60.0 || pol["reason"] != "late_cancellation" {
		t.Fatalf("unexpected cancellation_policy: %+v", pol)
	}
	if appt["status"] != "cancelled" || appt["cancellation_reason"] != "Customer delayed" {
		t.Fatalf("unexpected appointment state after cancel: %+v", appt)
	}
	if _, hasApplied := raw[logicinvoke.DecisionsField]; !hasApplied {
		t.Fatalf("expected %s decision trace inside raw_payload: %+v", logicinvoke.DecisionsField, raw)
	}

	// Explicit price: 0 on an appointment overrides the service price.
	freeAppt := map[string]any{
		"id":                "apt-free",
		"status":            "confirmed",
		"service_id":        "svc-1",
		"price":             0.0,
		"currency":          "USD",
		"appointment_start": now.Add(4 * time.Hour).Format(time.RFC3339),
	}
	if err := svc.CancelBooking(context.Background(), freeAppt, "Complimentary"); err != nil {
		t.Fatal(err)
	}
	if got := exec.lastInput["booking_amount"]; got != 0.0 {
		t.Fatalf("expected explicit price=0 to override BookingService price, got %v", got)
	}
}
