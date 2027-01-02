package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTrackingIsForStockedGoodsAndOneKind(t *testing.T) {
	ctx := context.Background()
	svc := seededCatalogService()
	refused := func(step string, err error, want string) {
		t.Helper()
		if (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err = %v, want %q", step, err, want)
		}
	}
	const both, stocked = "not both", "kept in stock"
	refused("create with one", productOnCreate(ctx, map[string]any{"track_batches": true}), "")
	refused("create with both", productOnCreate(ctx, map[string]any{"track_batches": true, "track_serial_numbers": true}), both)
	refused("create a tracked service", productOnCreate(ctx, map[string]any{"track_batches": true, "product_type": "service"}), stocked)
	refused("create with a negative lead time", productOnCreate(ctx, map[string]any{"lead_time_days": -1}), "lead_time_days cannot be negative")
	refused("turn one on", svc.productOnUpdate(ctx, "p1", map[string]any{"track_batches": true}), "")
	refused("turn both on", svc.productOnUpdate(ctx, "p1", map[string]any{"track_batches": true, "track_serial_numbers": true}), both)
	refused("after stock moved", svc.productOnUpdate(ctx, "p2", map[string]any{"track_serial_numbers": true}), "Serial number tracking cannot change once")

	tracked := map[string]any{"track_batches": true, "track_inventory": true}
	refused("stop keeping a tracked product in stock", guardProductTracking(tracked, map[string]any{"track_inventory": false}), stocked)
	// Rows saved before the rule can still be edited.
	refused("edit a row with both", guardProductTracking(map[string]any{"track_batches": true, "track_serial_numbers": true}, map[string]any{"track_batches": true}), "")

	refused("variant tracked", svc.variantOnUpdate(ctx, "v2", map[string]any{"track_serial_numbers": true}), "")
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "track_batches": true})
	mock.Seed("Product", map[string]any{"id": "p2", "product_type": "service"})
	svc = &DefaultService{repo: crud.NewCRUDPort(mock)}
	variant := func(product string) error {
		return svc.guardVariantTracking(ctx, nil, map[string]any{"product_id": product, "track_serial_numbers": true})
	}
	refused("variant tracked the other way than its product", variant("p1"), both)
	refused("variant of a service", variant("p2"), stocked)

	refused("service with explicit track_inventory", productOnCreate(ctx, map[string]any{"product_type": "service", "track_inventory": true}), stocked)

	mock2 := testutil.NewMockEntityRepository()
	mock2.Seed("Product", map[string]any{"id": "p-parent", "company_id": "c1", "track_inventory": true})
	mock2.Seed("Product", map[string]any{"id": "p-batch", "company_id": "c1", "track_batches": true})
	mock2.Seed("ProductVariant", map[string]any{"id": "v-ser", "company_id": "c1", "product_id": "p-parent", "track_serial_numbers": true})
	svc2 := &DefaultService{repo: crud.NewCRUDPort(mock2)}
	refused("parent conflicting with child variant tracking", svc2.productOnUpdate(ctx, "p-parent", map[string]any{"track_batches": true}), both)
	refused("move serial variant onto batch product", svc2.variantOnUpdate(ctx, "v-ser", map[string]any{"product_id": "p-batch"}), both)
}
