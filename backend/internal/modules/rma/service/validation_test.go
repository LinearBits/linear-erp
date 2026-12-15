package service

import (
	"context"
	"strings"
	"testing"
)

func TestNormalizeRmaRequestUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Approved"}
	if err := NormalizeRmaRequestUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["status"] != "approved" {
		t.Fatalf("expected status approved, got %v", data["status"])
	}
	if _, ok := data["reason"]; ok {
		t.Fatal("expected reason not to be injected")
	}

	blank := map[string]any{"reason": " "}
	if err := NormalizeRmaRequestUpdate(ctx, blank); err == nil {
		t.Fatal("expected blank reason to fail")
	}
	if err := NormalizeRmaRequestUpdate(ctx, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("expected closed to fail")
	}
}

func TestNormalizeRmaRequestCreate(t *testing.T) {
	ctx := context.Background()
	data := map[string]any{"reason": " Defective "}
	if err := NormalizeRmaRequestCreate(ctx, data); err != nil {
		t.Fatalf("create: %v", err)
	}
	if data["reason"] != "Defective" || data["status"] != "draft" {
		t.Fatalf("normalized %#v", data)
	}
	if err := NormalizeRmaRequestCreate(ctx, map[string]any{"reason": "Done", "status": "approved"}); err == nil {
		t.Fatal("expected a request created as approved to fail")
	}
	if err := NormalizeRmaRequestCreate(ctx, map[string]any{"reason": "Done", "status": "closed"}); err == nil {
		t.Fatal("expected a request created as closed to fail")
	}
}

func TestNormalizeRmaItemUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"quantity": 2, "unit_price": "12.5", "condition": "Damaged", "line_total": 1}
	if err := NormalizeRmaItemUpdate(ctx, data); err != nil {
		t.Fatalf("expected partial update success, got %v", err)
	}
	if data["quantity"] != float64(2) {
		t.Fatalf("expected quantity normalized, got %T:%v", data["quantity"], data["quantity"])
	}
	if data["line_total"] != float64(25) {
		t.Fatalf("line_total = %v, want the derived 25", data["line_total"])
	}
	if data["condition"] != "damaged" {
		t.Fatalf("expected condition damaged, got %v", data["condition"])
	}
	// The line value is derived: a client cannot set it, and a quantity
	// change without the price (or the reverse) cannot derive it.
	only := map[string]any{"condition": "opened", "line_total": 999}
	if err := NormalizeRmaItemUpdate(ctx, only); err != nil {
		t.Fatalf("condition-only update: %v", err)
	}
	if _, has := only["line_total"]; has {
		t.Fatal("a client-supplied line_total must be dropped")
	}
	if err := NormalizeRmaItemUpdate(ctx, map[string]any{"quantity": 3}); err == nil {
		t.Fatal("expected a quantity change without the unit price to fail")
	}
	if err := NormalizeRmaItemUpdate(ctx, map[string]any{"quantity": 3, "unit_price": -1}); err == nil {
		t.Fatal("expected a negative unit price to fail")
	}
	if _, ok := data["status"]; ok {
		t.Fatal("expected status not to be injected")
	}

	invalid := map[string]any{"disposition": "auction"}
	if err := NormalizeRmaItemUpdate(ctx, invalid); err == nil {
		t.Fatal("expected invalid disposition to fail")
	}
}

func TestNormalizeRmaItemRefusesUnstorableValues(t *testing.T) {
	for _, tc := range []struct {
		qty, price float64
		field      string
	}{
		{0.00001, 1, "quantity"},
		{1, 0.12345, "unit price"},
		{1_000_000, 1_000_000, "line total"},
	} {
		data := map[string]any{"rma_request_id": "rma", "product_id": "p", "quantity": tc.qty, "unit_price": tc.price}
		if err := NormalizeRmaItemCreate(context.Background(), data); err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("quantity=%v price=%v: got %v, want %s error", tc.qty, tc.price, err, tc.field)
		}
	}
}

func TestNormalizeRmaNilGuards(t *testing.T) {
	ctx := context.Background()

	if err := NormalizeRmaRequestCreate(ctx, nil); err == nil {
		t.Fatal("expected error when passing nil to NormalizeRmaRequestCreate")
	}

	if err := NormalizeRmaRequestUpdate(ctx, nil); err == nil {
		t.Fatal("expected error when passing nil to NormalizeRmaRequestUpdate")
	}

	if err := NormalizeRmaItemCreate(ctx, nil); err == nil {
		t.Fatal("expected error when passing nil to NormalizeRmaItemCreate")
	}

	if err := NormalizeRmaItemUpdate(ctx, nil); err == nil {
		t.Fatal("expected error when passing nil to NormalizeRmaItemUpdate")
	}
}

func TestNormalizeRmaItemCreate_quantityShapes(t *testing.T) {
	ctx := context.Background()
	data := map[string]any{"rma_request_id": "r1", "product_id": "p-1", "quantity": "3", "unit_price": 10}
	if err := NormalizeRmaItemCreate(ctx, data); err != nil {
		t.Fatalf("string quantity should be accepted, got %v", err)
	}
	if data["quantity"] != float64(3) {
		t.Fatalf("quantity = %T:%v, want 3", data["quantity"], data["quantity"])
	}
	if data["line_total"] != float64(30) {
		t.Fatalf("line_total = %v, want 30", data["line_total"])
	}
	if err := NormalizeRmaItemCreate(ctx, map[string]any{"rma_request_id": "r1", "product_id": "p-1"}); err == nil {
		t.Fatal("expected missing quantity to fail on create")
	}
	if err := NormalizeRmaItemCreate(ctx, map[string]any{"rma_request_id": "r1", "quantity": 1}); err == nil {
		t.Fatal("expected a line without a product to fail on create")
	}
}
