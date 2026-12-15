package service

import "testing"

func TestNormalizeCustomerStatus(t *testing.T) {
	created := map[string]any{}
	if err := normalizeCustomerStatus(created, false); err != nil {
		t.Fatal(err)
	}
	if created["status"] != "active" {
		t.Fatalf("status = %#v, want active", created["status"])
	}
	vip := map[string]any{"status": " VIP "}
	if err := normalizeCustomerStatus(vip, false); err != nil {
		t.Fatal(err)
	}
	if vip["status"] != "vip" {
		t.Fatalf("status = %#v, want vip", vip["status"])
	}
	for _, status := range []string{"draft", "archived", "pending"} {
		if err := normalizeCustomerStatus(map[string]any{"status": status}, true); err == nil {
			t.Fatalf("expected %s to be rejected", status)
		}
	}
	unchanged := map[string]any{"full_name": "Ada"}
	if err := normalizeCustomerStatus(unchanged, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := unchanged["status"]; ok {
		t.Fatal("an update that omits status must not invent one")
	}
}

func TestCustomerSaveDropsLedgerFields(t *testing.T) {
	data := map[string]any{
		"full_name":             "Ada",
		"account_balance":       90.0,
		"store_credit_balance":  5.0,
		"loyalty_points":        40.0,
		"total_points_earned":   40.0,
		"total_points_redeemed": 0.0,
		"status":                "vip",
	}
	stripCustomerLedgerFields(data)
	if err := normalizeCustomerStatus(data, false); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "vip" || data["full_name"] != "Ada" {
		t.Fatalf("profile = %#v", data)
	}
	for _, field := range customerLedgerFields {
		if _, ok := data[field]; ok {
			t.Fatalf("%s was kept", field)
		}
	}
}
