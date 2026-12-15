package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPricingEngine_findPriceListPrice_customerGroupIDs(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_wholesale", "name": "Wholesale", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"customer_group_ids": []any{"cg_wholesale"},
			"priority":           10,
			"items":              []any{map[string]any{"product_id": "p1", "price": 70.0}},
		},
		map[string]any{
			"id": "pl_retail", "name": "Retail", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"priority": 20,
			"items":    []any{map[string]any{"product_id": "p1", "price": 90.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, source, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		CustomerGroupID: "cg_wholesale",
	}, time.Now())
	if !ok || price != 70.0 {
		t.Fatalf("expected wholesale 70, got ok=%v price=%v source=%q", ok, price, source)
	}
	if source != "price_list:Wholesale" {
		t.Fatalf("unexpected source %q", source)
	}

	price, _, ok, _ = eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		CustomerGroupID: "cg_other",
	}, time.Now())
	if !ok || price != 90.0 {
		t.Fatalf("expected retail 90 for other group, got ok=%v price=%v", ok, price)
	}
}

func TestPricingEngine_findPriceListPrice_activePriceListID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_a", "name": "A", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 1,
			"items": []any{map[string]any{"product_id": "p1", "price": 50.0}},
		},
		map[string]any{
			"id": "pl_b", "name": "B", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 2,
			"items": []any{map[string]any{"product_id": "p1", "price": 40.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	empty := ""
	_, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		ActivePriceListID: &empty,
	}, time.Now())
	if ok {
		t.Fatal("expected no price list when active list explicitly empty")
	}

	active := "pl_b"
	price, source, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		ActivePriceListID: &active,
	}, time.Now())
	if !ok || price != 40.0 {
		t.Fatalf("expected list B price 40, got ok=%v price=%v", ok, price)
	}
	if source != "price_list:B" {
		t.Fatalf("unexpected source %q", source)
	}

	// An explicit list outside the register's allowlist is not applied.
	if _, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		ActivePriceListID: &active, FilterMode: "assigned", AllowedPriceListIDs: []string{"pl_a"},
	}, time.Now()); ok {
		t.Fatal("an explicit list outside the allowlist must not price the line")
	}
	if price, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		ActivePriceListID: &active, FilterMode: "assigned", AllowedPriceListIDs: []string{"pl_b"},
	}, time.Now()); !ok || price != 40.0 {
		t.Fatalf("an allowed explicit list prices the line, got ok=%v price=%v", ok, price)
	}
	if _, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{FilterMode: "assigned"}, time.Now()); ok {
		t.Fatal("an empty assigned list must not fall back to all price lists")
	}
	if _, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		ActivePriceListID: &active, FilterMode: "assigned",
	}, time.Now()); ok {
		t.Fatal("an explicit list must not bypass an empty assigned list")
	}
}

func TestPriceListResolveContextTrimsAssignedIDs(t *testing.T) {
	ctx := priceListResolveContextFromMap(map[string]any{
		"price_list_filter_mode": " Assigned ",
		"allowed_price_list_ids": []string{" pl_b ", " "},
	})
	if len(ctx.AllowedPriceListIDs) != 1 || ctx.AllowedPriceListIDs[0] != "pl_b" {
		t.Fatalf("allowed price lists = %v, want [pl_b]", ctx.AllowedPriceListIDs)
	}
	if ctx.FilterMode != "assigned" {
		t.Fatalf("filter mode = %q, want assigned", ctx.FilterMode)
	}
}

func TestPricingEngine_ResolvePrice_customerPriceList(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Customer", map[string]any{
		"id": "cust1", "customer_group_id": "cg1", "price_list_id": "pl_vip", "tenant_id": "t1",
	})
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_vip", "name": "VIP", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 50,
			"items": []any{map[string]any{"product_id": "p1", "price": 75.0}},
		},
		map[string]any{
			"id": "pl_std", "name": "Standard", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 85.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{
		ProductID:  "p1",
		CustomerID: "cust1",
		Quantity:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 75.0 {
		t.Fatalf("expected customer VIP list price 75, got %v (source=%q)", out.FinalPrice, out.PriceSource)
	}
	assigned := types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust1", Quantity: 1, PriceListFilterMode: "assigned"}
	out, err = eng.ResolvePrice(ctx, assigned)
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 100.0 {
		t.Fatalf("empty assigned lists should use base price 100, got %v", out.FinalPrice)
	}
	assigned.AllowedPriceListIDs = []string{" pl_std "}
	out, err = eng.ResolvePrice(ctx, assigned)
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 85.0 {
		t.Fatalf("allowed Standard list should price at 85, got %v", out.FinalPrice)
	}
}

// A request that names the customer's group still gets the customer's own
// price list first, as checkout (which names neither) prices it.
func TestPricingEngine_ResolvePrice_customerPriceListWithGroupOnRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Customer", map[string]any{
		"id": "cust1", "customer_group_id": "cg1", "price_list_id": "pl_vip", "tenant_id": "t1", "company_id": "c1",
	})
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_vip", "name": "VIP", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 50,
			"items": []any{map[string]any{"product_id": "p1", "price": 75.0}},
		},
		map[string]any{
			"id": "pl_std", "name": "Standard", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 85.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{
		ProductID: "p1", CustomerID: "cust1", CustomerGroupID: "cg1", Quantity: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 75.0 {
		t.Fatalf("price = %v (source %q), want the customer's VIP list price 75", out.FinalPrice, out.PriceSource)
	}
}

// The bulk path (the POS cart and the invoice form) prices for a customer as
// resolvePrice and checkout do: by the customer's group and own price list.
func TestResolveBulkPrices_UsesTheCustomersGroupAndPriceList(t *testing.T) {
	isolatePricingTestGlobals(t)
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"p1", "p2"} {
		repo.Seed("Product", map[string]any{"id": id, "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	}
	repo.Seed("Customer", map[string]any{
		"id": "cust1", "customer_group_id": "cg1", "price_list_id": "pl_vip", "tenant_id": "t1", "company_id": "c1",
	})
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_vip", "name": "VIP", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 50,
			"items": []any{map[string]any{"product_id": "p1", "price": 75.0}},
		},
		map[string]any{
			"id": "pl_std", "name": "Standard", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 85.0}},
		},
		map[string]any{
			"id": "pl_group", "name": "Wholesale", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"customer_group_ids": []any{"cg1"},
			"items":              []any{map[string]any{"product_id": "p2", "price": 60.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	port := crud.NewCRUDPort(repo)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: salesTestRegistry(port)}), newMockSaleStore(repo))
	out, err := svc.ResolveBulkPrices(ctx, types.ResolveBulkPricesRequest{
		CustomerID: "cust1",
		Items:      []types.ResolvePriceRequest{{ProductID: "p1", Quantity: 1}, {ProductID: "p2", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Items[0].FinalPrice.InexactFloat64(); got != 75.0 {
		t.Errorf("p1 = %v (source %q), want the customer's own list price 75", got, out.Items[0].PriceSource)
	}
	if got := out.Items[1].FinalPrice.InexactFloat64(); got != 60.0 {
		t.Errorf("p2 = %v (source %q), want the customer group's list price 60", got, out.Items[1].PriceSource)
	}

	// Lines for different customers, with no request-level customer: each is
	// priced by its own customer, not the first line's.
	repo.Seed("Customer", map[string]any{"id": "cust2", "tenant_id": "t1", "company_id": "c1"})
	out, err = svc.ResolveBulkPrices(ctx, types.ResolveBulkPricesRequest{
		Items: []types.ResolvePriceRequest{{ProductID: "p1", Quantity: 1, CustomerID: "cust1"}, {ProductID: "p1", Quantity: 1, CustomerID: "cust2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Items[1].FinalPrice.InexactFloat64(); got == 75.0 {
		t.Errorf("cust2 was priced on cust1's own list (%v)", got)
	}
}

func TestPricingEngine_findPriceListPrice_regionFilter(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_eg", "name": "Egypt", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"region": "EG", "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 65.0}},
		},
		map[string]any{
			"id": "pl_global", "name": "Global", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"priority": 20,
			"items":    []any{map[string]any{"product_id": "p1", "price": 80.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		Region: "EG",
	}, time.Now())
	if !ok || price != 65.0 {
		t.Fatalf("expected EG list 65, got ok=%v price=%v", ok, price)
	}

	price, _, ok, _ = eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		Region: "SA",
	}, time.Now())
	if !ok || price != 80.0 {
		t.Fatalf("expected global list 80 for SA region, got ok=%v price=%v", ok, price)
	}
	price, _, ok, _ = eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{}, time.Now())
	if !ok || price != 80.0 {
		t.Fatalf("expected global list 80 without region, got ok=%v price=%v", ok, price)
	}
}

func TestPricingEngine_findPriceListPrice_channelFilter(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_pos", "name": "POS", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"channels": []any{"pos"}, "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 55.0}},
		},
		map[string]any{
			"id": "pl_web", "name": "Web", "status": "active", "tenant_id": "t1", "company_id": "c1",
			"channels": []any{"web"}, "priority": 10,
			"items": []any{map[string]any{"product_id": "p1", "price": 60.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, source, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{
		Channel: "pos",
	}, time.Now())
	if !ok || price != 55.0 {
		t.Fatalf("expected POS list 55, got ok=%v price=%v", ok, price)
	}
	if source != "price_list:POS" {
		t.Fatalf("unexpected source %q", source)
	}
	if _, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{}, time.Now()); ok {
		t.Fatal("channel-restricted lists must not price a request without channel")
	}
}

func TestPricingEngine_ResolvePrice_regionOnRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_eg", "name": "Egypt", "status": "active", "tenant_id": "t1", "company_id": "c1", "region": "EG", "priority": 5,
			"items": []any{map[string]any{"product_id": "p1", "price": 72.0}},
		},
		map[string]any{
			"id": "pl_all", "name": "All", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 20,
			"items": []any{map[string]any{"product_id": "p1", "price": 88.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1, Region: "EG"})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 72.0 {
		t.Fatalf("expected region EG price 72, got %v", out.FinalPrice)
	}
}

func TestPricingEngine_findPriceListPrice_priorityOrder(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_low", "name": "LowPri", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 5,
			"items": []any{map[string]any{"product_id": "p1", "price": 60.0}},
		},
		map[string]any{
			"id": "pl_high", "name": "HighPri", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 50,
			"items": []any{map[string]any{"product_id": "p1", "price": 55.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, _, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{}, time.Now())
	if !ok || price != 60.0 {
		t.Fatalf("expected lower priority number list first (60), got ok=%v price=%v", ok, price)
	}
}

func TestPricingEngine_findPriceListPrice_skipsTurnedOffAndUnapproved(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "off", "name": "Off", "status": "active", "is_active": false, "tenant_id": "t1", "company_id": "c1",
			"items": []any{map[string]any{"product_id": "p1", "price": 10.0}},
		},
		map[string]any{
			"id": "draft", "name": "Draft", "status": "active", "approval_status": "draft", "tenant_id": "t1", "company_id": "c1",
			"items": []any{map[string]any{"product_id": "p1", "price": 20.0}},
		},
		map[string]any{
			"id": "live", "name": "Live", "status": "active", "is_active": true, "approval_status": "approved", "tenant_id": "t1", "company_id": "c1",
			"items": []any{map[string]any{"product_id": "p1", "price": 30.0}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, source, ok, _ := eng.findPriceListPrice(ctx, "t1", "p1", priceListResolveContext{}, time.Now())
	if !ok || price != 30.0 || source != "price_list:Live" {
		t.Fatalf("expected the approved active list, got ok=%v price=%v source=%q", ok, price, source)
	}
}

func TestPricingEngine_findQuantityBreakPrice_fromPriceListTiers(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList", map[string]any{
		"id": "pl1", "name": "Retail", "status": "active", "tenant_id": "t1", "company_id": "c1",
		"items": []any{
			map[string]any{
				"product_id":   "p1",
				"price":        32.0,
				"min_quantity": 1.0,
				"tiers": []any{
					map[string]any{"min_quantity": 10.0, "price": 28.0},
					map[string]any{"min_quantity": 25.0, "price": 27.0},
				},
			},
		},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, ok, _ := eng.findQuantityBreakPrice(ctx, "t1", "p1", 25, priceListResolveContext{}, time.Now())
	if !ok || price != 27.0 {
		t.Fatalf("expected tier price 27 for qty 25, got ok=%v price=%v", ok, price)
	}
}

func TestPricingEngine_findQuantityBreakPrice_skipsExpiredLists(t *testing.T) {
	past := time.Now().Add(-48 * time.Hour)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList", map[string]any{
		"id": "pl_expired", "name": "Old", "status": "active", "tenant_id": "t1", "company_id": "c1",
		"effective_to": past.Format(time.RFC3339),
		"items": []any{
			map[string]any{
				"product_id": "p1",
				"price":      32.0,
				"tiers":      []any{map[string]any{"min_quantity": 10.0, "price": 20.0}},
			},
		},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, ok, _ := eng.findQuantityBreakPrice(ctx, "t1", "p1", 25, priceListResolveContext{}, time.Now())
	if ok {
		t.Fatalf("expected no tier from expired list, got price=%v", price)
	}
}

func TestPricingEngine_findQuantityBreakPrice_respectsCandidateOrder(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_high", "name": "HighPri", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 5,
			"items": []any{
				map[string]any{
					"product_id": "p1",
					"price":      32.0,
					"tiers":      []any{map[string]any{"min_quantity": 10.0, "price": 28.0}},
				},
			},
		},
		map[string]any{
			"id": "pl_low", "name": "LowPri", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 50,
			"items": []any{
				map[string]any{
					"product_id": "p1",
					"price":      32.0,
					"tiers":      []any{map[string]any{"min_quantity": 25.0, "price": 20.0}},
				},
			},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	price, ok, _ := eng.findQuantityBreakPrice(ctx, "t1", "p1", 25, priceListResolveContext{}, time.Now())
	if !ok || price != 28.0 {
		t.Fatalf("expected higher-priority list tier (28), got ok=%v price=%v", ok, price)
	}
}

// priceListReadFails fails every PriceList read.
type priceListReadFails struct{ plugincaps.CRUDPort }

func (f priceListReadFails) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "PriceList" {
		return nil, 0, errors.New("connection reset")
	}
	return f.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// A price list read that fails is an error, never the base price.
func TestPricingEngine_ResolvePrice_priceListLoadFailure(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(priceListReadFails{crud.NewCRUDPort(repo)})
	if out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1}); err == nil {
		t.Fatalf("resolved %v from the base price after the price lists failed to load", out.FinalPrice)
	}
}

// A list's row for a variant prices that variant; the product's own row
// prices the rest. A row's minimum quantity holds its list price back below
// it, and quantity breaks come only from the list that prices the product.
func TestPricingEngine_PriceListRowsByVariantQuantityAndList(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("PriceList",
		map[string]any{
			"id": "pl_a", "name": "Customer", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 10,
			"items": []any{
				map[string]any{"product_id": "p1", "variant_id": "v2", "price": 6.0},
				map[string]any{"product_id": "p1", "price": 5.0},
				map[string]any{"product_id": "p2", "price": 8.0, "min_quantity": 10.0},
				map[string]any{"product_id": "p3", "price": 50.0},
			},
		},
		map[string]any{
			"id": "pl_b", "name": "General", "status": "active", "tenant_id": "t1", "company_id": "c1", "priority": 20,
			"items": []any{map[string]any{"product_id": "p3", "price": 55.0,
				"tiers": []any{map[string]any{"min_quantity": 10.0, "price": 45.0}}}},
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))
	now := time.Now()
	price := func(product, variant string, qty float64) (float64, bool) {
		p, _, ok, _ := eng.findPriceListPrice(ctx, "t1", product, priceListResolveContext{VariantID: variant, Quantity: qty}, now)
		return p, ok
	}
	if p, ok := price("p1", "v2", 1); !ok || p != 6 {
		t.Errorf("variant v2 = %v %v, want its own row 6", p, ok)
	}
	if p, ok := price("p1", "v1", 1); !ok || p != 5 {
		t.Errorf("variant v1 = %v %v, want the product row 5", p, ok)
	}
	if _, ok := price("p2", "", 1); ok {
		t.Error("a row with a minimum quantity of 10 priced 1 unit")
	}
	if p, ok := price("p2", "", 10); !ok || p != 8 {
		t.Errorf("p2 x10 = %v %v, want 8", p, ok)
	}
	if p, ok, _ := eng.findQuantityBreakPrice(ctx, "t1", "p3", 10, priceListResolveContext{Quantity: 10}, now); ok {
		t.Errorf("p3 x10 took the General list's break %v over the Customer list's own price", p)
	}
}
