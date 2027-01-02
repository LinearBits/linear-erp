package seed

import "testing"

func TestOpenPurchaseOrderSeedsSelectProductVariants(t *testing.T) {
	root, err := AutoDetectSeedDataDir(DefaultSeedProfile)
	if err != nil {
		t.Fatal(err)
	}
	load := func(path string) []map[string]any {
		t.Helper()
		rows, err := LoadMergedJSON(root, DefaultSeedProfile, path)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	open := map[string]bool{}
	for _, order := range load("inventory/purchase_orders.json") {
		switch order["status"] {
		case "draft", "submitted", "approved", "sent", "partially_received":
			open[strVal(order["id"])] = true
		}
	}
	type productKey struct{ tenant, company, product string }
	key := func(row map[string]any) productKey {
		return productKey{strVal(row["tenant_id"]), strVal(row["company_id"]), strVal(row["product_id"])}
	}
	choices := map[productKey]map[string]bool{}
	for _, variant := range load("catalog/product_variants.json") {
		if variant["deleted_at"] != nil || variant["is_active"] == false {
			continue
		}
		product := key(variant)
		if choices[product] == nil {
			choices[product] = map[string]bool{}
		}
		choices[product][strVal(variant["id"])] = true
	}
	for i, line := range load("inventory/purchase_order_items.json") {
		if !open[strVal(line["purchase_order_id"])] || line["deleted_at"] != nil {
			continue
		}
		variants := choices[key(line)]
		id := strVal(line["product_variant_id"])
		if (len(variants) > 0 || id != "") && !variants[id] {
			t.Errorf("purchase_order_items.json: line %d needs an active variant of its product in the same company", i)
		}
	}
}
