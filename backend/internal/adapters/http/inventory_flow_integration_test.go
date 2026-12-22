//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// inventoryFlow serves the inventory functions over HTTP against the
// integration database, with the inventory fixtures seeded (50 on hand).
type inventoryFlow struct {
	t         *testing.T
	ctx       context.Context
	db        *pgxpool.Pool
	handler   http.Handler
	svc       inventoryservice.Service
	companyID string
	tenantID  string
}

func newInventoryFlow(t *testing.T) (*inventoryFlow, func()) {
	t.Helper()
	db, ctx, cancel := openFlowIntegrationDB(t)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedInventoryFixtures(ctx, t, db, tenantID, companyID)

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	invDeps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: newIntegrationRegistryWithoutFinance(crudPort),
		Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db})
	invSvc := inventoryservice.NewService(invDeps)
	financeRepo := finrepo.NewRepository(db)
	financeSvc := financeservice.NewService(invDeps, financeRepo)
	invDeps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(financeSvc, crudPort))
	invDeps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(financeSvc, financeRepo, crudPort, nil))
	// The standard chart maps the posting accounts stock movements post to.
	adminCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-inv-user", Role: "tenant_admin"})
	if _, err := financeSvc.SeedChartOfAccounts(adminCtx, financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatalf("load the standard chart: %v", err)
	}
	registry := functions.NewRegistry()
	inventoryservice.RegisterFunctions(registry, invSvc)
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo:     entityRepo,
		Registry: registry,
		Authz:    permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-inv-user", "tenant_admin")(fh.Routes())
	return &inventoryFlow{t: t, ctx: ctx, db: db, handler: handler, svc: invSvc, tenantID: tenantID, companyID: companyID}, cancel
}

func (f *inventoryFlow) call(name string, payload map[string]any) *httptest.ResponseRecorder {
	f.t.Helper()
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/"+name, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Company-ID", f.companyID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func (f *inventoryFlow) mustCall(name string, payload map[string]any) map[string]any {
	f.t.Helper()
	rec := f.call(name, payload)
	if rec.Code != http.StatusOK {
		f.t.Fatalf("%s: %d body=%s", name, rec.Code, rec.Body.String())
	}
	var resp struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		f.t.Fatalf("%s: decode: %v", name, err)
	}
	return resp.Data
}

func (f *inventoryFlow) onHand(productID, warehouseID string) float64 {
	f.t.Helper()
	var qty float64
	err := f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(quantity_on_hand), 0)::float8 FROM stock_levels
		WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND warehouse_id = $4 AND deleted_at IS NULL`,
		f.tenantID, f.companyID, productID, warehouseID).Scan(&qty)
	if err != nil {
		f.t.Fatalf("read on-hand: %v", err)
	}
	return qty
}

// move is the stock mutation documents run in-process (sales, receipts,
// returns); no HTTP function exposes it.
func (f *inventoryFlow) move(movementType, ref, productID, variantID string, delta float64) error {
	f.t.Helper()
	ctx := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-inv-user", Role: "tenant_admin"})
	_, err := f.svc.AtomicStockUpdate(ctx, inventorytypes.AtomicStockUpdateRequest{
		MovementType: movementType, ReferenceType: "integration_test", ReferenceID: ref,
		Items: []inventorytypes.StockUpdateItem{{
			ProductID: productID, VariantID: variantID, WarehouseID: testutil.InventoryWarehouseID, QuantityChange: delta,
		}},
	})
	return err
}

func (f *inventoryFlow) mustMove(movementType, ref, productID, variantID string, delta float64) {
	f.t.Helper()
	if err := f.move(movementType, ref, productID, variantID, delta); err != nil {
		f.t.Fatalf("%s %v of %s: %v", movementType, delta, productID, err)
	}
}

func TestInventoryMovementHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("a document moves stock once per reference", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		ref := uuid.NewString()
		f.mustMove("goods_receipt", ref, testutil.InventoryProductID, "", 10)
		// The retry of the same document applies nothing.
		f.mustMove("goods_receipt", ref, testutil.InventoryProductID, "", 10)
		if got := f.onHand(testutil.InventoryProductID, testutil.InventoryWarehouseID); got != 60 {
			t.Fatalf("quantity_on_hand = %v, want 60 after one +10 from 50", got)
		}
	})

	t.Run("an unknown movement type is refused", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		if err := f.move("correction", uuid.NewString(), testutil.InventoryProductID, "", 5); err == nil {
			t.Fatal("unknown movement type accepted")
		}
		if got := f.onHand(testutil.InventoryProductID, testutil.InventoryWarehouseID); got != 50 {
			t.Fatalf("quantity_on_hand = %v, want 50", got)
		}
	})

	t.Run("a sale below zero is refused and moves nothing", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		if err := f.move("sale", uuid.NewString(), testutil.InventoryProductID, "", -100); err == nil {
			t.Fatal("sale below zero accepted")
		}
		if got := f.onHand(testutil.InventoryProductID, testutil.InventoryWarehouseID); got != 50 {
			t.Fatalf("quantity_on_hand = %v, want 50", got)
		}
	})

	t.Run("a missing product is refused", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		if err := f.move("sale", uuid.NewString(), "c1000002-0002-4002-8002-000000009999", "", -1); err == nil {
			t.Fatal("missing product accepted")
		}
	})

	t.Run("a product with variants holds stock per variant", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		productID, red, blue := uuid.NewString(), uuid.NewString(), uuid.NewString()
		if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, allow_negative_stock)
			VALUES ($1, $2, $3, 'IT Shirt', 5.00, $4, false)`, productID, f.tenantID, f.companyID, "SHIRT-"+productID[:8]); err != nil {
			t.Fatalf("seed product: %v", err)
		}
		for _, v := range []string{red, blue} {
			if _, err := f.db.Exec(f.ctx, `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, allow_negative_stock)
				VALUES ($1, $2, $3, $4, 'IT Shirt variant', $5, false)`, v, f.tenantID, f.companyID, productID, "SHIRT-"+v[:8]); err != nil {
				t.Fatalf("seed variant: %v", err)
			}
		}
		if err := f.move("goods_receipt", uuid.NewString(), productID, "", 5); err == nil {
			t.Fatal("a line without its variant moved stock")
		}
		f.mustMove("goods_receipt", uuid.NewString(), productID, red, 5)
		f.mustMove("goods_receipt", uuid.NewString(), productID, blue, 2)
		f.mustMove("sale", uuid.NewString(), productID, red, -3)
		if err := f.move("sale", uuid.NewString(), productID, blue, -3); err == nil {
			t.Fatal("sold 3 of 2 blue")
		}
		rows, err := f.db.Query(f.ctx, `SELECT COALESCE(product_variant_id, ''), quantity_on_hand::float8 FROM stock_levels
			WHERE tenant_id = $1 AND company_id = $2 AND product_id = $3 AND deleted_at IS NULL`, f.tenantID, f.companyID, productID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]float64{}
		for rows.Next() {
			var variant string
			var qty float64
			if err := rows.Scan(&variant, &qty); err != nil {
				t.Fatal(err)
			}
			got[variant] = qty
		}
		if len(got) != 2 || got[red] != 2 || got[blue] != 2 {
			t.Fatalf("stock rows = %v, want red 2 and blue 2 only", got)
		}
	})

	t.Run("a sale leaves at the average cost and the COGS report sums it", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		if _, err := f.db.Exec(f.ctx, `UPDATE products SET cost_price = 4 WHERE id = $1`, testutil.MovementProductID); err != nil {
			t.Fatalf("set cost: %v", err)
		}
		if _, err := f.db.Exec(f.ctx, `DELETE FROM stock_movements WHERE product_id = $1`, testutil.MovementProductID); err != nil {
			t.Fatalf("reset movements: %v", err)
		}
		// Opening stock of 10 at the product cost, then 3 sold.
		f.mustCall("adjustStock", map[string]any{
			"product_id": testutil.MovementProductID, "warehouse_id": testutil.InventoryWarehouseID,
			"adjustment_type": "found", "quantity": 10, "reason": "integration test",
		})
		f.mustMove("sale", uuid.NewString(), testutil.MovementProductID, "", -3)
		report := f.mustCall("getCOGSReport", map[string]any{})
		rows, _ := report["rows"].([]any)
		var found map[string]any
		for _, r := range rows {
			if row, _ := r.(map[string]any); row["product_id"] == testutil.MovementProductID {
				found = row
			}
		}
		if found == nil || found["units_sold"] != 3.0 || found["cogs"] != 12.0 {
			t.Fatalf("COGS row = %v (rows %v)", found, rows)
		}
	})

	t.Run("a transfer ships and is received through its functions", func(t *testing.T) {
		f, done := newInventoryFlow(t)
		defer done()
		dest := "c1000002-0002-4002-8002-000000000010"
		if _, err := f.db.Exec(f.ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'IT Transfer Destination')
			ON CONFLICT (id) DO NOTHING`, dest, f.tenantID, f.companyID); err != nil {
			t.Fatalf("seed destination warehouse: %v", err)
		}
		before := f.onHand(testutil.InventoryProductID, dest)

		assertFlowHTTPFailure(t, f.call("createStockTransfer", map[string]any{
			"from_warehouse_id": testutil.InventoryWarehouseID, "to_warehouse_id": dest,
			"items": []map[string]any{{"product_id": testutil.InventoryProductID, "quantity": 51}},
		}), "transfer more than on hand")

		created := f.mustCall("createStockTransfer", map[string]any{
			"from_warehouse_id": testutil.InventoryWarehouseID, "to_warehouse_id": dest,
			"items": []map[string]any{{"product_id": testutil.InventoryProductID, "quantity": 3}},
		})
		id, _ := created["transfer_id"].(string)
		if id == "" || created["status"] != "draft" {
			t.Fatalf("created = %v", created)
		}
		f.mustCall("shipStockTransfer", map[string]any{"transfer_id": id})
		assertFlowHTTPFailure(t, f.call("shipStockTransfer", map[string]any{"transfer_id": id}), "ship twice")
		if got := f.onHand(testutil.InventoryProductID, testutil.InventoryWarehouseID); got != 47 {
			t.Fatalf("source on-hand = %v, want 47", got)
		}
		f.mustCall("receiveStockTransfer", map[string]any{"transfer_id": id})
		if got := f.onHand(testutil.InventoryProductID, dest); got != before+3 {
			t.Fatalf("destination on-hand = %v, want %v", got, before+3)
		}
		assertFlowHTTPFailure(t, f.call("cancelStockTransfer", map[string]any{"transfer_id": id}), "cancel a received transfer")
	})
}
