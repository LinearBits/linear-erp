package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type stubLogicExecutor struct {
	hasTables bool
	result    *runner.Result
	err       error
	calls     int
}

func (s *stubLogicExecutor) Execute(_ context.Context, _ string, _ map[string]any, _ string) (*runner.Result, error) {
	s.calls++
	return s.result, s.err
}

func (s *stubLogicExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return s.hasTables, nil
}

func (s *stubLogicExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return s.hasTables, nil
}

func isolatePricingTestGlobals(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		runner.Register(nil)
		features.RegisterCompanyFlags(nil)
	})
}

func TestResolvePrice_FallsBackWithoutLogicTables(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})

	runner.Register(&stubLogicExecutor{hasTables: false})
	isolatePricingTestGlobals(t)

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 100.0 {
		t.Fatalf("expected legacy price 100, got %v", out.FinalPrice)
	}
}

func TestResolvePrice_UsesLogicTableWhenConfigured(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})

	runner.Register(&stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p1",
				"final_price":  9.5,
				"price_source": "logic_table",
				"quantity":     10.0,
				"line_total":   95.0,
			},
		},
	})
	isolatePricingTestGlobals(t)

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 10, Channel: "pos"})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 9.5 {
		t.Fatalf("expected logic price 9.5, got %v", out.FinalPrice)
	}
	if out.PriceSource != "logic_table" {
		t.Fatalf("expected logic_table source, got %q", out.PriceSource)
	}
}

func TestResolvePrice_SkipsLogicWhenFeatureFlagDisabled(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CompanySettings", map[string]any{
		"id":         "company-flags",
		"key":        "feature_flags",
		"tenant_id":  "t1",
		"company_id": "c1",
		"value":      map[string]any{"logic_engine_pricing": false},
	})

	exec := &stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p1",
				"final_price":  9.5,
				"price_source": "logic_table",
				"quantity":     1.0,
				"line_total":   9.5,
			},
		},
	}
	runner.Register(exec)
	features.RegisterCompanyFlags(features.NewCompanyFlags(repo))
	isolatePricingTestGlobals(t)

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 100.0 {
		t.Fatalf("expected legacy price when flag disabled, got %v", out.FinalPrice)
	}
	if exec.calls != 0 {
		t.Fatalf("expected logic executor to be skipped, got %d calls", exec.calls)
	}
}

func TestResolveBulkPrices_UsesLogicWhenConfigured(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Product", map[string]any{"id": "p2", "price": 200.0, "tenant_id": "t1", "company_id": "c1"})

	runner.Register(&stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"final_price":  9.5,
				"price_source": "logic_table",
				"quantity":     10.0,
				"line_total":   95.0,
			},
		},
	})
	isolatePricingTestGlobals(t)

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolveBulkPrices(ctx, types.ResolveBulkPricesRequest{
		Items: []types.ResolvePriceRequest{
			{ProductID: "p1", Quantity: 10, Channel: "pos"},
			{ProductID: "p2", Quantity: 1, Channel: "pos"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(out.Items))
	}
	if out.Items[0].FinalPrice.InexactFloat64() != 9.5 || out.Items[0].PriceSource != "logic_table" {
		t.Fatalf("expected logic overlay on first item, got %+v", out.Items[0])
	}
	if out.Items[1].FinalPrice.InexactFloat64() != 9.5 {
		t.Fatalf("expected logic overlay on second item, got %v", out.Items[1].FinalPrice)
	}
}

func TestMapLogicOutputToResolvePrice(t *testing.T) {
	req := types.ResolvePriceRequest{ProductID: "p1", Quantity: 5}
	out, err := mapLogicOutputToResolvePrice(map[string]any{
		"final_price":  88.0,
		"price_source": "quantity_break",
		"line_total":   440.0,
		"base_price":   100.0,
	}, req)
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 88.0 || out.LineTotal.InexactFloat64() != 440.0 || out.BasePrice.InexactFloat64() != 100.0 {
		t.Fatalf("unexpected merge: %+v", out)
	}
}

func TestBuildPricingLogicInput_omitsPrecomputedBase(t *testing.T) {
	active := "pl1"
	input := buildPricingLogicInput(types.ResolvePriceRequest{
		ProductID:           "p1",
		VariantID:           "v1",
		Quantity:            3,
		Channel:             "pos",
		Region:              "EG",
		ActivePriceListID:   &active,
		PriceListFilterMode: " Assigned ",
		AllowedPriceListIDs: []string{" pl1 "},
	})
	if _, ok := input["base_price"]; ok {
		t.Fatal("graph-first input must not include precomputed base_price")
	}
	if input["channel"] != "pos" || input["region"] != "EG" {
		t.Fatalf("unexpected context: %+v", input)
	}
	if input["active_price_list_id"] != "pl1" {
		t.Fatalf("expected active list, got %+v", input["active_price_list_id"])
	}
	allowed, ok := input["allowed_price_list_ids"].([]string)
	if input["price_list_filter_mode"] != "assigned" || !ok || len(allowed) != 1 || allowed[0] != "pl1" {
		t.Fatalf("unexpected price list policy: %+v", input)
	}
}

func TestBuildPricingLogicInput_DoesNotInventChannel(t *testing.T) {
	input := buildPricingLogicInput(types.ResolvePriceRequest{ProductID: "p1", Quantity: 1})
	if input["channel"] != "" {
		t.Fatalf("channel = %v, want unknown", input["channel"])
	}
}

func TestResolvePrice_NoProcessCache(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})

	exec := &stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p1",
				"final_price":  9.5,
				"price_source": "logic_table",
				"quantity":     1.0,
				"line_total":   9.5,
			},
		},
	}
	runner.Register(exec)
	isolatePricingTestGlobals(t)

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	req := types.ResolvePriceRequest{ProductID: "p1", Quantity: 1, Channel: "pos"}

	if _, err := svc.ResolvePrice(ctx, req); err != nil {
		t.Fatal(err)
	}
	if exec.calls != 2 {
		t.Fatalf("expected 2 logic executes (pricing + min price guard), got %d", exec.calls)
	}

	// A price is resolved afresh every time: nothing is cached across calls,
	// so a changed product price or published rule applies immediately.
	if _, err := svc.ResolvePrice(ctx, req); err != nil {
		t.Fatal(err)
	}
	if exec.calls != 4 {
		t.Fatalf("expected a fresh evaluation on the second call, got %d executes", exec.calls)
	}

	runner.Register(nil)
	repo.Seed("Product", map[string]any{"id": "p1", "price": 120.0, "tenant_id": "t1", "company_id": "c1"})
	out, err := svc.ResolvePrice(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 120 {
		t.Fatalf("expected the updated catalog price 120, got %v", out.FinalPrice)
	}
}

// A back-office document (channel "sales" or none) is priced by the built-in
// engine and never sent to the pricing rule: the rule's contract names the
// selling channels only, and each line it refused was logged as an error.
func TestResolvePrice_BackOfficeChannelSkipsThePricingRule(t *testing.T) {
	for channel, want := range map[string]bool{
		"pos": true, " POS ": true, "web": true, "wholesale": true, "api": true,
		"": false, "sales": false, "backoffice": false,
	} {
		if got := pricingGraphTakesChannel(channel); got != want {
			t.Errorf("pricingGraphTakesChannel(%q) = %v, want %v", channel, got, want)
		}
	}
}

// With no pricing rule of its own a company's till charges what its quotations
// and invoices charge: the built-in engine's price, with the customer group's
// discount. The platform's default rule takes 2.5% off from ten units and knows
// no customer group, so it must never price a sale.
func TestResolvePrice_PlatformDefaultRuleNeverPricesASale(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CustomerGroup", map[string]any{
		"id": "g1", "discount_percentage": 20.0, "status": "active", "is_active": true, "tenant_id": "t1", "company_id": "c1",
	})
	rule := func(source string) *stubLogicExecutor {
		return &stubLogicExecutor{hasTables: true, result: &runner.Result{
			Output: map[string]any{"product_id": "p1", "final_price": 97.5, "price_source": "quantity_break", "quantity": 10.0},
			Trace:  map[string]any{"source": source},
		}}
	}
	isolatePricingTestGlobals(t)
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: salesTestRegistry(crud.NewCRUDPort(repo)),
	}), newMockSaleStore(repo))

	for _, tc := range []struct {
		name, source, group string
		want                float64
	}{
		{"platform default, walk-in", "platform", "", 100},
		{"platform default, customer group", "platform", "g1", 80},
		{"the company's own rule", "company", "", 97.5},
		{"the tenant's own rule", "tenant", "", 97.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner.Register(rule(tc.source))
			req := types.ResolvePriceRequest{ProductID: "p1", Quantity: 10, Channel: "pos", CustomerID: "cust", CustomerGroupID: tc.group}
			one, err := svc.ResolvePrice(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if got := one.FinalPrice.InexactFloat64(); got != tc.want {
				t.Errorf("ResolvePrice = %v, want %v", got, tc.want)
			}
			bulk, err := svc.ResolveBulkPrices(ctx, types.ResolveBulkPricesRequest{Items: []types.ResolvePriceRequest{req}})
			if err != nil {
				t.Fatal(err)
			}
			if got := bulk.Items[0].FinalPrice.InexactFloat64(); got != tc.want {
				t.Errorf("ResolveBulkPrices = %v, want %v", got, tc.want)
			}
		})
	}
}
