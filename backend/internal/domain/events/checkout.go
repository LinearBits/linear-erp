package events

// CheckoutPayloadKey is set only on SaleCreated payloads produced by checkout.
// Generic entity creates must not set it; commission and loyalty subscribers
// ignore SaleCreated events that lack it.
const CheckoutPayloadKey = "checkout"

// IsCheckoutSale reports whether a SaleCreated payload came from checkout.
func IsCheckoutSale(payload map[string]any) bool {
	if payload == nil {
		return false
	}
	ok, isBool := payload[CheckoutPayloadKey].(bool)
	return isBool && ok
}
