package service

import "testing"

// Per-rule tax entries of a foreign-currency invoice sum to the ledger's tax,
// which converts the document total once: 3 x 0.01 at 1.6 is 0.05, not 0.06.
func TestRuleTaxesInBaseMatchLedger(t *testing.T) {
	fx := documentFX{Currency: "USD", Base: "EUR", Rate: 1.6, Foreign: true}
	got := ruleTaxesInBase([]float64{0.01, 0.01, 0.01}, fx)
	var sum float64
	for _, v := range got {
		sum += v
	}
	if want := fx.toBase(0.03); fx.roundBase(sum) != want || want != 0.05 {
		t.Fatalf("entries %v sum %v, ledger %v", got, sum, want)
	}
	same := ruleTaxesInBase([]float64{1.25, 0.5}, documentFX{Rate: 1})
	if same[0] != 1.25 || same[1] != 0.5 {
		t.Fatalf("base-currency amounts changed: %v", same)
	}
	mixed := ruleTaxesInBase([]float64{1.00, -0.40}, fx)
	if mixed[0] != 1.6 || mixed[1] != -0.64 {
		t.Fatalf("rules of both signs keep their own signs: %v", mixed)
	}
}
