package entityplugin_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

func TestValidationKitCreateAndUpdate(t *testing.T) {
	strings := []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}
	amounts := []entityplugin.NonNegativeFloatRule{
		{Field: "budget", Message: "budget cannot be negative"},
	}
	status := entityplugin.StatusRule{
		Allowed: []string{"draft", "active"},
		Default: "draft",
		Message: "invalid demo status",
	}

	data := map[string]any{"name": "  Demo  ", "budget": 12.5}
	if err := entityplugin.RequireTrimmedStrings(data, strings, false); err != nil {
		t.Fatalf("create strings: %v", err)
	}
	if err := entityplugin.RequireNonNegativeFloats(data, amounts); err != nil {
		t.Fatalf("create floats: %v", err)
	}
	if err := entityplugin.NormalizeStatusRule(data, status, false); err != nil {
		t.Fatalf("create status: %v", err)
	}
	if data["name"] != "Demo" || data["status"] != "draft" {
		t.Fatalf("normalized data = %#v", data)
	}

	update := map[string]any{"status": "ACTIVE"}
	if err := entityplugin.RequireTrimmedStrings(update, strings, true); err != nil {
		t.Fatalf("sparse update strings: %v", err)
	}
	if err := entityplugin.NormalizeStatusRule(update, status, true); err != nil {
		t.Fatalf("update status: %v", err)
	}
	if update["status"] != "active" {
		t.Fatalf("status = %v, want active", update["status"])
	}
}

func TestValidationKitRejectsInvalidValues(t *testing.T) {
	if err := entityplugin.RequireTrimmedStrings(map[string]any{}, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}, false); err == nil {
		t.Fatal("expected missing required string to fail")
	}

	if err := entityplugin.RequireNonNegativeFloats(map[string]any{"budget": -1}, []entityplugin.NonNegativeFloatRule{
		{Field: "budget", Message: "budget cannot be negative"},
	}); err == nil {
		t.Fatal("expected negative float to fail")
	}

	if err := entityplugin.NormalizeStatusRule(map[string]any{"status": "bogus"}, entityplugin.StatusRule{
		Allowed: []string{"draft", "active"},
		Default: "draft",
	}, true); err == nil {
		t.Fatal("expected invalid status to fail")
	}
}

func TestNormalizeNullableString(t *testing.T) {
	data := map[string]any{"email": "  Admin@Example.com  ", "phone": "   ", "keep": "ok"}
	entityplugin.NormalizeNullableStringCase(data, "email", true)
	entityplugin.NormalizeNullableString(data, "phone")
	entityplugin.NormalizeNullableString(data, "missing")
	if data["email"] != "admin@example.com" {
		t.Fatalf("email = %#v", data["email"])
	}
	if data["phone"] != nil {
		t.Fatalf("phone = %#v, want nil", data["phone"])
	}
	if _, ok := data["missing"]; ok {
		t.Fatal("missing key should stay absent")
	}
	if data["keep"] != "ok" {
		t.Fatalf("keep = %#v", data["keep"])
	}
}

func TestNormalizeCurrency(t *testing.T) {
	created := map[string]any{}
	if err := entityplugin.NormalizeCurrency(created, true); err != nil {
		t.Fatal(err)
	}
	if created["currency"] != "USD" {
		t.Fatalf("currency = %#v", created["currency"])
	}

	spaced := map[string]any{"currency": " eur "}
	if err := entityplugin.NormalizeCurrency(spaced, false); err != nil {
		t.Fatal(err)
	}
	if spaced["currency"] != "EUR" {
		t.Fatalf("currency = %#v", spaced["currency"])
	}

	if err := entityplugin.NormalizeCurrency(map[string]any{"currency": "US"}, false); err == nil {
		t.Fatal("expected invalid currency error")
	}
	if err := entityplugin.NormalizeCurrency(map[string]any{}, false); err != nil {
		t.Fatal(err)
	}
	store := map[string]any{"default_currency": " gbp "}
	if err := entityplugin.NormalizeCurrencyField(store, "default_currency", false); err != nil || store["default_currency"] != "GBP" {
		t.Fatalf("default currency = %#v err=%v", store["default_currency"], err)
	}
}

func TestNormalizePositiveInt(t *testing.T) {
	created := map[string]any{}
	if err := entityplugin.NormalizePositiveInt(created, "capacity", 1, true); err != nil {
		t.Fatal(err)
	}
	if created["capacity"] != 1 {
		t.Fatalf("capacity = %#v", created["capacity"])
	}

	whole := map[string]any{"capacity": 4.0}
	if err := entityplugin.NormalizePositiveInt(whole, "capacity", 0, false); err != nil {
		t.Fatal(err)
	}
	if whole["capacity"] != 4 {
		t.Fatalf("capacity = %#v", whole["capacity"])
	}

	if err := entityplugin.NormalizePositiveInt(map[string]any{"capacity": 1.5}, "capacity", 0, false); err == nil {
		t.Fatal("expected a fractional value to fail")
	}
	if err := entityplugin.NormalizePositiveInt(map[string]any{"capacity": 0}, "capacity", 0, false); err == nil {
		t.Fatal("expected zero to fail without a fallback")
	}
	if err := entityplugin.NormalizePositiveInt(map[string]any{"capacity": -2}, "capacity", 1, true); err == nil {
		t.Fatal("expected an entered negative value to fail even with a fallback")
	}
}

func TestNormalizeNonNegativeFloat(t *testing.T) {
	skipped := map[string]any{"cost": nil}
	if err := entityplugin.NormalizeNonNegativeFloat(skipped, "cost"); err != nil {
		t.Fatal(err)
	}
	if skipped["cost"] != nil {
		t.Fatalf("cost = %#v", skipped["cost"])
	}

	ok := map[string]any{"cost": "12.5"}
	if err := entityplugin.NormalizeNonNegativeFloat(ok, "cost"); err != nil {
		t.Fatal(err)
	}
	if ok["cost"] != 12.5 {
		t.Fatalf("cost = %#v", ok["cost"])
	}
	if err := entityplugin.NormalizeNonNegativeFloat(map[string]any{"cost": -1}, "cost"); err == nil {
		t.Fatal("expected a negative value to fail")
	}
}

func TestNormalizeDatePeriod(t *testing.T) {
	valid := map[string]any{"period_start": " 2026-03-01 ", "period_end": "2026-03-31"}
	if err := entityplugin.NormalizeDatePeriod(valid, "period_start", "period_end"); err != nil {
		t.Fatal(err)
	}
	if valid["period_start"] != "2026-03-01" {
		t.Fatalf("period_start = %#v", valid["period_start"])
	}

	reversed := map[string]any{"period_start": "2026-04-01", "period_end": "2026-03-31"}
	if err := entityplugin.NormalizeDatePeriod(reversed, "period_start", "period_end"); err == nil {
		t.Fatal("expected invalid period range error")
	}

	if err := entityplugin.NormalizeDatePeriod(map[string]any{"period_start": "March"}, "period_start", "period_end"); err == nil {
		t.Fatal("expected invalid date error")
	}
	if err := entityplugin.NormalizeDatePeriod(map[string]any{"period_start": "2026-03-01"}, "period_start", "period_end"); err != nil {
		t.Fatal(err)
	}
}
