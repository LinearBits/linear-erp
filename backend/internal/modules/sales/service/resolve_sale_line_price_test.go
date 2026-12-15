package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestSaleLineUnitPrice_UsesLogicForSimpleLine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})

	runner.Register(&stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p1",
				"final_price":  88.0,
				"price_source": "logic_table",
				"quantity":     2.0,
				"line_total":   176.0,
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo)).(*DefaultService)
	item := types.ProcessSaleItem{ProductID: "p1", UnitPrice: decimal.NewFromFloat(100), Quantity: 2}

	unit := mustLineUnit(t, svc, ctx, item)
	if unit != 88.0 {
		t.Fatalf("expected logic price 88, got %v", unit)
	}
}

func TestSaleLineUnitPrice_SkipsLogicWhenFlagDisabled(t *testing.T) {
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
			Output: map[string]any{"final_price": 88.0, "price_source": "logic_table"},
		},
	}
	runner.Register(exec)
	features.RegisterCompanyFlags(features.NewCompanyFlags(repo))
	t.Cleanup(func() {
		runner.Register(nil)
		features.RegisterCompanyFlags(nil)
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo)).(*DefaultService)
	item := types.ProcessSaleItem{ProductID: "p1", UnitPrice: decimal.NewFromFloat(100), Quantity: 1}

	unit := mustLineUnit(t, svc, ctx, item)
	if unit != 100.0 {
		t.Fatalf("expected catalog price 100 when flag off, got %v", unit)
	}
	if exec.calls != 0 {
		t.Fatalf("expected logic skipped, got %d calls", exec.calls)
	}
}

func TestSaleLineUnitPrice_UsesLogicForVariantLine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})

	runner.Register(&stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"final_price":  115.0,
				"price_source": "logic_table",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo)).(*DefaultService)
	item := types.ProcessSaleItem{ProductID: "p1", VariantID: "v1", UnitPrice: decimal.NewFromFloat(120), Quantity: 1}

	unit := mustLineUnit(t, svc, ctx, item)
	if unit != 115.0 {
		t.Fatalf("expected logic price 115 for variant line, got %v", unit)
	}
}

func TestSaleLineUnitPrice_MatchesResolvePrice(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("CompanySettings", map[string]any{
		"id":         "company-flags",
		"key":        "feature_flags",
		"tenant_id":  "t1",
		"company_id": "c1",
		"value":      map[string]any{"logic_engine_pricing": true},
	})

	runner.Register(&stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p1",
				"final_price":  88.0,
				"price_source": "logic_table",
				"quantity":     2.0,
				"line_total":   176.0,
			},
		},
	})
	features.RegisterCompanyFlags(features.NewCompanyFlags(repo))
	t.Cleanup(func() {
		runner.Register(nil)
		features.RegisterCompanyFlags(nil)
	})

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo)).(*DefaultService)
	item := types.ProcessSaleItem{ProductID: "p1", UnitPrice: decimal.NewFromFloat(100), Quantity: 2}

	reconcileUnit := mustLineUnit(t, svc, ctx, item)
	resolved, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{
		TenantID:  "t1",
		CompanyID: "c1",
		ProductID: "p1",
		Quantity:  2,
		Channel:   "pos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if reconcileUnit != resolved.FinalPrice.InexactFloat64() {
		t.Fatalf("reconcile unit %v != ResolvePrice final %v", reconcileUnit, resolved.FinalPrice)
	}
	if reconcileUnit != 88.0 {
		t.Fatalf("expected logic price 88, got %v", reconcileUnit)
	}
}

// The package tier comes from the quantity sold: a client line claiming a
// package price at a quantity below the tier pays the unit price.
func TestSaleLineUnitPrice_PackageTierFromQuantity(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 32.0, "tenant_id": "t1", "company_id": "c1",
		"packaging": map[string]any{"inner_packages": []any{map[string]any{"name": "10kg", "units_per_package": 10.0, "price": 295.0}}}})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: salesTestRegistry(crud.NewCRUDPort(repo))}), newMockSaleStore(repo)).(*DefaultService)

	for _, tc := range []struct {
		qty  float64
		want float64
	}{{10, 29.5}, {3, 32}} {
		item := types.ProcessSaleItem{
			ProductID: "p1", Quantity: tc.qty,
			UnitPrice: decimal.NewFromFloat(29.5), PackageType: "package:10kg", UnitsPerPackage: 10,
		}
		if got := mustLineUnit(t, svc, ctx, item); got != tc.want {
			t.Fatalf("qty %v: unit %v, want %v", tc.qty, got, tc.want)
		}
	}
}

func mustLineUnit(t *testing.T, svc *DefaultService, ctx context.Context, item types.ProcessSaleItem) float64 {
	t.Helper()
	unit, err := svc.saleLineUnitPrice(ctx, saleParams{TenantID: "t1", CompanyID: "c1"}, item)
	if err != nil {
		t.Fatal(err)
	}
	return unit
}

// A line sold at a price list is charged that list's price; "" is the base
// price, whatever list the customer would otherwise get.
func TestSaleLineUnitPrice_LinePriceList(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("PriceList", map[string]any{
		"id": "pl1", "name": "Wholesale", "status": "active", "tenant_id": "t1", "company_id": "c1",
		"items": []any{map[string]any{"product_id": "p1", "price": 80.0}},
	})
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: salesTestRegistry(crud.NewCRUDPort(repo))}), newMockSaleStore(repo)).(*DefaultService)

	wholesale, base := "pl1", ""
	for _, tc := range []struct {
		list *string
		want float64
	}{{&wholesale, 80}, {&base, 100}} {
		item := types.ProcessSaleItem{ProductID: "p1", Quantity: 1, PriceListID: tc.list}
		if got := mustLineUnit(t, svc, ctx, item); got != tc.want {
			t.Fatalf("price list %q: unit %v, want %v", *tc.list, got, tc.want)
		}
	}
}
