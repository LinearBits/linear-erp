package service

import "testing"

func TestProductLabelPrefersTheVariant(t *testing.T) {
	product := map[string]any{"name": "Ghee", "sku": "GH"}
	if name, sku := productLabel(product, nil); name != "Ghee" || sku != "GH" {
		t.Fatalf("product only: got %q %q", name, sku)
	}
	if name, sku := productLabel(product, map[string]any{"name": "Ghee 1kg", "sku": "GH-1"}); name != "Ghee 1kg" || sku != "GH-1" {
		t.Fatalf("variant: got %q %q", name, sku)
	}
	if name, sku := productLabel(product, map[string]any{"name": " ", "sku": ""}); name != "Ghee" || sku != "GH" {
		t.Fatalf("blank variant falls back to the product: got %q %q", name, sku)
	}
}
