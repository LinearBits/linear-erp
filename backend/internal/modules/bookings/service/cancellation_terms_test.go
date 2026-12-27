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
		{"a refund and no fee named, nothing billed: the rest is owed", map[string]any{}, map[string]any{"refund_percent": 70.0}, "open", 12.0, 70.0},
		{"all of it back and no fee named, nothing billed", map[string]any{}, map[string]any{"refund_percent": 100.0}, nil, nil, nil},
		{"a refund and no fee named, billed", map[string]any{"invoice_id": "i"}, map[string]any{"refund_percent": 70.0}, "open", 0.0, 70.0},
		{"a fee", map[string]any{}, map[string]any{"cancellation_fee": 12.345}, "open", 12.35, 100.0},
		{"billed, all kept", map[string]any{"invoice_id": "i"}, map[string]any{"refund_percent": 0.0}, "settled", 0.0, 0.0},
		{"billed, some back", map[string]any{"sale_id": "s"}, map[string]any{"refund_percent": 120.0}, "open", 0.0, 100.0},
		{"a negative fee is none", map[string]any{"invoice_id": "i"}, map[string]any{"cancellation_fee": -5.0, "refund_percent": -1.0}, "settled", 0.0, 0.0},
	}
	for _, c := range cases {
		terms, err := (&Service{}).termsOf(context.Background(), c.data, &cancellationAnswer{out: c.out, own: true, amount: 40})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if terms != nil {
			terms.record(c.data)
		}
		if c.data["cancellation_status"] != c.status || c.data["cancellation_fee"] != c.fee || c.data["cancellation_refund_percent"] != c.refund {
			t.Errorf("%s: %v", c.name, c.data)
		}
	}
}

// A rule that names no fee asks one all the same once the invoice it would
// have been kept of is gone: the part of the price it would not have given back.
func TestVoidedInvoiceLeavesWhatTheRuleWouldNotGiveBack(t *testing.T) {
	said := func(owed float64) map[string]any {
		return map[string]any{
			"cancellation_status": "open", "cancellation_fee": 0.0, "cancellation_refund_percent": 70.0,
			"raw_payload": map[string]any{"cancellation_policy": map[string]any{"refund_percent": 70.0, "owed": owed}},
		}
	}
	src := plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: "i"}
	patch := afterCancellation(said(12), "invoice_id", src, plugincaps.BillingReversal{Ref: "void"}, false)
	if patch["cancellation_status"] != "open" || patch["cancellation_fee"] != 12.0 || patch["invoice_id"] != nil {
		t.Fatalf("patch = %+v", patch)
	}
	patch = afterCancellation(said(0), "invoice_id", src, plugincaps.BillingReversal{Ref: "void"}, false)
	if _, named := patch["cancellation_fee"]; named || patch["cancellation_status"] != nil {
		t.Fatalf("nothing is owed, patch = %+v", patch)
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
