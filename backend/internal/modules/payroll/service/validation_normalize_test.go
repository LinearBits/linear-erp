package service

import "testing"

func TestNormalizeOptionalMoneyField(t *testing.T) {
	data := map[string]any{"amount": "12.5"}
	value, ok, err := normalizeOptionalMoneyField(data, "amount")
	if err != nil || !ok || value != 12.5 {
		t.Fatalf("money = %v %v %v", value, ok, err)
	}
}
