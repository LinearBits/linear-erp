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
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A warehouse that still holds stock cannot be archived, deactivated or
// deleted (its stock could no longer be sold, moved or counted); once the
// stock is out it can be archived. The stock
// movements carry the names the movement list is searched by.
func TestWarehouseWithStockCannotBeArchived(t *testing.T) {
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	warehouseID, productID := uuid.NewString(), uuid.NewString()
	ctx, cancel := context.WithTimeout(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: "warehouse-archive-test", Role: "tenant_admin",
	}), 30*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, context.Background())
	ensureConcurrentStockFixtures(ctx, t, pool, tenantID, companyID, productID, warehouseID)
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"entity_revisions", "event_outbox", "stock_movements", "stock_levels", "products", "warehouses", "companies"} {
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
	move := func(reference, number string, quantity float64) {
		t.Helper()
		if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
			MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: reference, ReferenceNumber: number,
			Items: []types.StockUpdateItem{{ProductID: productID, WarehouseID: warehouseID, QuantityChange: quantity}},
		}); err != nil {
			t.Fatalf("move %v: %v", quantity, err)
		}
	}
	archived := func() bool {
		t.Helper()
		var is bool
		if err := pool.QueryRow(ctx, `SELECT archived FROM warehouses WHERE id = $1`, warehouseID).Scan(&is); err != nil {
			t.Fatal(err)
		}
		return is
	}

	move("adj-in", "ADJ-0001", 3)
	var productName, warehouseName, number string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(product_name, ''), COALESCE(warehouse_name, ''), COALESCE(reference_number, '')
		FROM stock_movements WHERE tenant_id = $1 AND reference_id = 'adj-in'`, tenantID).Scan(&productName, &warehouseName, &number); err != nil {
		t.Fatal(err)
	}
	if productName != "Concurrent Product" || warehouseName != "Concurrent WH" || number != "ADJ-0001" {
		t.Fatalf("movement names = %q / %q / %q", productName, warehouseName, number)
	}

	if _, err := svc.Warehouses().Archive(ctx, warehouseID); !apperr.IsConflict(err) {
		t.Fatalf("archive with 3 on hand = %v, want conflict", err)
	}
	if archived() {
		t.Fatal("the refused archive was not rolled back")
	}
	// Deactivating or deleting it would strand the stock the same way.
	if _, err := pool.Exec(ctx, `UPDATE warehouses SET code = 'WH-T' WHERE id = $1`, warehouseID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Warehouses().Update(ctx, warehouseID, map[string]any{"is_active": false}); !apperr.IsConflict(err) {
		t.Fatalf("deactivate with 3 on hand = %v, want conflict", err)
	}
	if err := svc.Warehouses().Delete(ctx, warehouseID); !apperr.IsConflict(err) {
		t.Fatalf("delete with 3 on hand = %v, want conflict", err)
	}

	move("adj-out", "ADJ-0002", -3)
	if _, err := svc.Warehouses().Archive(ctx, warehouseID); err != nil {
		t.Fatalf("archive of an empty warehouse: %v", err)
	}
	if !archived() {
		t.Fatal("the empty warehouse was not archived")
	}
}
