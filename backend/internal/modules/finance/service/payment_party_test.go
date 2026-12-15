package service

import "testing"

func TestRequirePaymentParty(t *testing.T) {
	cases := []struct {
		name string
		row  map[string]any
		ok   bool
	}{
		{"receipt without customer", map[string]any{"payment_type": "receipt"}, false},
		{"receipt with customer", map[string]any{"payment_type": "receipt", "customer_id": "c1"}, true},
		{"receipt on an invoice", map[string]any{"payment_type": "receipt", "reference_type": "invoice", "reference_id": "i1"}, true},
		{"disbursement without supplier", map[string]any{"payment_type": "disbursement"}, false},
		{"disbursement with supplier", map[string]any{"payment_type": "disbursement", "supplier_id": "s1"}, true},
	}
	for _, tc := range cases {
		if err := requirePaymentParty(tc.row); (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

func TestCleanReceiptURLs(t *testing.T) {
	got := cleanReceiptURLs([]string{" /a.png ", "", "  ", "/b.pdf"})
	if len(got) != 2 || got[0] != "/a.png" || got[1] != "/b.pdf" {
		t.Fatalf("cleanReceiptURLs = %v", got)
	}
}
