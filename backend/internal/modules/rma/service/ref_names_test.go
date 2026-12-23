package service

import (
	"context"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The forms pick a product or a customer; the lists and the board read the
// names the server copies from them.
func TestRmaNamesComeFromThePickedProductAndCustomer(t *testing.T) {
	ctx := context.Background()
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest,
		map[string]any{"id": "rma-draft", "reason": "Defective", "status": "draft"},
	)
	repo.Seed("Product",
		map[string]any{"id": "p1", "name": "Desk lamp", "sku": "LAMP-01"},
		map[string]any{"id": "p2", "name": "Floor lamp", "sku": "LAMP-02"},
	)
	repo.Seed("Customer", map[string]any{"id": "c1", "full_name": "Mona Adel"})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{
		"id": "i-1", "rma_request_id": "rma-draft", "product_id": "p1", "product_name": "Desk lamp", "sku": "LAMP-01",
		"quantity": 1.0, "unit_price": 10.0, "line_total": 10.0,
	})
	svc := New(deps)

	line := map[string]any{"rma_request_id": "rma-draft", "product_id": "p1", "quantity": 1.0, "unit_price": 5.0}
	if err := svc.NormalizeItemCreate(ctx, line); err != nil {
		t.Fatal(err)
	}
	if line["product_name"] != "Desk lamp" || line["sku"] != "LAMP-01" {
		t.Fatalf("new line = %#v", line)
	}

	typed := map[string]any{"rma_request_id": "rma-draft", "product_id": "p1", "product_name": "Lamp (boxed)", "quantity": 1.0, "unit_price": 5.0}
	if err := svc.NormalizeItemCreate(ctx, typed); err != nil {
		t.Fatal(err)
	}
	if typed["product_name"] != "Lamp (boxed)" || typed["sku"] != "LAMP-01" {
		t.Fatalf("a typed name must stand: %#v", typed)
	}

	moved := map[string]any{"product_id": "p2"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", moved); err != nil {
		t.Fatal(err)
	}
	if moved["product_name"] != "Floor lamp" || moved["sku"] != "LAMP-02" {
		t.Fatalf("a line moved to another product = %#v", moved)
	}

	unknown := map[string]any{"rma_request_id": "rma-draft", "product_id": "p-missing", "quantity": 1.0, "unit_price": 5.0}
	if err := svc.NormalizeItemCreate(ctx, unknown); !apperr.IsBadRequest(err) {
		t.Fatalf("an unknown product = %v, want validation error", err)
	}

	request := map[string]any{"reason": "Broken", "customer_id": "c1"}
	if err := svc.NormalizeRequestCreate(ctx, request); err != nil {
		t.Fatal(err)
	}
	if day, _ := request["requested_at"].(string); request["customer_name"] != "Mona Adel" || len(day) != len("2026-12-23") {
		t.Fatalf("request = %#v", request)
	}
	dated := map[string]any{"reason": "Broken", "customer_id": request["customer_id"], "requested_at": "2026-12-01"}
	if err := svc.NormalizeRequestCreate(ctx, dated); err != nil || dated["requested_at"] != "2026-12-01" {
		t.Fatalf("a request keeps the day it names: %#v, %v", dated, err)
	}
	walkIn := map[string]any{"reason": "Broken", "customer_name": "Walk-in"}
	if err := svc.NormalizeRequestUpdate(ctx, "rma-draft", walkIn); err != nil || walkIn["customer_name"] != "Walk-in" {
		t.Fatalf("a request without a customer record keeps its typed name: %#v, %v", walkIn, err)
	}
}
