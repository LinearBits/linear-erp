package logging

import (
	"strings"
	"testing"
)

// Record ids and codes keep their digits; phone numbers are still masked.
func TestMaskSensitiveValues_KeepsRecordIDs(t *testing.T) {
	for _, keep := range []string{
		"51dcd321-71c6-45a2-a466-b3dbe1234567",
		"d1234567-97ca-4668-a9fa-2e4ea8504d2b",
		"product 9981a123-4567-45de-86b2-e3f7ad6086b6 saved",
		"sku RICE12345678",
		"ab12cd3456789",
	} {
		if got := maskSensitiveValues(keep); got != keep {
			t.Errorf("maskSensitiveValues(%q) = %q, want it unchanged", keep, got)
		}
	}
	for _, phone := range []string{"+20 2 2345 6789", "call 0100-555-1234 now", "tel: (02) 2345 6789"} {
		if got := maskSensitiveValues(phone); !strings.Contains(got, "[redacted]") {
			t.Errorf("maskSensitiveValues(%q) = %q, want the phone masked", phone, got)
		}
	}
}

// Short tokens match a whole word of the key, not any key that contains them.
func TestIsSensitiveKey_ShortTokensMatchWholeWords(t *testing.T) {
	for _, key := range []string{"pin", "pos_pin", "pin_code", "pos_pin_hash", "posPin", "pinCode", "sin", "employee_sin", "password", "api_key", "accessToken"} {
		if !IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"shipping_city", "shipping_method", "business_name", "closing_balance", "purchasing_unit", "processing", "single_use", "mapping", "opening_stock"} {
		if IsSensitiveKey(key) {
			t.Errorf("IsSensitiveKey(%q) = true, want false", key)
		}
	}
}
