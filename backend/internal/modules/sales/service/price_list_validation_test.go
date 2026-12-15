package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNormalizePriceListCreate(t *testing.T) {
	ctx := context.Background()
	blank := map[string]any{"name": " Retail "}
	if err := NormalizePriceListCreate(ctx, blank); err != nil {
		t.Fatal(err)
	}
	if blank["name"] != "Retail" || blank["status"] != "active" || blank["is_active"] != true || blank["approval_status"] != "approved" {
		t.Fatalf("blank create = %#v", blank)
	}
	off := map[string]any{"name": "Old", "is_active": false, "status": "active", "approval_status": "Draft"}
	if err := NormalizePriceListCreate(ctx, off); err != nil {
		t.Fatal(err)
	}
	if off["status"] != "inactive" || off["is_active"] != false || off["approval_status"] != "draft" {
		t.Fatalf("inactive draft = %#v", off)
	}
	if err := NormalizePriceListCreate(ctx, map[string]any{"name": "Gone", "approval_status": "archived"}); err == nil {
		t.Fatal("expected archived approval to be rejected")
	}
	if err := NormalizePriceListCreate(ctx, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected a missing name to be rejected")
	}
}

func TestNormalizePriceListUpdate(t *testing.T) {
	ctx := context.Background()
	rates := map[string]any{"currency": "USD"}
	if err := NormalizePriceListUpdate(ctx, rates); err != nil {
		t.Fatal(err)
	}
	if _, ok := rates["status"]; ok {
		t.Fatalf("status-less update set status: %#v", rates)
	}
	if _, ok := rates["is_active"]; ok {
		t.Fatalf("status-less update set is_active: %#v", rates)
	}
	on := map[string]any{"status": "inactive", "is_active": true}
	if err := NormalizePriceListUpdate(ctx, on); err != nil {
		t.Fatal(err)
	}
	if on["status"] != "active" || on["is_active"] != true {
		t.Fatalf("checkbox wins = %#v", on)
	}
}

func TestValidatePriceListRecord(t *testing.T) {
	ctx := context.Background()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	port := crud.NewCRUDPort(repo)
	item := func(product string, price any) map[string]any {
		return map[string]any{"product_id": product, "price": price}
	}
	ok := map[string]any{
		"company_id": "c1", "currency": "egp", "effective_from": "2026-10-01", "effective_to": "2026-10-31",
		"items": []any{item("p1", 80.0), map[string]any{"product_id": "p2", "price": 10.0,
			"tiers": []any{map[string]any{"min_quantity": 10.0, "price": 9.0}}}},
	}
	if err := validatePriceListRecord(ctx, port, ok); err != nil {
		t.Fatalf("a valid list was refused: %v", err)
	}
	// Items kept under raw_payload are read as pricing reads them.
	if err := validatePriceListRecord(ctx, port, map[string]any{"raw_payload": map[string]any{"items": []any{item("p1", 0.0)}}}); err == nil {
		t.Fatal("a zero price under raw_payload.items was accepted")
	}
	for name, row := range map[string]map[string]any{
		"ends before it starts": {"effective_from": "2026-10-31", "effective_to": "2026-10-01"},
		"another currency":      {"company_id": "c1", "currency": "USD"},
		"no product":            {"items": []any{item("", 5.0)}},
		"zero price":            {"items": []any{item("p1", 0.0)}},
		"negative price":        {"items": []any{item("p1", -4.0)}},
		"same product twice":    {"items": []any{item("p1", 5.0), item("p1", 6.0)}},
		"negative min quantity": {"items": []any{map[string]any{"product_id": "p1", "price": 5.0, "min_quantity": -1.0}}},
		"tier without a price":  {"items": []any{map[string]any{"product_id": "p1", "price": 5.0, "tiers": []any{map[string]any{"min_quantity": 10.0}}}}},
	} {
		if err := validatePriceListRecord(ctx, port, row); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// One row per product and variant: two variants of a product are two rows.
	variants := map[string]any{"items": []any{
		map[string]any{"product_id": "p1", "variant_id": "v1", "price": 5.0},
		map[string]any{"product_id": "p1", "variant_id": "v2", "price": 6.0},
	}}
	if err := validatePriceListRecord(ctx, port, variants); err != nil {
		t.Fatalf("two variants of one product were refused: %v", err)
	}
}
