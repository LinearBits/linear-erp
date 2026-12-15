package audit

import (
	"strings"
	"testing"
)

func TestRedactSensitive_ValuePatterns(t *testing.T) {
	in := map[string]any{
		// Sensitive values stored under benign keys.
		"note":        "card 4111 1111 1111 1111 on file",  // valid PAN (Luhn)
		"description": "customer ssn 123-45-6789 verified", // SSN
		"value":       "Bearer abc123.def456.ghi789",       // bearer token
		"jwt":         "eyJhbGc.eyJzdWI.SflKxwRJ",          // JWT shape
		"iban":        "DE89370400440532013000",            // IBAN
		"nested": map[string]any{
			"memo": "pan 4111-1111-1111-1111 saved",
		},
		"list": []any{"ref 4111 1111 1111 1111"},
		// Benign numeric value that is NOT a valid PAN must be preserved.
		"order_qty": "1234567890123",
	}

	out := redactSensitive(in)

	if strings.Contains(out["note"].(string), "4111") {
		t.Errorf("PAN not redacted in note: %v", out["note"])
	}
	if strings.Contains(out["description"].(string), "123-45-6789") {
		t.Errorf("SSN not redacted: %v", out["description"])
	}
	if strings.Contains(out["value"].(string), "abc123") {
		t.Errorf("bearer token not redacted: %v", out["value"])
	}
	if strings.Contains(out["jwt"].(string), "eyJhbGc") {
		t.Errorf("JWT not redacted: %v", out["jwt"])
	}
	if strings.Contains(out["iban"].(string), "DE89370400440532013000") {
		t.Errorf("IBAN not redacted: %v", out["iban"])
	}
	nested := out["nested"].(map[string]any)
	if strings.Contains(nested["memo"].(string), "4111") {
		t.Errorf("nested PAN not redacted: %v", nested["memo"])
	}
	list := out["list"].([]any)
	if strings.Contains(list[0].(string), "4111") {
		t.Errorf("list PAN not redacted: %v", list[0])
	}
	// Non-Luhn 13-digit number should remain intact.
	if !strings.Contains(out["order_qty"].(string), "1234567890123") {
		t.Errorf("benign number wrongly redacted: %v", out["order_qty"])
	}

	// Surrounding text should be preserved (matched span only).
	if !strings.Contains(out["note"].(string), "on file") {
		t.Errorf("surrounding text lost: %v", out["note"])
	}
}

func TestLuhnValid(t *testing.T) {
	if !luhnValid("4111111111111111") {
		t.Error("expected valid Visa test PAN")
	}
	if luhnValid("1234567890123") {
		t.Error("expected non-Luhn number to be invalid")
	}
	if luhnValid("123") {
		t.Error("expected too-short number to be invalid")
	}
}
