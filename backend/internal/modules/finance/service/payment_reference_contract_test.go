package service

import (
	"strings"
	"testing"
)

func TestGenericInvoicePaymentRequiresReferenceID(t *testing.T) {
	row := map[string]any{"payment_type": "receipt", "reference_type": "invoice"}
	if err := checkGenericPayment(row); err == nil || !strings.Contains(err.Error(), "reference_id") {
		t.Fatalf("missing invoice reference = %v", err)
	}
	row["reference_id"] = "invoice-1"
	if err := checkGenericPayment(row); err != nil {
		t.Fatalf("linked invoice reference = %v", err)
	}
}
