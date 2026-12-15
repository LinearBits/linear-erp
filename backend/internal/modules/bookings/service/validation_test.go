package service

import (
	"context"
	"math"
	"testing"
)

func TestNormalizeBookingServicePrice(t *testing.T) {
	for name, normalize := range map[string]func(context.Context, map[string]any) error{
		"create": NormalizeBookingServiceCreate,
		"update": NormalizeBookingServiceUpdate,
	} {
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				price any
			}{
				{"negative", -1.0},
				{"invalid text", "not-a-number"},
				{"blank text", ""},
				{"nan text", "NaN"},
				{"infinite text", "Infinity"},
				{"nan", math.NaN()},
				{"infinite", math.Inf(1)},
				{"boolean", true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					data := map[string]any{"name": "Haircut", "price": tc.price}
					if err := normalize(context.Background(), data); err == nil {
						t.Fatalf("invalid price %v accepted", tc.price)
					}
				})
			}
			for _, price := range []any{35.5, " 35.50 "} {
				data := map[string]any{"name": "Haircut", "price": price}
				if err := normalize(context.Background(), data); err != nil || data["price"] != 35.5 {
					t.Fatalf("valid price %v: normalized %v, error %v", price, data["price"], err)
				}
			}
		})
	}
}

func TestNormalizeBookingServiceCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid service fields", func(t *testing.T) {
		data := map[string]any{
			"name":             "Classic Haircut",
			"duration_minutes": float64(45),
			"price":            float64(35),
			"capacity":         float64(2),
			"status":           "Active",
		}
		err := NormalizeBookingServiceCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Errorf("expected status to be active, got %v", data["status"])
		}
	})

	t.Run("missing service name", func(t *testing.T) {
		data := map[string]any{
			"duration_minutes": float64(45),
		}
		err := NormalizeBookingServiceCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing name, got nil")
		}
	})

	t.Run("negative price field", func(t *testing.T) {
		data := map[string]any{
			"name":  "Classic Haircut",
			"price": float64(-15),
		}
		err := NormalizeBookingServiceCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for negative price, got nil")
		}
	})

	t.Run("refuses a zero or negative duration or capacity", func(t *testing.T) {
		for _, data := range []map[string]any{
			{"name": "Classic Haircut", "duration_minutes": float64(-5)},
			{"name": "Classic Haircut", "capacity": float64(0)},
		} {
			if err := NormalizeBookingServiceCreate(ctx, data); err == nil {
				t.Fatalf("expected %v to be refused", data)
			}
		}
	})

	t.Run("defaults a missing duration and capacity", func(t *testing.T) {
		data := map[string]any{"name": "Classic Haircut"}
		if err := NormalizeBookingServiceCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["duration_minutes"] != 30 || data["capacity"] != 1 {
			t.Errorf("defaults = %v, %v", data["duration_minutes"], data["capacity"])
		}
	})
}

func TestNormalizeBookingServiceUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Inactive", "duration_minutes": 45.0}
	err := NormalizeBookingServiceUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "inactive" {
		t.Fatalf("expected inactive status, got %v", data["status"])
	}
	if data["duration_minutes"] != 45 {
		t.Fatalf("expected duration normalized, got %T:%v", data["duration_minutes"], data["duration_minutes"])
	}
	if _, ok := data["name"]; ok {
		t.Fatal("expected name not to be injected")
	}

	fractional := map[string]any{"capacity": 1.5}
	if err := NormalizeBookingServiceUpdate(ctx, fractional); err == nil {
		t.Fatal("expected fractional capacity to fail")
	}
}

func TestNormalizeAppointmentCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid appointment fields", func(t *testing.T) {
		data := map[string]any{
			"appointment_start": "2026-06-21T10:00:00Z",
			"status":            "Draft",
		}
		err := NormalizeAppointmentCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "draft" {
			t.Errorf("expected status to be draft, got %v", data["status"])
		}
	})

	t.Run("missing start time", func(t *testing.T) {
		data := map[string]any{
			"status": "scheduled",
		}
		err := NormalizeAppointmentCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing start time, got nil")
		}
	})
}

func TestNormalizeAppointmentUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Confirmed"}
	err := NormalizeAppointmentUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "confirmed" {
		t.Fatalf("expected confirmed status, got %v", data["status"])
	}
	if _, ok := data["appointment_start"]; ok {
		t.Fatal("expected appointment_start not to be injected")
	}
}
