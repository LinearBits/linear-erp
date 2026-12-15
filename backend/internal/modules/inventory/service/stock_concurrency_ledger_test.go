package service_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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

// Concurrent stock writes keep the ledger exact: every applied change records
// exactly one movement, the stock row equals its opening quantity plus the sum
// of its movements, no update is lost, and a product that may not go negative
// sells exactly what it holds when many tills race for the last units.
func TestConcurrentStockLedgerStaysExact(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping concurrent stock test in short mode")
	}
	if getIntegrationDBURL(t) == "" {
		t.Skip("set INTEGRATION_DATABASE_URL to run concurrent stock test")
	}
	pool := testutil.OpenIntegrationPool(t, context.Background())

	setup := func(t *testing.T) ledgerFixture { return newLedgerFixture(t, pool) }
	move := func(f ledgerFixture, ref string, delta float64) error {
		_, err := f.svc.AtomicStockUpdate(f.ctx, types.AtomicStockUpdateRequest{
			MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: ref,
			Items: []types.StockUpdateItem{{ProductID: f.productID, WarehouseID: f.warehouse, QuantityChange: delta}},
		})
		return err
	}
	race := func(n int, fn func(i int) error) (ok, failed int32, errs []error) {
		var wg sync.WaitGroup
		var okN, failN atomic.Int32
		var mu sync.Mutex
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := fn(i); err != nil {
					failN.Add(1)
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
					return
				}
				okN.Add(1)
			}()
		}
		wg.Wait()
		return okN.Load(), failN.Load(), errs
	}

	t.Run("the first movements of an item race to create its stock row", func(t *testing.T) {
		f := setup(t)
		ok, failed, errs := race(25, func(i int) error { return move(f, fmt.Sprintf("in-%d", i), 2) })
		if failed > 0 {
			t.Fatalf("%d of 25 concurrent first receipts failed: %v", failed, errs[0])
		}
		assertLedger(t, f.ctx, pool, f.productID, f.warehouse, 0, 50, int(ok))
	})

	t.Run("mixed increments and decrements lose no update", func(t *testing.T) {
		f := setup(t)
		if err := move(f, "opening", 40); err != nil {
			t.Fatal(err)
		}
		ok, failed, errs := race(40, func(i int) error {
			if i%2 == 0 {
				return move(f, fmt.Sprintf("in-%d", i), 3)
			}
			return move(f, fmt.Sprintf("out-%d", i), -1.5)
		})
		if failed > 0 {
			t.Fatalf("%d of 40 concurrent moves failed: %v", failed, errs[0])
		}
		assertLedger(t, f.ctx, pool, f.productID, f.warehouse, 0, 40+20*3-20*1.5, int(ok)+1)
	})

	t.Run("a product that may not go negative sells exactly its stock", func(t *testing.T) {
		f := setup(t)
		if _, err := pool.Exec(f.ctx, `UPDATE products SET allow_negative_stock = false WHERE id = $1`, f.productID); err != nil {
			t.Fatal(err)
		}
		if err := move(f, "opening", 5); err != nil {
			t.Fatal(err)
		}
		ok, failed, errs := race(12, func(i int) error { return move(f, fmt.Sprintf("sale-%d", i), -1) })
		if ok != 5 || failed != 7 {
			t.Fatalf("sold %d and refused %d of 12 single units with 5 on hand, want 5 and 7", ok, failed)
		}
		for _, err := range errs {
			if !apperr.IsBadRequest(err) && !apperr.IsConflict(err) {
				t.Fatalf("a refused sale failed with %v, want insufficient stock", err)
			}
		}
		assertLedger(t, f.ctx, pool, f.productID, f.warehouse, 0, 0, 6)
	})

	t.Run("a retried document moves stock once", func(t *testing.T) {
		f := setup(t)
		ok, failed, errs := race(10, func(int) error { return move(f, "same-adjustment", 4) })
		if failed > 0 {
			t.Fatalf("%d of 10 replays failed: %v", failed, errs[0])
		}
		if ok != 10 {
			t.Fatalf("replays succeeded %d times, want 10 (idempotent)", ok)
		}
		assertLedger(t, f.ctx, pool, f.productID, f.warehouse, 0, 4, 1)
	})
}

// ledgerFixture is a fresh tenant, company, warehouse and product with an
// inventory service on the integration database.
type ledgerFixture struct {
	ctx                  context.Context
	svc                  inventoryservice.Service
	productID, warehouse string
	tenantID, companyID  string
}

func newLedgerFixture(t *testing.T, pool *pgxpool.Pool) ledgerFixture {
	t.Helper()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	warehouseID, productID := uuid.NewString(), uuid.NewString()
	ctx, cancel := context.WithTimeout(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: "stock-ledger-test", Role: "tenant_admin",
	}), 60*time.Second)
	t.Cleanup(cancel)
	ensureConcurrentStockFixtures(ctx, t, pool, tenantID, companyID, productID, warehouseID)
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"event_outbox", "stock_count_items", "stock_counts", "stock_movements", "stock_levels", "products", "warehouses", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	repo := repository.NewPostgresEntityRepository(pool)
	registry := pluginkit.NewServiceRegistry()
	inventoryservice.RegisterInventoryTestCapabilities(registry, crud.NewCRUDPort(repo))
	svc := inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: registry, DB: pool,
		EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(pool),
	}))
	return ledgerFixture{ctx: ctx, svc: svc, productID: productID, warehouse: warehouseID, tenantID: tenantID, companyID: companyID}
}

// assertLedger checks the stock row against its movements: on hand is the
// opening quantity plus their sum, there is one movement per applied change,
// and available equals on hand (nothing is reserved here).
func assertLedger(t *testing.T, ctx context.Context, pool *pgxpool.Pool, productID, warehouseID string, opening, want float64, movements int) {
	t.Helper()
	var onHand, available float64
	var rows int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8, COALESCE(SUM(quantity_available), 0)::float8, COUNT(*)
		FROM stock_levels WHERE product_id = $1 AND warehouse_id = $2 AND deleted_at IS NULL`, productID, warehouseID).Scan(&onHand, &available, &rows); err != nil {
		t.Fatal(err)
	}
	var moved float64
	var count int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity), 0)::float8, COUNT(*)
		FROM stock_movements WHERE product_id = $1 AND warehouse_id = $2`, productID, warehouseID).Scan(&moved, &count); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("stock rows = %d, want exactly one", rows)
	}
	if onHand != want || available != want {
		t.Fatalf("on hand %v / available %v, want %v", onHand, available, want)
	}
	if opening+moved != onHand {
		t.Fatalf("on hand %v != opening %v + movements %v", onHand, opening, moved)
	}
	if count != movements {
		t.Fatalf("movements = %d, want %d (one per applied change)", count, movements)
	}
}
