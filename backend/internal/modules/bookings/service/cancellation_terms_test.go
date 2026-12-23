package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestRecordCancellationTerms(t *testing.T) {
	cases := []struct {
		name   string
		data   map[string]any
		out    map[string]any
		status any
		fee    any
		refund any
	}{
		{"nothing asked", map[string]any{}, map[string]any{"allowed": true}, nil, nil, nil},
		{"no fee, nothing billed", map[string]any{}, map[string]any{"refund_percent": 50.0, "cancellation_fee": 0.0}, nil, nil, nil},
		{"a fee", map[string]any{}, map[string]any{"cancellation_fee": 12.345}, "open", 12.35, 100.0},
		{"billed, all kept", map[string]any{"invoice_id": "i"}, map[string]any{"refund_percent": 0.0}, "settled", 0.0, 0.0},
		{"billed, some back", map[string]any{"sale_id": "s"}, map[string]any{"refund_percent": 120.0}, "open", 0.0, 100.0},
		{"a negative fee is none", map[string]any{"invoice_id": "i"}, map[string]any{"cancellation_fee": -5.0, "refund_percent": -1.0}, "settled", 0.0, 0.0},
	}
	for _, c := range cases {
		if err := (&Service{}).recordCancellationTerms(context.Background(), c.data, c.out); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.data["cancellation_status"] != c.status || c.data["cancellation_fee"] != c.fee || c.data["cancellation_refund_percent"] != c.refund {
			t.Errorf("%s: %v", c.name, c.data)
		}
	}
}

func TestAfterCancellation(t *testing.T) {
	invoice := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "i"}
	sale := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: "s"}
	whole := plugincaps.BillingReversal{Ref: "void"}
	line := plugincaps.BillingReversal{AppointmentID: "a", Net: 10, Ref: "note"}
	const unchanged = "unchanged"
	cases := []struct {
		name       string
		status, by string
		doc        string
		fee        float64
		src        plugincaps.BillingSource
		rev        plugincaps.BillingReversal
		claim      bool
		want       any
	}{
		{"invoice voided, a fee stays", "settled", "", "", 5, invoice, whole, false, "open"},
		{"invoice voided, no fee", "open", "", "", 0, invoice, whole, false, nil},
		{"invoice voided after it was let go", "waived", "", "", 5, invoice, whole, false, unchanged},
		{"fee invoice partly credited", "settled", "fee_invoice", "i", 25, invoice, line, false, unchanged},
		{"fee invoice credited", "settled", "fee_invoice", "i", 10, invoice, line, false, "waived"},
		{"its credit note voided", "waived", "fee_invoice", "i", 10, invoice, line, true, "settled"},
		{"credited", "open", "", "", 5, invoice, line, false, "settled"},
		{"credit note voided", "settled", "credit_note", "note", 5, invoice, line, true, "open"},
		{"another credit note voided", "settled", "credit_note", "other", 5, invoice, line, true, "open"},
		{"credit note voided after nothing was left to give", "settled", "", "", 5, invoice, line, true, "open"},
		{"credit note voided after it was closed by hand", "waived", "", "", 5, invoice, line, true, unchanged},
		{"returned at the till", "open", "", "", 5, sale, line, false, "settled"},
	}
	for _, c := range cases {
		patch := afterCancellation(map[string]any{
			"cancellation_status": c.status, "cancellation_settled_by": c.by, "cancellation_document_id": c.doc, "cancellation_fee": c.fee,
		}, "invoice_id", c.src, c.rev, c.claim)
		got, set := patch["cancellation_status"]
		if !set {
			got = unchanged
		}
		if got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
