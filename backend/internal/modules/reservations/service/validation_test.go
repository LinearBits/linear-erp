package service

import (
	"context"
	"testing"
)

func TestNormalizeReservationCreate(t *testing.T) {
	ctx := context.Background()
	data := map[string]any{"reservation_time": "2026-07-01T19:00:00Z", "party_size": 2}
	if err := NormalizeReservationCreate(ctx, data); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "scheduled" {
		t.Fatalf("status = %v", data["status"])
	}
	if err := NormalizeReservationCreate(ctx, map[string]any{
		"reservation_time": "2026-07-01T19:00:00Z", "status": "no_show",
	}); err == nil {
		t.Fatal("expected a reservation created as no-show to fail")
	}
}

func TestNormalizeReservationUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Confirmed", "party_size": 3.0}
	err := NormalizeReservationUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "confirmed" {
		t.Fatalf("expected confirmed status, got %v", data["status"])
	}
	if data["party_size"] != 3 {
		t.Fatalf("expected party_size normalized, got %T:%v", data["party_size"], data["party_size"])
	}
	if _, ok := data["reservation_time"]; ok {
		t.Fatal("expected reservation_time not to be injected")
	}

	fractional := map[string]any{"party_size": 2.5}
	if err := NormalizeReservationUpdate(ctx, fractional); err == nil {
		t.Fatal("expected fractional party_size to fail")
	}
}

func TestNormalizeTableLayoutUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Inactive", "seat_capacity": 20.0}
	err := NormalizeTableLayoutUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "inactive" {
		t.Fatalf("expected inactive status, got %v", data["status"])
	}
	if data["seat_capacity"] != 20 {
		t.Fatalf("expected seat_capacity normalized, got %T:%v", data["seat_capacity"], data["seat_capacity"])
	}
	if _, ok := data["name"]; ok {
		t.Fatal("expected name not to be injected")
	}
}

// A time the availability check cannot read is refused: it was stored as given
// and skipped the capacity and double-booking checks.
func TestReservationTimeMustBeReadable(t *testing.T) {
	ctx := context.Background()
	for _, bad := range []string{"2026-11-01T19:00:00", "next friday", "2026-11-01"} {
		if err := NormalizeReservationCreate(ctx, map[string]any{"reservation_time": bad, "party_size": 2}); err == nil {
			t.Errorf("create with reservation_time %q: expected a validation error", bad)
		}
		if err := NormalizeReservationUpdate(ctx, map[string]any{"reservation_time": bad}); err == nil {
			t.Errorf("update with reservation_time %q: expected a validation error", bad)
		}
	}
	if err := NormalizeReservationUpdate(ctx, map[string]any{"party_size": 3}); err != nil {
		t.Fatalf("an update that leaves the time alone: %v", err)
	}
}
