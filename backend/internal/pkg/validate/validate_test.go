package validate

import (
	"strings"
	"testing"
)

func TestOptionalNonNegative(t *testing.T) {
	missing := map[string]any{}
	value, present, err := OptionalNonNegative(missing, "amount")
	if err != nil || present || value != 0 || len(missing) != 0 {
		t.Fatalf("missing: %v %v %v %#v", value, present, err, missing)
	}
	data := map[string]any{"amount": "12.5"}
	value, present, err = OptionalNonNegative(data, "amount")
	if err != nil || !present || value != 12.5 || data["amount"] != 12.5 {
		t.Fatalf("present: %v %v %v %#v", value, present, err, data)
	}
	if _, _, err = OptionalNonNegative(map[string]any{"amount": -1}, "amount"); err == nil ||
		!strings.Contains(err.Error(), "amount must be a non-negative number") {
		t.Fatalf("negative: %v", err)
	}
}

func TestRequireTrimmedString(t *testing.T) {
	data := map[string]any{"name": "  hello  "}
	v, err := RequireTrimmedString(data, "name", "name is required")
	if err != nil || v != "hello" || data["name"] != "hello" {
		t.Fatalf("got %q %v %#v", v, err, data)
	}
	if _, err := RequireTrimmedString(map[string]any{}, "name", "name is required"); err == nil {
		t.Fatal("expected error")
	}
}

func TestNormalizeStatus_createAndUpdate(t *testing.T) {
	allowed := []string{"draft", "active", "paused"}
	create := map[string]any{}
	if err := NormalizeStatusWithMessage(create, allowed, "draft", false, "invalid status"); err != nil {
		t.Fatal(err)
	}
	if create["status"] != "draft" {
		t.Fatalf("got %v", create["status"])
	}

	update := map[string]any{"name": "x"}
	if err := NormalizeStatusWithMessage(update, allowed, "draft", true, "invalid status"); err != nil {
		t.Fatal(err)
	}
	if _, ok := update["status"]; ok {
		t.Fatal("update should not invent status")
	}

	bad := map[string]any{"status": "nope"}
	if err := NormalizeStatusWithMessage(bad, allowed, "draft", true, "invalid campaign status"); err == nil ||
		!strings.Contains(err.Error(), "invalid campaign status") {
		t.Fatalf("got %v", err)
	}
}

func TestRequireNonNegativeFloat(t *testing.T) {
	data := map[string]any{"budget_amount": float64(10)}
	v, ok, err := RequireNonNegativeFloat(data, "budget_amount", "budget cannot be negative")
	if err != nil || !ok || v != 10 {
		t.Fatalf("%v %v %v", v, ok, err)
	}
	neg := map[string]any{"budget_amount": float64(-1)}
	if _, _, err := RequireNonNegativeFloat(neg, "budget_amount", "budget cannot be negative"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRequirePositiveFloatPresent(t *testing.T) {
	data := map[string]any{"amount": float64(5)}
	v, err := RequirePositiveFloatPresent(data, "amount", "amount must be a positive number")
	if err != nil || v != 5 {
		t.Fatalf("%v %v", v, err)
	}
	if _, err := RequirePositiveFloatPresent(map[string]any{}, "amount", "amount must be a positive number"); err == nil {
		t.Fatal("expected error")
	}
}
