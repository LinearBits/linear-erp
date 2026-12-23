//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// seedLocationsRole inserts a real custom role with data_scope {"type":"locations"}
// and zero warehouses assigned, wired into authcore's policy loaders.
func seedLocationsRole(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID string, grants ...string) string {
	t.Helper()
	policies, custom := platformauth.GetRolePolicyLoaderForInvalidation(), platformauth.GetCustomRoleLoaderForInvalidation()
	platformauth.SetRolePolicyLoader(platformauth.NewRolePolicyLoader(platformauth.NewPoolDBTX(pool)))
	platformauth.SetCustomRoleLoader(platformauth.NewCustomRoleLoader(platformauth.NewPoolDBTX(pool)))
	t.Cleanup(func() {
		platformauth.SetRolePolicyLoader(policies)
		platformauth.SetCustomRoleLoader(custom)
	})
	id := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, base_role_type, is_system_role, data_scope, field_permissions)
		VALUES ($1, $2, $1, 'employee', false, '{"type":"locations"}', '{}')`, id, tenantID); err != nil {
		t.Fatal(err)
	}
	for _, grant := range grants {
		resource, action, _ := strings.Cut(grant, ":")
		if _, err := pool.Exec(ctx, `INSERT INTO role_permissions (id, tenant_id, role_id, resource, action, granted) VALUES ($1, $2, $3, $4, $5, true)`,
			uuid.NewString(), tenantID, id, resource, action); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

type registerBranchResolver struct {
	pool *pgxpool.Pool
}

func (r registerBranchResolver) RegisterWarehouse(ctx context.Context, tenantID, companyID, registerID string) (string, bool, error) {
	var wh string
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(warehouse_id, '') FROM registers WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`,
		tenantID, companyID, registerID).Scan(&wh)
	if err != nil {
		return "", false, err
	}
	return wh, true, nil
}

func (r registerBranchResolver) RegistersIn(ctx context.Context, tenantID, companyID string, warehouseIDs []string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM registers WHERE tenant_id = $1 AND company_id = $2 AND warehouse_id = ANY($3::text[]) AND deleted_at IS NULL`,
		tenantID, companyID, warehouseIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func TestRealAuthBranchScopeNegativeCoverage(t *testing.T) {
	f := newLayawayFixture(t, "RealBranchNeg")
	pool := f.db.(*pgxpool.Pool)
	whA := f.warehouse
	whB := f.create("Warehouse", map[string]any{"name": "Branch B", "code": "BR-B", "is_active": true})

	// Seed a real chosen-branches role with zero warehouses selected.
	emptyLocRole := seedLocationsRole(f.ctx, t, pool, f.tenantID,
		"stocklevel:view", "batch:view", "sale:view", "invoice:view", "pos:access", "pos:view", "product:view", "customer:view")

	realAuth := authztest.RealAuthorizationPort()
	baseDeps := f.deps
	realReg := pluginkit.NewServiceRegistry()
	realReg.Register(plugincaps.CapAuthorization, realAuth)
	realReg.Register(plugincaps.CapCatalogStockFacts, stockfacts.New(pool))
	realReg.Register(plugincaps.CapInventoryLookup, plugincaps.NewCRUDInventoryLookup(f.port))
	realReg.Register(plugincaps.CapOrderDeposits, f.finance)
	realReg.Register(plugincaps.CapFinanceReceivables, pluginkit.FinanceReceivablesFromRegistry(f.deps.Registry))
	realReg.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(f.port))
	if sl, err := pluginkit.Resolve[plugincaps.SalesLookupPort](f.scope, f.deps.Registry, plugincaps.CapSalesLookup); err == nil {
		realReg.Register(plugincaps.CapSalesLookup, sl)
	}
	baseDeps.Registry = realReg
	baseDeps.ReadPool = pool

	if holding, err := pluginkit.Resolve[plugincaps.DepositHoldingPort](f.scope, f.deps.Registry, plugincaps.CapDepositHolding); err == nil {
		realReg.Register(plugincaps.CapDepositHolding, holding)
	}

	catalogSvc := catalogservice.NewService(baseDeps)
	inventorySvc := inventoryservice.NewService(baseDeps)
	salesSvc := salesservice.NewService(baseDeps).(*salesservice.DefaultService)

	unrestricted := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-admin", Role: "tenant_admin"})
	heldWhA := tenant.WithScope(f.ctx, tenant.Scope{
		TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-wha", Role: "employee", RoleID: emptyLocRole,
		Held: tenant.Held([]string{whA}, nil),
	})
	noBranches := tenant.WithScope(f.ctx, tenant.Scope{
		TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-empty-loc", Role: "employee", RoleID: emptyLocRole,
	})

	t.Run("real authcore BranchLimit treats locations role with zero warehouses as limited empty", func(t *testing.T) {
		ids, limited := platformauth.BranchLimit(noBranches, "stocklevel", platformauth.ActionView)
		require.True(t, limited)
		require.Empty(t, ids)
	})

	// Seed a low-stock product (reorder_level = 10) with 3 units in whA and 7 in whB.
	productID := f.create("Product", map[string]any{
		"name": "Scoped Widget", "sku": "SW-" + uuid.NewString()[:8], "price": 10, "cost_price": 5,
		"track_inventory": true, "is_active": true, "reorder_level": 10, "min_stock_level": 10,
	})
	f.exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_reserved, quantity_available)
		VALUES ($1, $2, $3, $4, $5, 3, 0, 3), ($6, $2, $3, $4, $7, 7, 0, 7)`,
		uuid.NewString(), f.tenantID, f.companyID, productID, whA, uuid.NewString(), whB)

	t.Run("product quick stats restricts stock by real branch scope and returns zero for empty locations role", func(t *testing.T) {
		all, err := catalogSvc.GetProductQuickStats(unrestricted, productID)
		require.NoError(t, err)
		require.False(t, all.BranchesOnly)
		require.Equal(t, 10.0, all.TotalStock)

		onlyA, err := catalogSvc.GetProductQuickStats(heldWhA, productID)
		require.NoError(t, err)
		require.True(t, onlyA.BranchesOnly)
		require.Equal(t, 3.0, onlyA.TotalStock)

		none, err := catalogSvc.GetProductQuickStats(noBranches, productID)
		require.NoError(t, err)
		require.True(t, none.BranchesOnly)
		require.Equal(t, 0.0, none.TotalStock)
	})

	t.Run("low stock service call restricts items by real branch scope and returns empty for empty locations role", func(t *testing.T) {
		all, err := inventorySvc.GetLowStockItems(unrestricted, inventorytypes.GetLowStockItemsRequest{ProductIDs: []string{productID}, Limit: 20})
		require.NoError(t, err)
		require.Len(t, all.Items, 1)
		require.Equal(t, 10.0, all.Items[0].OnHand)
		require.Empty(t, all.Items[0].WarehouseID)

		onlyA, err := inventorySvc.GetLowStockItems(heldWhA, inventorytypes.GetLowStockItemsRequest{ProductIDs: []string{productID}, Limit: 20})
		require.NoError(t, err)
		require.Len(t, onlyA.Items, 1)
		require.Equal(t, 3.0, onlyA.Items[0].OnHand)
		require.Empty(t, onlyA.Items[0].WarehouseID)

		none, err := inventorySvc.GetLowStockItems(noBranches, inventorytypes.GetLowStockItemsRequest{ProductIDs: []string{productID}, Limit: 20})
		require.NoError(t, err)
		require.Empty(t, none.Items)
	})

	// Seed a batch with 3 units placed in whA and 7 in whB.
	batchID := uuid.NewString()
	f.exec(`INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity, status)
		VALUES ($1, $2, $3, $4, 'B-SCOPE-1', 10, 'active')`, batchID, f.tenantID, f.companyID, productID)
	f.exec(`INSERT INTO batch_stock (id, tenant_id, company_id, batch_id, warehouse_id, quantity)
		VALUES ($1, $2, $3, $4, $5, 3), ($6, $2, $3, $4, $7, 7)`,
		uuid.NewString(), f.tenantID, f.companyID, batchID, whA, uuid.NewString(), whB)

	t.Run("batch places restricts places by real branch scope and returns empty for empty locations role", func(t *testing.T) {
		all, err := inventorySvc.ListBatchStock(unrestricted, inventorytypes.ListBatchStockRequest{BatchIDs: []string{batchID}})
		require.NoError(t, err)
		require.Len(t, all.Places, 2)

		onlyA, err := inventorySvc.ListBatchStock(heldWhA, inventorytypes.ListBatchStockRequest{BatchIDs: []string{batchID}})
		require.NoError(t, err)
		require.Len(t, onlyA.Places, 1)
		require.Equal(t, whA, onlyA.Places[0].WarehouseID)

		none, err := inventorySvc.ListBatchStock(noBranches, inventorytypes.ListBatchStockRequest{BatchIDs: []string{batchID}})
		require.NoError(t, err)
		require.Empty(t, none.Places)
	})

	t.Run("customer statement is refused for branch-limited and empty locations roles", func(t *testing.T) {
		st, err := salesSvc.GetCustomerStatement(unrestricted, salesservice.CustomerStatementRequest{CustomerID: f.customer})
		require.NoError(t, err)
		require.NotNil(t, st)

		_, err = salesSvc.GetCustomerStatement(heldWhA, salesservice.CustomerStatementRequest{CustomerID: f.customer})
		require.True(t, apperr.IsForbidden(err), "heldWhA expected forbidden, got %v", err)

		_, err = salesSvc.GetCustomerStatement(noBranches, salesservice.CustomerStatementRequest{CustomerID: f.customer})
		require.True(t, apperr.IsForbidden(err), "noBranches expected forbidden, got %v", err)
	})

	// Seed two registers (whA and whB) and one sale per register.
	regA := f.register
	regB := uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till B', 'open')`,
		regB, f.tenantID, f.companyID, whB)
	saleA, saleB := uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, customer_id, status, currency, subtotal, total)
		VALUES ($1, $3, $4, $5, $7, 'completed', 'USD', 25, 25), ($2, $3, $4, $6, $7, 'completed', 'USD', 30, 30)`,
		saleA, saleB, f.tenantID, f.companyID, regA, regB, f.customer)

	platformauth.SetBranchRegisters(func(context.Context) (plugincaps.POSRegistersPort, error) {
		return registerBranchResolver{pool: pool}, nil
	})
	t.Cleanup(func() { platformauth.SetBranchRegisters(nil) })

	t.Run("recent sales restricts rows by real branch scope and returns empty for empty locations role", func(t *testing.T) {
		all, err := salesSvc.GetRecentSales(unrestricted, salestypes.GetRecentSalesRequest{Limit: 20})
		require.NoError(t, err)
		var allIDs []string
		for _, s := range all.Sales {
			allIDs = append(allIDs, s.ID)
		}
		require.ElementsMatch(t, []string{saleA, saleB}, allIDs)

		onlyA, err := salesSvc.GetRecentSales(heldWhA, salestypes.GetRecentSalesRequest{Limit: 20})
		require.NoError(t, err)
		require.Len(t, onlyA.Sales, 1)
		require.Equal(t, saleA, onlyA.Sales[0].ID)

		none, err := salesSvc.GetRecentSales(noBranches, salestypes.GetRecentSalesRequest{Limit: 20})
		require.NoError(t, err)
		require.Empty(t, none.Sales)
	})

	// Seed sales orders in whA, whB, and unassigned, plus an accepted quotation (no warehouse_id column).
	orderA := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	orderB := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	orderUnassigned := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	f.exec(`UPDATE sales_orders SET warehouse_id = $2 WHERE id = $1`, orderA, whA)
	f.exec(`UPDATE sales_orders SET warehouse_id = $2 WHERE id = $1`, orderB, whB)
	f.exec(`UPDATE sales_orders SET warehouse_id = NULL WHERE id = $1`, orderUnassigned)

	t.Run("FindTillOrders with real empty locations role excludes all branch-pinned orders", func(t *testing.T) {
		res, err := salesSvc.FindTillOrders(noBranches, salestypes.FindTillOrdersRequest{RegisterID: f.register})
		require.NoError(t, err)
		var ids []string
		for _, item := range res.Items {
			ids = append(ids, item.ID)
		}
		require.ElementsMatch(t, []string{orderUnassigned}, ids)
	})
}

func TestOnlineOrderListRealEmptyLocationsAndNonRLSTenantFilter(t *testing.T) {
	r := newRestaurant(t)
	whA := testutil.SaleFixtureWarehouseID
	whB := r.branch("Branch B")

	emptyLocRole := seedLocationsRole(r.ctx, t, r.db, r.tenantID, "pos:view")

	orderA := r.place(r.basket("takeaway", dish(r.soup, 1)))
	orderB := r.place(r.basket("takeaway", dish(r.soup, 1)))
	orderUnassigned := r.place(r.basket("takeaway", dish(r.soup, 1)))
	r.exec(`UPDATE online_orders SET warehouse_id = $2 WHERE id = $1`, orderA.id, whA)
	r.exec(`UPDATE online_orders SET warehouse_id = $2 WHERE id = $1`, orderB.id, whB)
	r.exec(`UPDATE online_orders SET warehouse_id = NULL WHERE id = $1`, orderUnassigned.id)

	// Seed a second tenant and a second company under tenant 1.
	company2 := uuid.NewString()
	whCompany2 := uuid.NewString()
	r.exec(`INSERT INTO companies (id, tenant_id, name, code, currency, is_active) VALUES ($1, $2, 'NonRLS Co2', $3, 'USD', true)`,
		company2, r.tenantID, "NC-"+company2[:8])
	r.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'NC2 Wh', $4, true)`,
		whCompany2, r.tenantID, company2, "W-"+whCompany2[:8])
	orderCompany2 := uuid.NewString()
	r.exec(`INSERT INTO online_orders (id, tenant_id, company_id, order_number, secret_hash, request_hash, status, order_type, lines, warehouse_id)
		VALUES ($1, $2, $3, 'ON-NC2', $4, $4, 'new', 'takeaway', '[]'::jsonb, $5)`,
		orderCompany2, r.tenantID, company2, strings.Repeat("e", 64), whCompany2)

	tenant2, tenant2Company, whTenant2 := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(r.ctx, t, r.db, tenant2, tenant2Company, "NonRLS T2", "NonRLS T2 Co")
	r.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'T2 Wh', $4, true)`,
		whTenant2, tenant2, tenant2Company, "W-"+whTenant2[:8])
	orderTenant2 := uuid.NewString()
	r.exec(`INSERT INTO online_orders (id, tenant_id, company_id, order_number, secret_hash, request_hash, status, order_type, lines, warehouse_id)
		VALUES ($1, $2, $3, 'ON-NT2', $4, $4, 'new', 'takeaway', '[]'::jsonb, $5)`,
		orderTenant2, tenant2, tenant2Company, strings.Repeat("f", 64), whTenant2)
	t.Cleanup(func() {
		_, _ = r.db.Exec(context.Background(), `DELETE FROM online_orders WHERE tenant_id = $1`, tenant2)
	})

	realReg := pluginkit.NewServiceRegistry()
	realReg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())

	// Non-RLS owner pool proves the SQL WHERE tenant_id = $1 AND company_id = $2
	// clause isolates tenants and companies even without PostgreSQL RLS.
	nonRLSDeps := r.deps
	nonRLSDeps.DB = r.db
	nonRLSDeps.Registry = realReg
	nonRLSSvc := online.New(nonRLSDeps, nil)

	rlsDeps := r.deps
	rlsDeps.Registry = realReg
	rlsSvc := online.New(rlsDeps, nil)

	admin := tenant.WithScope(r.ctx, tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID, UserID: "it-admin", Role: "tenant_admin"})
	noBranches := tenant.WithScope(r.ctx, tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID, UserID: "it-empty-loc", Role: "employee", RoleID: emptyLocRole})

	t.Run("real empty locations role excludes all branch-pinned online orders", func(t *testing.T) {
		list, err := rlsSvc.List(noBranches, online.ListRequest{})
		require.NoError(t, err)
		var ids []string
		for _, o := range list.Orders {
			ids = append(ids, o.ID)
		}
		require.ElementsMatch(t, []string{orderUnassigned.id}, ids)
	})

	t.Run("non-RLS owner pool still isolates tenant and company via SQL predicate", func(t *testing.T) {
		list, err := nonRLSSvc.List(admin, online.ListRequest{})
		require.NoError(t, err)
		var ids []string
		for _, o := range list.Orders {
			ids = append(ids, o.ID)
		}
		require.ElementsMatch(t, []string{orderA.id, orderB.id, orderUnassigned.id}, ids)
		require.NotContains(t, ids, orderCompany2)
		require.NotContains(t, ids, orderTenant2)

		// Cross-check repository visibility directly on non-RLS pool for tenant2.
		t2Scope := tenant.WithScope(r.ctx, tenant.Scope{TenantID: tenant2, CompanyID: tenant2Company, UserID: "it-t2-admin", Role: "tenant_admin"})
		t2List, err := nonRLSSvc.List(t2Scope, online.ListRequest{})
		require.NoError(t, err)
		require.Len(t, t2List.Orders, 1)
		require.Equal(t, orderTenant2, t2List.Orders[0].ID)

		// Sanity check that the non-RLS pool genuinely sees all 5 rows without the WHERE filter.
		var total int
		require.NoError(t, r.db.QueryRow(r.ctx, `SELECT COUNT(*) FROM online_orders WHERE id = ANY($1::text[])`,
			[]string{orderA.id, orderB.id, orderUnassigned.id, orderCompany2, orderTenant2}).Scan(&total))
		require.Equal(t, 5, total)
	})
}
