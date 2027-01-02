package service

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDefaultService_GetPosInitData_RegisterOnly(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "active",
	})
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "name": "Front",
	})
	svc := newPOSTestService(repo)
	svc.(*DefaultService).inventoryLookup = registerStockInventory{}
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{
		Mode:       "register_only",
		RegisterID: "reg-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Success {
		t.Fatal("expected success=true")
	}
	if out.Data.Register == nil || out.Data.Register.ID != "reg-1" {
		t.Fatalf("%+v", out.Data.Register)
	}
	if out.Data.StockWarehouseID != "wh-first" {
		t.Fatalf("expected fallback stock_warehouse_id=wh-first in register_only mode, got %q", out.Data.StockWarehouseID)
	}
}

func TestDefaultService_GetPosInitData_RejectsMalformedCatalog(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-bad-catalog", "tenant_id": "t-bad-catalog", "company_id": "c-bad-catalog",
		"user_id": "u-bad-catalog", "employment_status": "active",
	})
	repo.Seed("Product", map[string]any{
		"id": "product-bad-price", "tenant_id": "t-bad-catalog", "company_id": "c-bad-catalog",
		"name": "Broken price", "price": "not-a-price",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-bad-catalog", CompanyID: "c-bad-catalog", UserID: "u-bad-catalog", Role: "admin",
	})

	out, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{Mode: "essential"})
	if err == nil || out != nil {
		t.Fatalf("malformed product catalog returned response=%v, error=%v", out, err)
	}
}

// The till refetches its catalog right after a sale: the answer has to be
// what is stored now, so a response with products is never taken from the
// cache. The secondary lists still are.
func TestDefaultService_GetPosInitData_CatalogIsNotServedFromTheCache(t *testing.T) {
	posInitCacheMu.Lock()
	saved := posInitCache
	posInitCache = make(map[string]posInitCacheEntry)
	posInitCacheMu.Unlock()
	t.Cleanup(func() {
		posInitCacheMu.Lock()
		posInitCache = saved
		posInitCacheMu.Unlock()
	})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-fresh", "tenant_id": "t-fresh", "company_id": "c-fresh", "user_id": "u-fresh", "employment_status": "active",
	})
	svc := newPOSTestService(repo)
	scope := tenant.Scope{TenantID: "t-fresh", CompanyID: "c-fresh", UserID: "u-fresh", Role: "admin"}
	ctx := tenant.WithScope(context.Background(), scope)
	resolved := tenant.ResolvedScope{Scope: scope}

	twoMinutesOld := &types.PosInitResponse{Success: true}
	for _, mode := range []string{"essential", "full", ""} {
		req := types.GetPosInitRequest{Mode: mode}
		storePosInitCache(posInitCacheKey(resolved, req), twoMinutesOld)
		if out, _ := svc.GetPosInitData(ctx, req); out == twoMinutesOld {
			t.Fatalf("mode %q: the catalog was answered from the cache", mode)
		}
	}
	secondary := types.GetPosInitRequest{Mode: "secondary"}
	storePosInitCache(posInitCacheKey(resolved, secondary), twoMinutesOld)
	if out, err := svc.GetPosInitData(ctx, secondary); err != nil || out != twoMinutesOld {
		t.Fatalf("the secondary lists are reused, got %v, %v", out, err)
	}
}

func TestPosInitCacheDoesNotGrowWithUniqueSearches(t *testing.T) {
	posInitCacheMu.Lock()
	saved := posInitCache
	posInitCache = make(map[string]posInitCacheEntry)
	posInitCacheMu.Unlock()
	t.Cleanup(func() {
		posInitCacheMu.Lock()
		posInitCache = saved
		posInitCacheMu.Unlock()
	})

	for i := range 300 {
		storePosInitCache(strconv.Itoa(i), &types.PosInitResponse{})
	}
	posInitCacheMu.Lock()
	count := len(posInitCache)
	posInitCacheMu.Unlock()
	if count > 256 {
		t.Fatalf("POS init cache retains %d unique responses, want at most 256", count)
	}
}

func TestPosInitCacheKeyKeepsFilterBoundaries(t *testing.T) {
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}
	first := posInitCacheKey(scope, types.GetPosInitRequest{Mode: "essential", Search: "red:large", CategoryID: "shirts"})
	second := posInitCacheKey(scope, types.GetPosInitRequest{Mode: "essential", Search: "red", CategoryID: "large:shirts"})
	if first == second {
		t.Fatalf("different POS searches share cache key %q", first)
	}
}

// The secondary lists are read with the caller's data scope, so a cached
// answer is never another user's.
func TestPosInitCacheKeyIsPerUser(t *testing.T) {
	req := types.GetPosInitRequest{Mode: "secondary"}
	manager := posInitCacheKey(tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "manager"}}, req)
	cashier := posInitCacheKey(tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier"}}, req)
	if manager == cashier {
		t.Fatalf("two users share the POS init cache key %q", manager)
	}
}

func TestDefaultService_GetPosInitData_InvalidMode(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository())
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{Mode: "nope"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDefaultService_GetPosInitData_RequiresEmployeeRecord(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository())
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{Mode: "register_only"})
	if err == nil {
		t.Fatal("expected employee access error")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden error; got %v", err)
	}
}

func TestDefaultService_GetPosInitData_RejectsInactiveEmployee(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "inactive",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{Mode: "register_only"})
	if err == nil {
		t.Fatal("expected employee status error")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden error; got %v", err)
	}
}

func TestDefaultService_GetPosInitData_ScopeEmployeeIDFallback(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-linked", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"},
		map[string]any{"id": "emp-other", "tenant_id": "t1", "company_id": "c1", "user_id": "u-other", "employment_status": "active"},
	)
	svc := newPOSTestService(repo)

	okCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-linked", Role: "cashier",
	})
	if _, err := svc.GetPosInitData(okCtx, types.GetPosInitRequest{Mode: "register_only"}); err != nil {
		t.Fatalf("GetPosInitData with scope.EmployeeID fallback: %v", err)
	}

	otherCtx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-other", Role: "cashier",
	})
	if _, err := svc.GetPosInitData(otherCtx, types.GetPosInitRequest{Mode: "register_only"}); !apperr.IsForbidden(err) {
		t.Fatalf("GetPosInitData with another user's employee: err=%v, want forbidden", err)
	}
}

func TestDefaultService_GetPosInitData_UnknownRegisterEssential(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "active",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{
		Mode:       "essential",
		RegisterID: "missing-reg",
		TenantID:   "t1",
		CompanyID:  "c1",
	})
	if err == nil {
		t.Fatal("expected not found")
	}
	if !apperr.IsNotFound(err) {
		t.Fatalf("expected not found; got %v", err)
	}
}

func TestDefaultService_GetPosInitData_RegisterWrongCompanyScope(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "active",
	})
	repo.Seed("Register", map[string]any{
		"id": "reg-other", "tenant_id": "t1", "company_id": "c2", "name": "Other Co",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{
		Mode:       "essential",
		RegisterID: "reg-other",
		TenantID:   "t1",
		CompanyID:  "c1",
	})
	if err == nil {
		t.Fatal("expected forbidden for scope mismatch")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden; got %v", err)
	}
}

func TestDefaultService_GetPosInitData_RegisterWrongTenantScope(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "active",
	})
	repo.Seed("Register", map[string]any{
		"id": "reg-t2", "tenant_id": "t2", "company_id": "c1", "name": "Other tenant register",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	_, err := svc.GetPosInitData(ctx, types.GetPosInitRequest{
		Mode:       "full",
		RegisterID: "reg-t2",
		TenantID:   "t1",
		CompanyID:  "c1",
	})
	if err == nil {
		t.Fatal("expected forbidden for tenant mismatch")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden; got %v", err)
	}
}

// failingPromotionsPort is a promotions module that is down: only the bulk
// reads the POS init makes are answered, and the offer lists fail.
type failingPromotionsPort struct{ plugincaps.SalesPromotionsPort }

func (failingPromotionsPort) ListPriceLists(context.Context, int) ([]map[string]any, error) {
	return []map[string]any{{"id": "pl-1", "name": "Retail"}}, nil
}

func (failingPromotionsPort) ListPromotions(context.Context, int) ([]map[string]any, error) {
	return nil, errors.New("promotions down")
}

func (failingPromotionsPort) ListCoupons(context.Context, int) ([]map[string]any, error) {
	return nil, errors.New("coupons down")
}

// A promotions or coupons failure must never stop the POS from starting: the
// lists come back empty and the other secondary lists still load.
func TestDefaultService_LoadPosInitData_PromotionsFailureIsNotFatal(t *testing.T) {
	svc := &DefaultService{salesPromotions: failingPromotionsPort{}}
	payload := &types.PosInitPayload{}
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"},
	)
	collector := &posInitCollector{payload: payload}
	for _, fetch := range posInitSecondaryFetches {
		switch fetch.key {
		case "promotions", "coupons", "priceLists":
			if err := svc.loadEntity(ctx, posInitQuery{}, collector, fetch); err != nil {
				t.Fatalf("%s fetch failed the init: %v", fetch.key, err)
			}
		}
	}
	if len(payload.Promotions) != 0 || len(payload.Coupons) != 0 {
		t.Fatalf("promotions=%v coupons=%v", payload.Promotions, payload.Coupons)
	}
	if len(payload.PriceLists) != 1 {
		t.Fatalf("price lists should still load: %+v", payload.PriceLists)
	}
}

// A failing required list still fails the init.
func TestPosEntityFetch_OnlyPromotionsAndCouponsAreOptional(t *testing.T) {
	for _, fetch := range posInitSecondaryFetches {
		want := fetch.key == "promotions" || fetch.key == "coupons"
		if fetch.optional() != want {
			t.Fatalf("%s optional=%v", fetch.key, fetch.optional())
		}
	}
	if posInitCategoryFetch.optional() || posInitVariantFetch.optional() {
		t.Fatal("categories and variants are required")
	}
}
