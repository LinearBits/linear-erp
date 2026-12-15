package service

import (
	"context"
	"strings"
	"testing"
)

func TestNormalizePurchaseOrder(t *testing.T) {
	cases := []struct {
		name    string
		update  bool
		data    map[string]any
		wantErr string
		check   func(t *testing.T, data map[string]any)
	}{
		{name: "trims number and lowercases status", data: map[string]any{"order_number": "  PO-1 ", "status": "Draft"},
			check: func(t *testing.T, d map[string]any) {
				if d["order_number"] != "PO-1" || d["status"] != "draft" {
					t.Fatalf("normalized = %v", d)
				}
			}},
		{name: "defaults to draft", data: map[string]any{"order_number": "PO-1"},
			check: func(t *testing.T, d map[string]any) {
				if d["status"] != "draft" {
					t.Fatalf("status = %v", d["status"])
				}
			}},
		{name: "number required", data: map[string]any{"status": "draft"}, wantErr: "purchase order number is required"},
		{name: "blank number on update", update: true, data: map[string]any{"order_number": " "}, wantErr: "purchase order number is required"},
		{name: "partial update without number", update: true, data: map[string]any{"notes": "x"}},
		{name: "unknown status", data: map[string]any{"order_number": "PO-1", "status": "pending_approval"}, wantErr: "invalid purchase order status"},
		{name: "create as cancelled", data: map[string]any{"order_number": "PO-1", "status": "cancelled"}, wantErr: "draft"},
		{name: "update to cancelled", update: true, data: map[string]any{"status": "cancelled"}},
		{name: "negative discount", data: map[string]any{"order_number": "PO-1", "discount_total": -1.0}, wantErr: "discount_total cannot be negative"},
		{name: "discount beyond stored precision", data: map[string]any{"order_number": "PO-1", "discount_total": 0.00001}, wantErr: "discount_total supports at most four decimal places"},
		{name: "discount beyond stored range", update: true, data: map[string]any{"discount_total": 10000000000.0}, wantErr: "discount_total supports at most four decimal places"},
		{name: "negative tax", update: true, data: map[string]any{"tax_total": "-5"}, wantErr: "tax_total cannot be negative"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fn := NormalizePurchaseOrderCreate
			if tc.update {
				fn = NormalizePurchaseOrderUpdate
			}
			err := fn(context.Background(), tc.data)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.check != nil {
				tc.check(t, tc.data)
			}
		})
	}
}
