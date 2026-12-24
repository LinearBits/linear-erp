//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// authWithoutBranchScope implements plugincaps.AuthorizationPort without
// plugincaps.RoleRecordScope to verify fail-closed scoping through the proxy.
type authWithoutBranchScope struct {
	base permissiveIntegrationAuthPort
}

func (a authWithoutBranchScope) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return a.base.Authorize(ctx, req)
}

func (a authWithoutBranchScope) CheckPermission(ctx context.Context, resource, action string) error {
	return a.base.CheckPermission(ctx, resource, action)
}

func (a authWithoutBranchScope) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	return a.base.CheckPermissionWithLimits(ctx, resource, action)
}

func (a authWithoutBranchScope) GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error) {
	return a.base.GetPermissions(ctx, userID, tenantID)
}

func (a authWithoutBranchScope) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return a.base.PassesDataScope(ctx, entity, item)
}

func (a authWithoutBranchScope) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return a.base.StripUnpermittedFields(ctx, entity, data, action)
}

func (a authWithoutBranchScope) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return a.base.StripReadRestrictedFields(ctx, entity, item)
}

func (a authWithoutBranchScope) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return a.base.ApplyDataScopeToFilters(ctx, entity, filters)
}

// fixedBranchScopeAuth delegates to permissiveIntegrationAuthPort while
// forcing BranchLimit to an explicit slice/flag (including limited empty []).
type fixedBranchScopeAuth struct {
	permissiveIntegrationAuthPort
	branches []string
	limited  bool
}

func (a fixedBranchScopeAuth) BranchLimit(context.Context, string, string) ([]string, bool) {
	return a.branches, a.limited
}

func (a fixedBranchScopeAuth) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func salesServiceWithAuth(f *depositFixture, authz plugincaps.AuthorizationPort, registerAuth bool) *salesservice.DefaultService {
	reg := pluginkit.NewServiceRegistry()
	if registerAuth {
		reg.Register(plugincaps.CapAuthorization, authz)
	}
	reg.Register(plugincaps.CapOrderDeposits, f.finance)
	reg.Register(plugincaps.CapDepositHolding, financemodule.NewDepositHoldingPort(f.finance))
	reg.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(f.finance))
	reg.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(f.port))
	deps := f.deps
	deps.Registry = reg
	return salesservice.NewService(deps).(*salesservice.DefaultService)
}

func onlineServiceWithAuth(r *restaurant, authz plugincaps.AuthorizationPort, registerAuth bool) *online.Service {
	reg := pluginkit.NewServiceRegistry()
	if registerAuth {
		reg.Register(plugincaps.CapAuthorization, authz)
	}
	deps := r.deps
	deps.Registry = reg
	return online.New(deps, nil)
}

func TestFindTillOrdersRealDBTenantAndBranchScope(t *testing.T) {
	_, implementsRoleScope := any(authWithoutBranchScope{}).(plugincaps.RoleRecordScope)
	require.False(t, implementsRoleScope, "negative fake must not implement RoleRecordScope")

	f := newLayawayFixture(t, "TillScopeA")
	whA := f.warehouse
	whB := f.create("Warehouse", map[string]any{"name": "Branch B", "code": "BR-B", "is_active": true})

	orderA := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	orderB := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	orderUnassigned := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	f.exec(`UPDATE sales_orders SET warehouse_id = $2 WHERE id = $1`, orderA, whA)
	f.exec(`UPDATE sales_orders SET warehouse_id = $2 WHERE id = $1`, orderB, whB)
	f.exec(`UPDATE sales_orders SET warehouse_id = NULL WHERE id = $1`, orderUnassigned)

	// Same tenant, second company (company isolation).
	company2 := uuid.NewString()
	whCompany2 := uuid.NewString()
	orderCompany2 := uuid.NewString()
	f.exec(`INSERT INTO companies (id, tenant_id, name, code, currency, is_active) VALUES ($1, $2, 'Other Company', $3, 'USD', true)`,
		company2, f.tenantID, "CO-"+company2[:8])
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'C2 Main', $4, true)`,
		whCompany2, f.tenantID, company2, "W-"+whCompany2[:8])
	f.exec(`INSERT INTO sales_orders (id, tenant_id, company_id, status, order_number, warehouse_id, deposit_amount, total)
		VALUES ($1, $2, $3, 'pending', 'SO-C2', $4, 5, 25)`, orderCompany2, f.tenantID, company2, whCompany2)

	// Second tenant and company (tenant isolation).
	tenant2 := uuid.NewString()
	tenant2Company := uuid.NewString()
	whTenant2 := uuid.NewString()
	orderTenant2 := uuid.NewString()
	pool := f.db.(*pgxpool.Pool)
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, pool, tenant2, tenant2Company, "TillScopeB Tenant", "TillScopeB Company")
	f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'T2 Main', $4, true)`,
		whTenant2, tenant2, tenant2Company, "W-"+whTenant2[:8])
	f.exec(`INSERT INTO sales_orders (id, tenant_id, company_id, status, order_number, warehouse_id, deposit_amount, total)
		VALUES ($1, $2, $3, 'pending', 'SO-T2', $4, 5, 25)`, orderTenant2, tenant2, tenant2Company, whTenant2)

	listIDs := func(svc *salesservice.DefaultService, ctx context.Context) []string {
		t.Helper()
		res, err := svc.FindTillOrders(ctx, salestypes.FindTillOrdersRequest{RegisterID: f.register})
		require.NoError(t, err)
		ids := make([]string, 0, len(res.Items))
		for _, item := range res.Items {
			ids = append(ids, item.ID)
		}
		return ids
	}

	realAuthSvc := salesServiceWithAuth(f.depositFixture, permissiveIntegrationAuthPort{}, true)
	scopeBase := tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-till-scope", Role: "cashier"}

	t.Run("positive unrestricted real authcore sees all branches in own tenant and company only", func(t *testing.T) {
		got := listIDs(realAuthSvc, tenant.WithScope(f.ctx, scopeBase))
		require.ElementsMatch(t, []string{orderA, orderB, orderUnassigned}, got)
	})

	t.Run("positive held to whA via real authcore sees whA and unassigned only", func(t *testing.T) {
		held := scopeBase
		held.Held = tenant.Held([]string{whA}, nil)
		got := listIDs(realAuthSvc, tenant.WithScope(f.ctx, held))
		require.ElementsMatch(t, []string{orderA, orderUnassigned}, got)
	})

	t.Run("positive held to whB via real authcore sees whB and unassigned only", func(t *testing.T) {
		held := scopeBase
		held.Held = tenant.Held([]string{whB}, nil)
		got := listIDs(realAuthSvc, tenant.WithScope(f.ctx, held))
		require.ElementsMatch(t, []string{orderB, orderUnassigned}, got)
	})

	t.Run("negative branch-limited role with empty branches excludes all branch-pinned orders", func(t *testing.T) {
		svc := salesServiceWithAuth(f.depositFixture, fixedBranchScopeAuth{branches: []string{}, limited: true}, true)
		got := listIDs(svc, tenant.WithScope(f.ctx, scopeBase))
		require.ElementsMatch(t, []string{orderUnassigned}, got)
	})

	t.Run("negative AuthorizationPort without RoleRecordScope fails closed", func(t *testing.T) {
		svc := salesServiceWithAuth(f.depositFixture, authWithoutBranchScope{}, true)
		got := listIDs(svc, tenant.WithScope(f.ctx, scopeBase))
		require.ElementsMatch(t, []string{orderUnassigned}, got)
	})

	t.Run("negative unregistered authorization capability fails closed", func(t *testing.T) {
		svc := salesServiceWithAuth(f.depositFixture, nil, false)
		got := listIDs(svc, tenant.WithScope(f.ctx, scopeBase))
		require.ElementsMatch(t, []string{orderUnassigned}, got)
	})

	t.Run("company and tenant isolation return only each scope's own orders", func(t *testing.T) {
		c2Scope := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: company2, UserID: "it-c2", Role: "cashier"})
		require.ElementsMatch(t, []string{orderCompany2}, listIDs(realAuthSvc, c2Scope))

		t2Scope := tenant.WithScope(f.ctx, tenant.Scope{TenantID: tenant2, CompanyID: tenant2Company, UserID: "it-t2", Role: "cashier"})
		require.ElementsMatch(t, []string{orderTenant2}, listIDs(realAuthSvc, t2Scope))
	})
}

func TestOnlineOrderListRealDBTenantAndBranchScope(t *testing.T) {
	r := newRestaurant(t)
	whA := testutil.SaleFixtureWarehouseID
	whB := r.branch("Branch B")

	orderA := r.place(r.basket("takeaway", dish(r.soup, 1)))
	orderB := r.place(r.basket("takeaway", dish(r.soup, 1)))
	orderUnassigned := r.place(r.basket("takeaway", dish(r.soup, 1)))
	r.exec(`UPDATE online_orders SET warehouse_id = $2 WHERE id = $1`, orderA.id, whA)
	r.exec(`UPDATE online_orders SET warehouse_id = $2 WHERE id = $1`, orderB.id, whB)
	r.exec(`UPDATE online_orders SET warehouse_id = NULL WHERE id = $1`, orderUnassigned.id)

	seedOnlineOrder := func(tenantID, companyID, warehouseID, num, hashChar string) string {
		id := uuid.NewString()
		hash := strings.Repeat(hashChar, 64)
		r.exec(`INSERT INTO online_orders (id, tenant_id, company_id, order_number, secret_hash, request_hash, status, order_type, lines, warehouse_id)
			VALUES ($1, $2, $3, $4, $5, $6, 'new', 'takeaway', '[]'::jsonb, $7)`,
			id, tenantID, companyID, num, hash, hash, warehouseID)
		return id
	}

	// Same tenant, second company.
	company2 := uuid.NewString()
	whCompany2 := uuid.NewString()
	r.exec(`INSERT INTO companies (id, tenant_id, name, code, currency, is_active) VALUES ($1, $2, 'Other Online Co', $3, 'USD', true)`,
		company2, r.tenantID, "OC-"+company2[:8])
	r.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'OC Main', $4, true)`,
		whCompany2, r.tenantID, company2, "W-"+whCompany2[:8])
	orderCompany2 := seedOnlineOrder(r.tenantID, company2, whCompany2, "ON-C2", "c")

	// Second tenant and company.
	tenant2 := uuid.NewString()
	tenant2Company := uuid.NewString()
	whTenant2 := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(r.ctx, t, r.db, tenant2, tenant2Company, "OnlineB Tenant", "OnlineB Company")
	r.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2, $3, 'T2 Online', $4, true)`,
		whTenant2, tenant2, tenant2Company, "W-"+whTenant2[:8])
	orderTenant2 := seedOnlineOrder(tenant2, tenant2Company, whTenant2, "ON-T2", "d")
	t.Cleanup(func() {
		_, _ = r.db.Exec(context.Background(), `DELETE FROM online_orders WHERE tenant_id = $1`, tenant2)
	})

	listIDs := func(svc *online.Service, ctx context.Context) []string {
		t.Helper()
		list, err := svc.List(ctx, online.ListRequest{})
		require.NoError(t, err)
		ids := make([]string, 0, len(list.Orders))
		for _, o := range list.Orders {
			ids = append(ids, o.ID)
		}
		return ids
	}

	realAuthSvc := onlineServiceWithAuth(r, permissiveIntegrationAuthPort{}, true)
	cashier := tenant.WithScope(r.ctx, tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID, UserID: "it-online-scope", Role: "cashier"})

	t.Run("positive unrestricted real authcore sees all branches in own tenant and company only", func(t *testing.T) {
		got := listIDs(realAuthSvc, cashier)
		require.ElementsMatch(t, []string{orderA.id, orderB.id, orderUnassigned.id}, got)
	})

	t.Run("positive held to whA via real authcore sees whA and unassigned only", func(t *testing.T) {
		got := listIDs(realAuthSvc, r.heldTo(whA))
		require.ElementsMatch(t, []string{orderA.id, orderUnassigned.id}, got)
	})

	t.Run("positive held to whB via real authcore sees whB and unassigned only", func(t *testing.T) {
		got := listIDs(realAuthSvc, r.heldTo(whB))
		require.ElementsMatch(t, []string{orderB.id, orderUnassigned.id}, got)
	})

	t.Run("negative branch-limited role with empty branches excludes all branch-pinned orders", func(t *testing.T) {
		svc := onlineServiceWithAuth(r, fixedBranchScopeAuth{branches: []string{}, limited: true}, true)
		got := listIDs(svc, cashier)
		require.ElementsMatch(t, []string{orderUnassigned.id}, got)
	})

	t.Run("negative AuthorizationPort without RoleRecordScope fails closed", func(t *testing.T) {
		svc := onlineServiceWithAuth(r, authWithoutBranchScope{}, true)
		got := listIDs(svc, cashier)
		require.ElementsMatch(t, []string{orderUnassigned.id}, got)
	})

	t.Run("negative unregistered authorization capability fails closed", func(t *testing.T) {
		svc := onlineServiceWithAuth(r, nil, false)
		got := listIDs(svc, cashier)
		require.ElementsMatch(t, []string{orderUnassigned.id}, got)
	})

	t.Run("company and tenant isolation under RLS return only each scope's own orders", func(t *testing.T) {
		c2Scope := tenant.WithScope(r.ctx, tenant.Scope{TenantID: r.tenantID, CompanyID: company2, UserID: "it-oc2", Role: "cashier"})
		require.ElementsMatch(t, []string{orderCompany2}, listIDs(realAuthSvc, c2Scope))

		t2Scope := tenant.WithScope(r.ctx, tenant.Scope{TenantID: tenant2, CompanyID: tenant2Company, UserID: "it-ot2", Role: "cashier"})
		require.ElementsMatch(t, []string{orderTenant2}, listIDs(realAuthSvc, t2Scope))
	})
}
