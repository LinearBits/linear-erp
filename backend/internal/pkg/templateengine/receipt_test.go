package templateengine

import "testing"

func TestReceiptLabels_BilingualIncludesEnglishAndArabic(t *testing.T) {
	if got := ReceiptLanguage("bilingual"); got != "bilingual" {
		t.Fatalf("ReceiptLanguage(bilingual) = %q, want bilingual", got)
	}
	labels := ReceiptLabels("bilingual")
	for _, key := range []string{"receipt", "subtotal", "tax", "total", "change"} {
		v, _ := labels[key].(string)
		if v == "" || v == receiptLabels["en"][key] || v == receiptLabels["ar"][key] {
			t.Fatalf("ReceiptLabels(bilingual)[%q] = %q, want combined EN / AR", key, v)
		}
	}
	if got, want := ReceiptTenderLabel("cash", "bilingual"), "Cash / نقدًا"; got != want {
		t.Fatalf("ReceiptTenderLabel(cash, bilingual) = %q, want %q", got, want)
	}
}

func TestReceiptTenderLabel_CustomMethods(t *testing.T) {
	cases := map[string]string{
		"Gift Card":     "Gift card",
		"bank-transfer": "Bank transfer",
		"_":             "Payment",
		"échange":       "Échange",
		"my_wallet":     "My wallet",
		"prepaid_order": "Paid online",
	}
	for method, want := range cases {
		if got := ReceiptTenderLabel(method, "en"); got != want {
			t.Errorf("ReceiptTenderLabel(%q) = %q, want %q", method, got, want)
		}
	}
}
