package events

import "testing"

func TestIsCheckoutSale(t *testing.T) {
	if IsCheckoutSale(nil) || IsCheckoutSale(map[string]any{}) || IsCheckoutSale(map[string]any{CheckoutPayloadKey: "true"}) {
		t.Fatal("only a boolean true marks a checkout sale")
	}
	if !IsCheckoutSale(map[string]any{CheckoutPayloadKey: true}) {
		t.Fatal("checkout marker must be recognized")
	}
}
