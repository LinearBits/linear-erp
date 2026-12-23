package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSaleReturnBookkeeping(t *testing.T) {
	sale := map[string]any{"items": []any{
		map[string]any{"product_id": "p1", "quantity": 2.0},
		map[string]any{"product_id": "p1", "quantity": 1.0},
		map[string]any{"product_id": "p2", "variant_id": "v1", "quantity": 1.0},
	}}
	tests := []struct {
		name        string
		returns     []map[string]any
		wantStatus  string
		wantRet     any
		wantRefund  float64
		wantLineQty []float64
	}{
		{name: "no returns", wantStatus: "completed", wantRet: nil, wantLineQty: []float64{0, 0, 0}},
		{
			name:        "partial return spreads over lines of the product",
			returns:     []map[string]any{{"status": "completed", "total": 30.0, "items": []any{map[string]any{"product_id": "p1", "quantity_returned": 3.0}}}},
			wantStatus:  "partially_refunded",
			wantRet:     "partially_returned",
			wantRefund:  30,
			wantLineQty: []float64{2, 1, 0},
		},
		{
			name: "everything returned is a full return",
			returns: []map[string]any{
				{"status": "completed", "total": 30.0, "items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}}},
				{"status": "completed", "total": 40.0, "items": []any{
					map[string]any{"product_id": "p1", "quantity_returned": 5.0},
					map[string]any{"product_id": "p2", "variant_id": "v1", "quantity_returned": 1.0},
				}},
			},
			wantStatus:  "refunded",
			wantRet:     "fully_returned",
			wantRefund:  70,
			wantLineQty: []float64{2, 1, 1},
		},
		{
			name: "a return that recorded its line marks that line",
			returns: []map[string]any{{"status": "completed", "total": 10.0, "items": []any{map[string]any{
				"product_id": "p1", "quantity_returned": 1.0,
				"sale_lines": []any{map[string]any{"index": 1, "quantity": 1.0}},
			}}}},
			wantStatus:  "partially_refunded",
			wantRet:     "partially_returned",
			wantRefund:  10,
			wantLineQty: []float64{0, 1, 0},
		},
		{
			name:        "other variant does not count",
			returns:     []map[string]any{{"status": "completed", "total": 5.0, "items": []any{map[string]any{"product_id": "p2", "variant_id": "v2", "quantity_returned": 1.0}}}},
			wantStatus:  "partially_refunded",
			wantRet:     "partially_returned",
			wantRefund:  5,
			wantLineQty: []float64{0, 0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := saleReturnBookkeeping(sale, tt.returns)
			if err != nil {
				t.Fatal(err)
			}
			if got["status"] != tt.wantStatus || got["return_status"] != tt.wantRet || bookkeepingRefund(got) != tt.wantRefund {
				t.Fatalf("got status=%v return_status=%v refund=%v", got["status"], got["return_status"], bookkeepingRefund(got))
			}
			items := got["items"].([]any)
			for i, want := range tt.wantLineQty {
				if q := conv.ToFloat64(items[i].(map[string]any)["returned_quantity"]); q != want {
					t.Errorf("line %d returned_quantity = %v, want %v", i, q, want)
				}
			}
		})
	}
}

func TestSaleReturnBookkeepingRejectsMalformedStoredLines(t *testing.T) {
	validSale := map[string]any{"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0}}}
	validReturn := map[string]any{"total": 5.0, "items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}}}
	for _, tc := range []struct {
		name    string
		sale    map[string]any
		returns []map[string]any
	}{
		{name: "unreadable sale items", sale: map[string]any{"items": "not-json"}},
		{name: "invalid sale line", sale: map[string]any{"items": []any{"not-a-line"}}},
		{name: "invalid sale quantity", sale: map[string]any{"items": []any{map[string]any{"product_id": "p1", "quantity": "invalid"}}}},
		{name: "unreadable return items", sale: validSale, returns: []map[string]any{{"total": 5.0, "items": "not-json"}}},
		{name: "invalid return quantity", sale: validSale, returns: []map[string]any{{"total": 5.0, "items": []any{map[string]any{"product_id": "p1", "quantity_returned": "invalid"}}}}},
		{name: "invalid return total", sale: validSale, returns: []map[string]any{{"total": "invalid", "items": validReturn["items"]}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if update, err := saleReturnBookkeeping(tc.sale, tc.returns); err == nil {
				t.Fatalf("malformed stored data produced sale update: %+v", update)
			}
		})
	}
}

// Generic Sale writes may only annotate; money, items and status change only
// through checkout, VoidSale and ProcessReturn, and generic void is off.
func TestGenericSaleWritesAreGuarded(t *testing.T) {
	tests := []struct {
		name    string
		patch   map[string]any
		wantErr bool
	}{
		{name: "notes and tags", patch: map[string]any{"notes": "x", "tags": []string{"vip"}, "updated_at": "now", "tenant_id": "t1"}},
		{name: "status", patch: map[string]any{"status": "cancelled"}, wantErr: true},
		{name: "total", patch: map[string]any{"total": 1}, wantErr: true},
		{name: "items", patch: map[string]any{"items": []any{}}, wantErr: true},
		{name: "payment method", patch: map[string]any{"payment_method": "cash"}, wantErr: true},
		{name: "return status", patch: map[string]any{"return_status": "fully_returned"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := normalizeGenericSaleUpdate(context.Background(), "s1", tt.patch)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "total": 10.0})
	svc := newVoidTestService(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if _, err := svc.Void(ctx, "s1"); err == nil {
		t.Fatal("generic void of a sale must be refused")
	}
	if _, err := svc.Update(ctx, "s1", map[string]any{"status": "voided"}); err == nil {
		t.Fatal("generic status update of a sale must be refused")
	}
	sale, _ := repo.Get(ctx, "Sale", "s1")
	if sale["status"] != "completed" {
		t.Fatalf("sale status changed to %v", sale["status"])
	}
}

// The same product on two lines, one of them discounted, comes out of one
// batch. A unit back from the second line leaves the first line's batch out,
// so the till can still take the rest of it back.
func TestReturnedBatchesStayOnTheLineTheyCameFrom(t *testing.T) {
	batch := func(quantity float64) []any {
		return []any{map[string]any{"batch_number": "H1", "quantity": quantity}}
	}
	sale := map[string]any{"currency": "USD", "items": []any{
		map[string]any{"product_id": "honey", "quantity": 2.0, "batches": batch(2)},
		map[string]any{"product_id": "honey", "quantity": 1.0, "batches": batch(1)},
	}}
	back := map[string]any{"total": 8.0, "items": []any{map[string]any{
		"product_id": "honey", "quantity_returned": 1.0, "batches": batch(1),
		"sale_lines": []any{map[string]any{"index": 1, "quantity": 1.0}},
	}}}
	update, err := saleReturnBookkeeping(sale, []map[string]any{back})
	if err != nil {
		t.Fatal(err)
	}
	lines := update["items"].([]any)
	first, second := lines[0].(map[string]any), lines[1].(map[string]any)
	if first["returned_batches"] != nil || second["returned_batches"] == nil {
		t.Fatalf("batches back on the first line %v, on the second %v; want only the second", first["returned_batches"], second["returned_batches"])
	}
}
