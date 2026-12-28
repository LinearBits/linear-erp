//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// adjustStock with a variant moves that variant's stock row; a product with
// variants holds stock only per variant.
func TestAdjustStockMovesVariantStock(t *testing.T) {
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	warehouseID, productID, variantID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ctx, cancel := context.WithTimeout(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "tenant_admin",
	}), 30*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, context.Background())
	ensureConcurrentStockFixtures(ctx, t, pool, tenantID, companyID, productID, warehouseID)
	if _, err := pool.Exec(ctx, `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active)
		VALUES ($1, $2, $3, $4, 'M / Blue', 'TEE-M-BLUE', true)`, variantID, tenantID, companyID, productID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"stock_adjustments", "stock_movements", "stock_levels", "product_variants", "products", "warehouses", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(pool)
	registry := pluginkit.NewServiceRegistry()
	inventoryservice.RegisterInventoryTestCapabilities(registry, crud.NewCRUDPort(entityRepo))
	svc := inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityRepo), Registry: registry, DB: pool,
		EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(pool),
	}))

	variantOnHand := func() float64 {
		t.Helper()
		var q float64
		_ = pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand),0) FROM stock_levels
			WHERE tenant_id = $1 AND product_id = $2 AND product_variant_id = $3`, tenantID, productID, variantID).Scan(&q)
		return q
	}
	// The first adjustment creates the variant's row, the second moves it.
	for i, want := range []float64{5, 10} {
		if _, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
			ID: uuid.NewString(), TenantID: tenantID, CompanyID: companyID,
			ProductID: productID, VariantID: variantID, WarehouseID: warehouseID,
			AdjustmentType: "receive", Quantity: 5, Reason: "test",
		}); err != nil {
			t.Fatalf("adjustment %d: %v", i+1, err)
		}
		if got := variantOnHand(); got != want {
			t.Fatalf("after adjustment %d variant on hand = %v, want %v", i+1, got, want)
		}
		key := types.StockKey{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID}
		if level, err := svc.GetStockLevel(ctx, key); err != nil || level.QuantityOnHand != want {
			t.Fatalf("after adjustment %d variant level = %+v, err %v, want on hand %v", i+1, level, err, want)
		}
	}
}
