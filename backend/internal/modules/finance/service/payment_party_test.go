package service

import (
	"maps"
	"testing"
)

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

// A pending payment that is changed still belongs to somebody when it is booked.
func TestEditedPaymentKeepsAParty(t *testing.T) {
	mock := newCompanyMock()
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	pending := map[string]any{
		"id": "p1", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "direction": "in",
		"customer_id": "cu1", "amount": 10.0, "currency": "USD", "status": "pending",
	}
	mock.Seed("Payment", pending)
	for name, tc := range map[string]struct {
		edit map[string]any
		ok   bool
	}{
		"a receipt turned into a payment to nobody":     {map[string]any{"payment_type": "disbursement", "status": "completed"}, false},
		"a receipt turned into a payment to a supplier": {map[string]any{"payment_type": "disbursement", "supplier_id": "s1"}, true},
		"a receipt that loses its customer":             {map[string]any{"customer_id": nil, "status": "completed"}, false},
		"a receipt from another customer":               {map[string]any{"customer_id": "cu2"}, true},
		"another amount":                                {map[string]any{"amount": 12.0}, true},
	} {
		edited := maps.Clone(pending)
		maps.Copy(edited, tc.edit)
		if err := svc.paymentBeforeUpdate(ctx, "p1", edited); (err == nil) != tc.ok {
			t.Errorf("%s: err=%v, want ok=%v", name, err, tc.ok)
		}
	}
}

func TestCleanReceiptURLs(t *testing.T) {
	got := cleanReceiptURLs([]string{" /a.png ", "", "  ", "/b.pdf"})
	if len(got) != 2 || got[0] != "/a.png" || got[1] != "/b.pdf" {
		t.Fatalf("cleanReceiptURLs = %v", got)
	}
}
