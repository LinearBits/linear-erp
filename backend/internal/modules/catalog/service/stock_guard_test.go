package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// stockLevelsLookup answers ListStockLevels with the levels whose filtered
// field matches and whose on-hand is not zero.
type stockLevelsLookup struct {
	plugincaps.InventoryLookupPort
	levels []map[string]any
	seen   map[string]any
}

func (l *stockLevelsLookup) ListStockLevels(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	l.seen = filters
	var out []map[string]any
	for _, row := range l.levels {
		for _, key := range []string{"product_id", "product_variant_id"} {
			if want, ok := filters[key]; ok && row[key] == want && row["quantity_on_hand"] != 0.0 {
				out = append(out, row)
			}
		}
	}
	return out, int64(len(out)), nil
}

func TestRefuseWhileStocked(t *testing.T) {
	lookup := &stockLevelsLookup{levels: []map[string]any{
		{"product_id": "stocked", "product_variant_id": "v-stocked", "quantity_on_hand": 3.0},
		{"product_id": "empty", "product_variant_id": "v-empty", "quantity_on_hand": 0.0},
	}}
	svc := &DefaultService{inventoryLookup: lookup}
	ctx := context.Background()
	if err := svc.refuseWhileStocked(ctx, "product_id", "stocked", "product"); !apperr.IsConflict(err) {
		t.Fatalf("stocked product: want conflict, got %v", err)
	}
	if _, ok := lookup.seen["quantity_on_hand"]; !ok {
		t.Fatalf("the lookup must ask only for levels with stock: %v", lookup.seen)
	}
	if err := svc.refuseWhileStocked(ctx, "product_variant_id", "v-stocked", "variant"); !apperr.IsConflict(err) {
		t.Fatalf("stocked variant: want conflict, got %v", err)
	}
	for _, id := range []string{"empty", "never-stocked"} {
		if err := svc.refuseWhileStocked(ctx, "product_id", id, "product"); err != nil {
			t.Fatalf("%s product: want no error, got %v", id, err)
		}
	}
}

// A deleted product takes its variants with it, so their SKUs are free again.
func TestDeleteProductVariants(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("ProductVariant", map[string]any{"id": "v1", "product_id": "p1", "sku": "TEE-S"})
	mock.Seed("ProductVariant", map[string]any{"id": "v2", "product_id": "p1", "sku": "TEE-M"})
	mock.Seed("ProductVariant", map[string]any{"id": "v3", "product_id": "p2", "sku": "MUG-1"})
	repo := crud.NewCRUDPort(mock)
	svc := &DefaultService{repo: repo}
	ctx := context.Background()
	if err := svc.deleteProductVariants(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	left, _, err := repo.List(ctx, "ProductVariant", map[string]any{"__skip_total": true}, 10, 0)
	if err != nil || len(left) != 1 || left[0]["id"] != "v3" {
		t.Fatalf("variants left = %v, err=%v", left, err)
	}
}

// A product or variant a sale, purchase or stock move names is archived, not
// deleted.
func TestRefuseWhileUsed(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("SaleItem", map[string]any{"id": "s1", "product_id": "sold", "product_variant_id": "v-sold"})
	mock.Seed("PurchaseOrderItem", map[string]any{"id": "po1", "product_id": "ordered"})
	mock.Seed("StockMovement", map[string]any{"id": "m1", "product_id": "moved"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := context.Background()
	for _, id := range []string{"sold", "ordered", "moved"} {
		if err := svc.refuseWhileUsed(ctx, "product_id", id, "product"); !apperr.IsConflict(err) {
			t.Fatalf("%s product: want conflict, got %v", id, err)
		}
	}
	if err := svc.refuseWhileUsed(ctx, "product_variant_id", "v-sold", "variant"); !apperr.IsConflict(err) {
		t.Fatalf("sold variant: want conflict, got %v", err)
	}
	if err := svc.refuseWhileUsed(ctx, "product_id", "unused", "product"); err != nil {
		t.Fatalf("unused product: want no error, got %v", err)
	}
}
