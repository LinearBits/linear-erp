package service

import (
	"context"
	"testing"
)

func TestNormalizeSalaryComponentCreate_RateAndAmount(t *testing.T) {
	ctx := context.Background()
	t.Run("negative rate", func(t *testing.T) {
		data := map[string]any{
			"name": "Bonus",
			"rate": float64(-5),
		}
		if err := NormalizeSalaryComponentCreate(ctx, data); err == nil {
			t.Fatal("expected error for negative rate, got nil")
		}
	})

	t.Run("invalid non-numeric rate", func(t *testing.T) {
		data := map[string]any{
			"name": "Bonus",
			"rate": "invalid",
		}
		if err := NormalizeSalaryComponentCreate(ctx, data); err == nil {
			t.Fatal("expected error for non-numeric rate, got nil")
		}
	})

	t.Run("valid rate normalized", func(t *testing.T) {
		data := map[string]any{
			"name": "Bonus",
			"rate": float64(12.5),
		}
		if err := NormalizeSalaryComponentCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["rate"] != float64(12.5) {
			t.Fatalf("expected rate to be float64(12.5), got %v", data["rate"])
		}
	})

	t.Run("blank rate and amount store zero", func(t *testing.T) {
		data := map[string]any{"name": "Shift allowance", "amount": float64(750), "rate": nil}
		if err := NormalizeSalaryComponentCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["rate"] != float64(0) {
			t.Fatalf("expected a blank rate to store 0, got %v", data["rate"])
		}
		update := map[string]any{"calculation_type": "fixed", "amount": nil, "rate": nil}
		if err := NormalizeSalaryComponentUpdate(ctx, update); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if update["amount"] != float64(0) || update["rate"] != float64(0) {
			t.Fatalf("expected cleared amount and rate to store 0, got %v", update)
		}
	})
}

func TestNormalizeSalaryComponentActiveUsesSchemaColumn(t *testing.T) {
	ctx := context.Background()

	t.Run("database default is not shadowed by status", func(t *testing.T) {
		data := map[string]any{"name": "Base salary"}
		if err := NormalizeSalaryComponentCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if _, ok := data["status"]; ok {
			t.Fatal("status must not be injected into salary_components")
		}
		if _, ok := data["is_active"]; ok {
			t.Fatal("is_active should use its database default when omitted")
		}
	})

	t.Run("is_active must be boolean", func(t *testing.T) {
		data := map[string]any{"name": "Bonus", "is_active": "yes"}
		if err := NormalizeSalaryComponentCreate(ctx, data); err == nil {
			t.Fatal("expected non-boolean is_active to fail")
		}
	})
}

func TestNormalizeSalaryComponent_RateBoundsAndCalculationType(t *testing.T) {
	for _, tc := range []struct {
		name string
		data map[string]any
		ok   bool
	}{
		{"percent within bounds", map[string]any{"name": "Housing", "calculation_type": "percentage", "rate": 25.0}, true},
		{"percent above 100", map[string]any{"name": "Housing", "calculation_type": "percentage", "rate": 150.0}, false},
		{"legacy rate calculation type", map[string]any{"name": "Housing", "calculation_type": "rate", "rate": 10.0}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := NormalizeSalaryComponentCreate(context.Background(), tc.data)
			if (err == nil) != tc.ok {
				t.Fatalf("err=%v want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestNormalizeComponentRate(t *testing.T) {
	t.Parallel()
	fixed := map[string]any{"calculation_type": "fixed", "rate": ""}
	if err := normalizeComponentRate(fixed, true); err != nil || fixed["rate"] != float64(0) {
		t.Fatalf("fixed blank rate: rate=%v err=%v, want 0", fixed["rate"], err)
	}
	missing := map[string]any{"calculation_type": "fixed"}
	if err := normalizeComponentRate(missing, true); err != nil || missing["rate"] != float64(0) {
		t.Fatalf("fixed missing rate: rate=%v err=%v, want 0", missing["rate"], err)
	}
	for _, blank := range []any{nil, "", "  "} {
		pct := map[string]any{"calculation_type": "percentage", "rate": blank}
		if err := normalizeComponentRate(pct, true); err == nil {
			t.Fatalf("percentage rate %q accepted, want a validation error", blank)
		}
	}
	pct := map[string]any{"calculation_type": "percentage", "rate": "12.5"}
	if err := normalizeComponentRate(pct, true); err != nil || pct["rate"] != 12.5 {
		t.Fatalf("percentage 12.5: rate=%v err=%v", pct["rate"], err)
	}
	cleared := map[string]any{"rate": ""}
	if err := normalizeComponentRate(cleared, false); err == nil {
		t.Fatal("an edit clearing the rate of a component of unknown type was accepted")
	}
	clearedFixed := map[string]any{"calculation_type": "fixed", "rate": ""}
	if err := normalizeComponentRate(clearedFixed, false); err != nil || clearedFixed["rate"] != float64(0) {
		t.Fatalf("edit to fixed with blank rate: rate=%v err=%v, want 0", clearedFixed["rate"], err)
	}
	untouched := map[string]any{"name": "Bonus"}
	if err := normalizeComponentRate(untouched, false); err != nil {
		t.Fatal(err)
	}
	if _, ok := untouched["rate"]; ok {
		t.Fatal("update without rate should leave it alone")
	}
}
