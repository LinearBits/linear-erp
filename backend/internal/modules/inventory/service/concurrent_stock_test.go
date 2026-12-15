package service_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	_ "github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		panic(err)
	}

	for _, m := range host.Manifests() {
		for _, e := range m.Entities {
			entityregistry.Register(entityregistry.EntityDefinition{Name: e.Name, TableName: e.Table})

			// Map manifest PolicyFlags back to entitypolicy.Behavior
			behavior := entitypolicy.Behavior{
				TenantScoped:     e.PolicyFlags&pluginkit.FlagTenantScoped != 0,
				CompanyScoped:    e.PolicyFlags&pluginkit.FlagCompanyScoped != 0,
				Global:           e.PolicyFlags&pluginkit.FlagGlobal != 0,
				Archivable:       e.PolicyFlags&pluginkit.FlagArchivable != 0,
				SoftDeletable:    e.PolicyFlags&pluginkit.FlagSoftDeletable != 0,
				Voidable:         e.PolicyFlags&pluginkit.FlagVoidable != 0,
				DefaultActive:    e.PolicyFlags&pluginkit.FlagDefaultActive != 0,
				RestrictedFields: e.RestrictedFields,
			}
			entitypolicy.Register(e.Name, behavior)
		}
	}
}

// Fixed fixture ids: tenant_id columns are uuid, so every id is uuid-shaped.
const (
	concurrentStockTenantID       = "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b01"
	concurrentStockCompanyID      = "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b02"
	concurrentStockWarehouseID    = "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b03"
	concurrentStockProductID      = "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b04"
	concurrentStockMixedProductID = "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b05"
)

func TestConcurrentStockAccess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping concurrent stock test in short mode")
	}

	t.Run("atomicStockUpdate under concurrent load preserves correctness", func(t *testing.T) {
		dbURL := getIntegrationDBURL(t)
		if dbURL == "" {
			t.Skip("set INTEGRATION_DATABASE_URL to run concurrent stock test")
		}

		productID := concurrentStockProductID
		warehouseID := concurrentStockWarehouseID
		tenantID := concurrentStockTenantID
		companyID := concurrentStockCompanyID

		baseCtx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  tenantID,
			CompanyID: companyID,
			UserID:    "concurrent-stock-test",
			Role:      "tenant_admin",
		})
		ctx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
		defer cancel()

		db := testutil.OpenIntegrationPool(t, context.Background())

		entityRepo := repository.NewPostgresEntityRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		svc := inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(entityRepo),
			Registry: func() pluginkit.ServiceRegistry {
				r := pluginkit.NewServiceRegistry()
				inventoryservice.RegisterInventoryTestCapabilities(r, crud.NewCRUDPort(entityRepo))
				return r
			}(),
			DB:       db,
			EventBus: eventBus,
			TxMgr:    txMgr,
		}))

		ensureConcurrentStockFixtures(ctx, t, db, tenantID, companyID, productID, warehouseID)
		resetConcurrentStockTestRows(ctx, t, db, productID, warehouseID)

		// Seed initial stock level
		_, _ = entityRepo.Create(ctx, "StockLevel", map[string]any{
			"id":                 "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b06",
			"tenant_id":          tenantID,
			"company_id":         companyID,
			"product_id":         productID,
			"warehouse_id":       warehouseID,
			"quantity_on_hand":   100,
			"quantity_available": 100,
			"quantity_reserved":  0,
		})

		concurrency := 20
		var wg sync.WaitGroup
		var errCount atomic.Int32

		for i := 0; i < concurrency; i++ {
			wg.Add(1)
			go func(n int, delta float64) {
				defer wg.Done()
				req := types.AtomicStockUpdateRequest{
					Items: []types.StockUpdateItem{
						{
							ProductID:      productID,
							WarehouseID:    warehouseID,
							QuantityChange: delta,
							MovementType:   "adjustment",
							Reason:         "concurrent test",
							ReferenceID:    fmt.Sprintf("adj-c-%d", n),
						},
					},
				}
				_, err := svc.AtomicStockUpdate(ctx, req)
				if err != nil {
					errCount.Add(1)
				}
			}(i, 1)
		}

		wg.Wait()

		if errCount.Load() > 0 {
			t.Logf("some updates failed: %d of %d", errCount.Load(), concurrency)
		}

		level, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: productID, WarehouseID: warehouseID})
		if err != nil {
			t.Fatalf("get stock level: %v", err)
		}

		onHand := level.QuantityOnHand
		expected := 100 + float64(concurrency)
		if onHand != expected {
			t.Errorf(
				"expected quantity_on_hand %v after %d concurrent +1 updates, got %v",
				expected,
				concurrency,
				onHand,
			)
		}
	})

	t.Run("concurrent mixed increments and decrements", func(t *testing.T) {
		dbURL := getIntegrationDBURL(t)
		if dbURL == "" {
			t.Skip("set INTEGRATION_DATABASE_URL to run concurrent stock test")
		}

		productID := concurrentStockMixedProductID
		warehouseID := concurrentStockWarehouseID
		tenantID := concurrentStockTenantID
		companyID := concurrentStockCompanyID

		baseCtx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  tenantID,
			CompanyID: companyID,
			UserID:    "concurrent-stock-test",
			Role:      "tenant_admin",
		})
		ctx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
		defer cancel()

		db := testutil.OpenIntegrationPool(t, context.Background())

		entityRepo := repository.NewPostgresEntityRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		svc := inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(entityRepo),
			Registry: func() pluginkit.ServiceRegistry {
				r := pluginkit.NewServiceRegistry()
				inventoryservice.RegisterInventoryTestCapabilities(r, crud.NewCRUDPort(entityRepo))
				return r
			}(),
			DB:       db,
			EventBus: eventBus,
			TxMgr:    txMgr,
		}))

		ensureConcurrentStockFixtures(ctx, t, db, tenantID, companyID, productID, warehouseID)
		resetConcurrentStockTestRows(ctx, t, db, productID, warehouseID)

		_, _ = entityRepo.Create(ctx, "StockLevel", map[string]any{
			"id":                 "7c1f3a52-0d4e-4b8a-9f61-2e5d8c0a1b07",
			"tenant_id":          tenantID,
			"company_id":         companyID,
			"product_id":         productID,
			"warehouse_id":       warehouseID,
			"quantity_on_hand":   50,
			"quantity_available": 50,
			"quantity_reserved":  0,
		})

		var wg sync.WaitGroup
		adds := 15
		subs := 10
		for i := 0; i < adds; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				_, _ = svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
					Items: []types.StockUpdateItem{
						{
							ProductID:      productID,
							WarehouseID:    warehouseID,
							QuantityChange: 2,
							MovementType:   "adjustment",
							Reason:         "add",
							ReferenceID:    fmt.Sprintf("adj-add-%d", n),
						},
					},
				})
			}(i)
		}
		for i := 0; i < subs; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				_, _ = svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
					Items: []types.StockUpdateItem{
						{
							ProductID:      productID,
							WarehouseID:    warehouseID,
							QuantityChange: -1,
							MovementType:   "adjustment",
							Reason:         "sub",
							ReferenceID:    fmt.Sprintf("adj-sub-%d", n),
						},
					},
				})
			}(i)
		}
		wg.Wait()

		level, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: productID, WarehouseID: warehouseID})
		if err != nil {
			t.Fatalf("get stock level: %v", err)
		}
		onHand := level.QuantityOnHand
		expected := 50 + float64(adds*2) - float64(subs)
		if onHand != expected {
			t.Errorf("expected %v, got %v", expected, onHand)
		}
	})
}

// resetConcurrentStockTestRows removes prior stock_levels / stock_movements for this test product
// so re-runs against a shared dev DB are deterministic.
func resetConcurrentStockTestRows(ctx context.Context, t *testing.T, db *pgxpool.Pool, productID, warehouseID string) {
	t.Helper()
	if _, err := db.Exec(ctx,
		`DELETE FROM stock_movements WHERE product_id = $1 AND (warehouse_id = $2 OR warehouse_id IS NULL)`,
		productID, warehouseID); err != nil {
		t.Fatalf("delete stock_movements: %v", err)
	}
	if _, err := db.Exec(ctx,
		`DELETE FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2`,
		productID, warehouseID); err != nil {
		t.Fatalf("delete stock_levels: %v", err)
	}
}

func ensureConcurrentStockFixtures(
	ctx context.Context,
	t *testing.T,
	db *pgxpool.Pool,
	tenantID, companyID, productID, warehouseID string,
) {
	t.Helper()
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		tenantID, "Concurrent Stock Test Tenant"); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD') ON CONFLICT (id) DO NOTHING`,
		companyID, tenantID, "Concurrent Stock Test Co"); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO NOTHING`,
		warehouseID, tenantID, companyID, "Concurrent WH"); err != nil {
		t.Fatalf("insert warehouse: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO NOTHING`,
		productID, tenantID, companyID, "Concurrent Product"); err != nil {
		t.Fatalf("insert product: %v", err)
	}
}

func getIntegrationDBURL(t *testing.T) string {
	t.Helper()
	return testutil.RequireIntegrationDB(t)
}
