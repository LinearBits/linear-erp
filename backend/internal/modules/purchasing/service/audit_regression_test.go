package service

import "testing"

func TestDecodeLinesValidatesShapeAndAcceptsTypedSuppliers(t *testing.T) {
	for _, raw := range []any{"not JSON", `{"supplier":"v1"}`, 1, true, "null", " null "} {
		if _, err := decodeLines[string](raw, "supplier_ids"); err == nil {
			t.Errorf("supplier list %v accepted", raw)
		}
	}
	for _, raw := range []any{[]string{"v1", "v2"}, []any{"v1", "v2"}, `["v1","v2"]`} {
		lines, err := decodeLines[string](raw, "supplier_ids")
		if err != nil || len(lines) != 2 {
			t.Errorf("typed supplier list lost: %v, %v", lines, err)
		}
	}
}
