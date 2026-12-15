package service

import (
	"context"
	"testing"
)

func TestNormalizeCustomerSubscriptionCreate(t *testing.T) {
	// Test nil payload
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), nil); err == nil {
		t.Error("expected error for nil payload")
	}

	// Test missing customer_id
	data := map[string]any{}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err == nil {
		t.Error("expected error for missing customer_id")
	}

	// Test valid basic payload
	data = map[string]any{
		"customer_id":   "cust-123",
		"billing_cycle": "monthly",
		"amount":        10.0,
	}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Amount is required: a renewal invoice cannot be issued without it.
	data = map[string]any{"customer_id": "cust-123", "billing_cycle": "monthly"}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err == nil {
		t.Error("expected error for missing amount")
	}

	// Test invalid billing cycle
	data = map[string]any{
		"customer_id":   "cust-123",
		"billing_cycle": "invalid-cycle",
	}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err == nil {
		t.Error("expected error for invalid billing cycle")
	}

	// Test negative amount
	data = map[string]any{
		"customer_id":   "cust-123",
		"billing_cycle": "monthly",
		"amount":        -10.0,
	}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err == nil {
		t.Error("expected error for negative amount")
	}

	data = map[string]any{
		"customer_id":   "cust-123",
		"billing_cycle": "monthly",
		"amount":        10.0,
		"status":        "active",
	}
	if err := NormalizeCustomerSubscriptionCreate(context.Background(), data); err == nil {
		t.Error("expected error for a subscription created active")
	}
}

func TestNormalizeCustomerSubscriptionUpdate(t *testing.T) {
	// Test nil payload
	if err := NormalizeCustomerSubscriptionUpdate(context.Background(), nil); err == nil {
		t.Error("expected error for nil payload")
	}

	// Test valid update payload
	data := map[string]any{
		"amount": 49.99,
	}
	if err := NormalizeCustomerSubscriptionUpdate(context.Background(), data); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestSubscriptionAmountFitsStoredPrecision(t *testing.T) {
	for _, amount := range []float64{0.00001, 1.00001, 1e10} {
		if err := NormalizeCustomerSubscriptionUpdate(context.Background(), map[string]any{"amount": amount}); err == nil {
			t.Fatalf("amount %v would be rounded or overflow numeric(14,4)", amount)
		}
	}
	for _, amount := range []float64{0.0001, 0.1 + 0.2, 12345.6789} {
		if err := NormalizeCustomerSubscriptionUpdate(context.Background(), map[string]any{"amount": amount}); err != nil {
			t.Fatalf("stored amount %v was rejected: %v", amount, err)
		}
	}
}

func TestNormalizeSubscriptionPlanCreate(t *testing.T) {
	// Test nil payload
	if err := NormalizeSubscriptionPlanCreate(context.Background(), nil); err == nil {
		t.Error("expected error for nil payload")
	}

	// Test missing name
	data := map[string]any{}
	if err := NormalizeSubscriptionPlanCreate(context.Background(), data); err == nil {
		t.Error("expected error for missing name")
	}

	// Test valid payload
	data = map[string]any{
		"name":   "Gold Plan",
		"status": "active",
	}
	if err := NormalizeSubscriptionPlanCreate(context.Background(), data); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	data = map[string]any{"name": "Gold Plan", "status": "archived"}
	if err := NormalizeSubscriptionPlanCreate(context.Background(), data); err == nil {
		t.Error("expected error for a plan status of archived")
	}

	data = map[string]any{"name": "Gold Plan"}
	if err := NormalizeSubscriptionPlanCreate(context.Background(), data); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if data["status"] != "draft" {
		t.Errorf("blank create status = %v, want draft", data["status"])
	}
}

func TestNormalizeSubscriptionPlanUpdate(t *testing.T) {
	// Test nil payload
	if err := NormalizeSubscriptionPlanUpdate(context.Background(), nil); err == nil {
		t.Error("expected error for nil payload")
	}

	// Test valid update
	data := map[string]any{
		"status": "inactive",
	}
	if err := NormalizeSubscriptionPlanUpdate(context.Background(), data); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestNormalizeSubscriptionPlanPricesAndCurrencies(t *testing.T) {
	for _, patch := range []map[string]any{
		{"price_monthly": -1}, {"price_yearly": "NaN"}, {"price_yearly": 0.00001}, {"currency": "US Dollars"},
	} {
		if err := NormalizeSubscriptionPlanUpdate(t.Context(), patch); err == nil {
			t.Errorf("invalid subscription plan patch accepted: %v", patch)
		}
	}
	valid := map[string]any{"name": "Standard", "price_monthly": "24.99", "price_yearly": 240, "currency": " egp "}
	if err := NormalizeSubscriptionPlanCreate(t.Context(), valid); err != nil || valid["currency"] != "EGP" || valid["price_monthly"] != 24.99 {
		t.Fatalf("valid plan = %v, err = %v", valid, err)
	}
	if err := NormalizeCustomerSubscriptionUpdate(t.Context(), map[string]any{"currency": "???"}); err == nil {
		t.Fatal("invalid recurring invoice currency accepted")
	}
	for _, blank := range []any{nil, "", "  "} {
		sub := map[string]any{"customer_id": "c1", "amount": 450, "billing_cycle": "monthly", "currency": blank}
		if err := NormalizeCustomerSubscriptionCreate(t.Context(), sub); err != nil {
			t.Fatalf("blank currency %q refused: %v", blank, err)
		}
		if _, kept := sub["currency"]; kept {
			t.Fatalf("blank currency %q kept, want the company currency", blank)
		}
	}
}

func TestNormalizeNextBillingDate(t *testing.T) {
	cases := []struct {
		in      any
		want    any
		wantErr bool
	}{
		{"2026-10-01", "2026-10-01", false},
		{"2026-10-01T00:00:00Z", "2026-10-01", false},
		{"  ", nil, false},
		{"01/10/2026", nil, true},
		{42, nil, true},
	}
	for _, tc := range cases {
		data := map[string]any{"customer_id": "c", "billing_cycle": "monthly", "amount": 5.0, "next_billing_date": tc.in}
		err := NormalizeCustomerSubscriptionCreate(context.Background(), data)
		if (err != nil) != tc.wantErr {
			t.Fatalf("%v: err = %v, wantErr %v", tc.in, err, tc.wantErr)
		}
		if !tc.wantErr && data["next_billing_date"] != tc.want {
			t.Fatalf("%v: next_billing_date = %#v, want %#v", tc.in, data["next_billing_date"], tc.want)
		}
	}
}
