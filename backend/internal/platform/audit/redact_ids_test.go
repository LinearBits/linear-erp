package audit

import "testing"

// The audit trail keeps record ids and product codes readable.
func TestRedactSensitive_KeepsIDsAndProductCodes(t *testing.T) {
	in := map[string]any{
		"product_id":    "d9f9020a-6123-4567-9b18-1f1060377db4",
		"category_ids":  []any{"c65aa123-4567-4703-9d65-16c9173ee434"},
		"barcode":       "4111111111111111",
		"shipping_city": "Giza",
		"note":          "card 4111 1111 1111 1111 on file",
	}
	out := redactSensitive(in)
	if out["product_id"] != "d9f9020a-6123-4567-9b18-1f1060377db4" {
		t.Errorf("product_id = %v", out["product_id"])
	}
	if ids, _ := out["category_ids"].([]any); len(ids) != 1 || ids[0] != "c65aa123-4567-4703-9d65-16c9173ee434" {
		t.Errorf("category_ids = %v", out["category_ids"])
	}
	if out["barcode"] != "4111111111111111" {
		t.Errorf("barcode = %v", out["barcode"])
	}
	if out["shipping_city"] != "Giza" {
		t.Errorf("shipping_city = %v", out["shipping_city"])
	}
	if out["note"] == in["note"] {
		t.Errorf("a card number in free text was kept: %v", out["note"])
	}
}
