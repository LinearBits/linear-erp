//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authmodule "github.com/LinearBits/linear-erp/internal/modules/auth"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	authfunctions "github.com/LinearBits/linear-erp/internal/modules/auth/functions"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/integfixtures"
)

func TestSaleProcessingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("create sale updates stock and creates receipt", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		userRepo := authrepo.NewUserRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		auditWriter := crud.NewRepoAuditWriter(entityRepo)
		crudPort := crud.NewCRUDPort(entityRepo)
		salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
			Config:   testutil.Config(),
			EventBus: eventBus,
			Audit:    auditWriter,
			TxMgr:    txMgr,
			DB:       db,
		})
		salesSvc := salesservice.NewService(salesDeps)
		registerIntegrationSalesPorts(salesDeps.Registry, db)
		invSvc := inventoryservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}),
		)
		salesDeps.Registry.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
		salesDeps.Registry.Register(plugincaps.CapPOSLookup, integrationPOSLookup(db, crudPort))
		catalogSvc := catalogservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: auditWriter}),
		)
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
			finrepo.NewRepository(db),
		)
		registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
		// A till sale is refused when the ledger can't book it, so the company
		// has the chart a provisioned company gets.
		if _, err := financeSvc.SeedChartOfAccounts(tenant.WithScope(ctx, tenant.Scope{
			TenantID: tenantID, CompanyID: companyID, UserID: "it-sale-user", Role: "tenant_admin",
		}), financetypes.SeedChartOfAccountsRequest{}); err != nil {
			t.Fatalf("seed chart: %v", err)
		}
		authSvc := authmodule.NewServices(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
				Config:   testutil.Config(),
				EventBus: eventBus,
				Audit:    auditWriter,
			}),
			userRepo,
		)

		registry := functions.NewRegistry()
		integfixtures.WireCheckoutCommands(registry, salesSvc)
		salesservice.RegisterFunctions(registry, salesSvc)
		inventoryservice.RegisterFunctions(registry, invSvc)
		financeservice.RegisterFunctions(registry, financeSvc)
		catalogservice.RegisterFunctions(registry, catalogSvc)
		systemSvc := systemservice.NewService(httpTestDeps(crudPort), authcapabilities.NewAuthServicePort(authSvc.Users, authSvc.Credentials), nil)
		systemservice.RegisterFunctions(registry, systemSvc)
		authfunctions.RegisterFunctions(registry, authSvc.FunctionDeps())

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-sale-user", "tenant_admin")(
			fh.Routes(),
		)

		// A service (track_inventory = false) sells without holding stock.
		serviceID := uuid.NewString()
		if _, err := db.Exec(ctx, `
			INSERT INTO products (id, tenant_id, company_id, name, price, sku, track_inventory)
			VALUES ($1, $2, $3, 'Gift wrapping', 5, $4, false)`,
			serviceID, tenantID, companyID, "SVC-"+serviceID[:8]); err != nil {
			t.Fatalf("seed service product: %v", err)
		}

		payload := map[string]any{
			"customer_id":  testutil.SaleFixtureCustomerID,
			"register_id":  testutil.SaleFixtureRegisterID,
			"session_id":   testutil.SaleFixtureSessionID,
			"tenant_id":    tenantID,
			"company_id":   companyID,
			"warehouse_id": testutil.SaleFixtureWarehouseID,
			"items": []map[string]any{
				{"product_id": testutil.SaleFixtureProductID, "quantity": 2, "unit_price": 10.00, "line_total": 20.00},
				{"product_id": serviceID, "quantity": 1, "unit_price": 5.00, "line_total": 5.00},
			},
			"payment_method":  "cash",
			"idempotency_key": "it-sale-flow-" + uuid.NewString(),
			"amount_received": 25.00,
			"subtotal":        25.00,
			"total":           25.00,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/processSaleTransaction", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Company-ID", companyID)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("processSaleTransaction response: %d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok || data == nil {
			t.Fatalf("expected data object in response, got keys %v", keysOf(resp))
		}
		if data["sale"] == nil {
			t.Fatalf("expected sale in response data; got keys %v", keysOf(data))
		}

		saleID, _ := data["sale_id"].(string)
		if saleID == "" {
			t.Fatalf("expected sale_id in response data")
		}

		scopedCtx := tenant.WithScope(ctx, tenant.Scope{
			TenantID:  tenantID,
			CompanyID: companyID,
			UserID:    "it-sale-user",
			Role:      "tenant_admin",
		})

		receipts, _, err := entityRepo.List(scopedCtx, "receipt", map[string]any{
			"sale_id":    saleID,
			"tenant_id":  tenantID,
			"company_id": companyID,
		}, 5, 0)
		if err != nil {
			t.Fatalf("list receipts for sale: %v", err)
		}
		if len(receipts) == 0 {
			t.Fatalf("expected receipt row for sale %s", saleID)
		}

		levels, _, err := entityRepo.List(scopedCtx, "StockLevel", map[string]any{
			"product_id":   testutil.SaleFixtureProductID,
			"warehouse_id": testutil.SaleFixtureWarehouseID,
			"tenant_id":    tenantID,
			"company_id":   companyID,
		}, 1, 0)
		if err != nil {
			t.Fatalf("list stock levels: %v", err)
		}
		if len(levels) == 0 {
			t.Fatalf("expected stock level for prod-1")
		}
		qty, _ := levels[0]["quantity_on_hand"].(float64)
		if qty != 98 {
			t.Fatalf("quantity_on_hand = %v, want 98 after selling 2 units", levels[0]["quantity_on_hand"])
		}
		var serviceStockRows int
		if err := db.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM stock_levels WHERE product_id = $1)
			     + (SELECT count(*) FROM stock_movements WHERE product_id = $1)`, serviceID).Scan(&serviceStockRows); err != nil {
			t.Fatal(err)
		}
		if serviceStockRows != 0 {
			t.Fatalf("the service line wrote %d stock rows, want none", serviceStockRows)
		}
	})

	t.Run("processSaleTransaction rejects unknown product", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		userRepo := authrepo.NewUserRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		auditWriter := crud.NewRepoAuditWriter(entityRepo)
		crudPort := crud.NewCRUDPort(entityRepo)
		salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
			Config:   testutil.Config(),
			EventBus: eventBus,
			Audit:    auditWriter,
			TxMgr:    txMgr,
			DB:       db,
		})
		salesSvc := salesservice.NewService(salesDeps)
		registerIntegrationSalesPorts(salesDeps.Registry, db)
		invSvc := inventoryservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}),
		)
		catalogSvc := catalogservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: auditWriter}),
		)
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
			finrepo.NewRepository(db),
		)
		registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
		authSvc := authmodule.NewServices(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
				Config:   testutil.Config(),
				EventBus: eventBus,
				Audit:    auditWriter,
			}),
			userRepo,
		)

		registry := functions.NewRegistry()
		integfixtures.WireCheckoutCommands(registry, salesSvc)
		salesservice.RegisterFunctions(registry, salesSvc)
		inventoryservice.RegisterFunctions(registry, invSvc)
		financeservice.RegisterFunctions(registry, financeSvc)
		catalogservice.RegisterFunctions(registry, catalogSvc)
		systemSvc := systemservice.NewService(httpTestDeps(crudPort), authcapabilities.NewAuthServicePort(authSvc.Users, authSvc.Credentials), nil)
		systemservice.RegisterFunctions(registry, systemSvc)
		authfunctions.RegisterFunctions(registry, authSvc.FunctionDeps())

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-sale-user", "tenant_admin")(
			fh.Routes(),
		)

		payload := map[string]any{
			"customer_id":  testutil.SaleFixtureCustomerID,
			"register_id":  testutil.SaleFixtureRegisterID,
			"tenant_id":    tenantID,
			"company_id":   companyID,
			"warehouse_id": testutil.SaleFixtureWarehouseID,
			"items": []map[string]any{
				{
					"product_id": "c1000001-0001-4001-8001-000000009999",
					"quantity":   1,
					"unit_price": 10.00,
					"line_total": 10.00,
				},
			},
			"payment_method":  "cash",
			"amount_received": 10.00,
			"subtotal":        10.00,
			"total":           10.00,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/processSaleTransaction", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Company-ID", companyID)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "processSaleTransaction with unknown product")
	})

	t.Run("processSaleTransaction rejects quantity exceeding stock", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		userRepo := authrepo.NewUserRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		auditWriter := crud.NewRepoAuditWriter(entityRepo)
		crudPort := crud.NewCRUDPort(entityRepo)
		salesDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
			Config:   testutil.Config(),
			EventBus: eventBus,
			Audit:    auditWriter,
			TxMgr:    txMgr,
			DB:       db,
		})
		salesSvc := salesservice.NewService(salesDeps)
		registerIntegrationSalesPorts(salesDeps.Registry, db)
		invSvc := inventoryservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db}),
		)
		catalogSvc := catalogservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: auditWriter}),
		)
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
			finrepo.NewRepository(db),
		)
		registerIntegrationFinancePosting(salesDeps.Registry, financeSvc, crudPort, db, txMgr)
		authSvc := authmodule.NewServices(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
				Config:   testutil.Config(),
				EventBus: eventBus,
				Audit:    auditWriter,
			}),
			userRepo,
		)

		registry := functions.NewRegistry()
		integfixtures.WireCheckoutCommands(registry, salesSvc)
		salesservice.RegisterFunctions(registry, salesSvc)
		inventoryservice.RegisterFunctions(registry, invSvc)
		financeservice.RegisterFunctions(registry, financeSvc)
		catalogservice.RegisterFunctions(registry, catalogSvc)
		systemSvc := systemservice.NewService(httpTestDeps(crudPort), authcapabilities.NewAuthServicePort(authSvc.Users, authSvc.Credentials), nil)
		systemservice.RegisterFunctions(registry, systemSvc)
		authfunctions.RegisterFunctions(registry, authSvc.FunctionDeps())

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}

		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-sale-user", "tenant_admin")(
			fh.Routes(),
		)

		payload := map[string]any{
			"customer_id":  testutil.SaleFixtureCustomerID,
			"register_id":  testutil.SaleFixtureRegisterID,
			"tenant_id":    tenantID,
			"company_id":   companyID,
			"warehouse_id": testutil.SaleFixtureWarehouseID,
			"items": []map[string]any{
				{"product_id": testutil.SaleFixtureProductID, "quantity": 101, "unit_price": 10.00, "line_total": 1010.00},
			},
			"payment_method":  "cash",
			"amount_received": 1010.00,
			"subtotal":        1010.00,
			"total":           1010.00,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/processSaleTransaction", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Company-ID", companyID)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "processSaleTransaction exceeding stock")
	})
}

func keysOf(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
