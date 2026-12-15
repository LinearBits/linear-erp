package service

import "testing"

func TestSaleVoidedPayloadNamesTheSale(t *testing.T) {
	got := saleVoidedPayload(map[string]any{
		"sale_number": "INV-7", "currency": "EGP", "cashier_name": "Mona", "customer_name": "Laila",
	}, "wrong items", 73.5, "co-1")
	if got["sale_number"] != "INV-7" || got["total"] != 73.5 || got["cashier_name"] != "Mona" ||
		got["customer_name"] != "Laila" || got["reason"] != "wrong items" || got["company_id"] != "co-1" {
		t.Fatalf("payload: %#v", got)
	}
}
