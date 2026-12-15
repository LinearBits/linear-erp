package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func pricingResolveBenchEnv() (Service, context.Context, types.ResolvePriceRequest, *stubLogicExecutor, func()) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "bench-t", CompanyID: "bench-c"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{
		"id": "p-bench", "price": 100.0, "tenant_id": "bench-t", "company_id": "bench-c",
	})
	exec := &stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{
				"product_id":   "p-bench",
				"final_price":  9.5,
				"price_source": "logic_table",
				"quantity":     10.0,
				"line_total":   95.0,
			},
		},
	}
	runner.Register(exec)
	cleanup := func() { runner.Register(nil) }
	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	req := types.ResolvePriceRequest{ProductID: "p-bench", Quantity: 10, Channel: "api"}
	return svc, ctx, req, exec, cleanup
}

// BenchmarkPricingResolve_Logic measures ResolvePrice on the logic path.
func BenchmarkPricingResolve_Logic(b *testing.B) {
	svc, ctx, req, _, cleanup := pricingResolveBenchEnv()
	b.Cleanup(cleanup)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.ResolvePrice(ctx, req); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkResolveBulkPrices_20Lines measures bulk cart pricing with prefetch.
func BenchmarkResolveBulkPrices_20Lines(b *testing.B) {
	svc, ctx, _, _, cleanup := pricingResolveBenchEnv()
	b.Cleanup(cleanup)
	items := make([]types.ResolvePriceRequest, 20)
	for i := range items {
		items[i] = types.ResolvePriceRequest{
			ProductID: "p-bench",
			Quantity:  float64(i%5) + 1,
			Channel:   "api",
		}
	}
	req := types.ResolveBulkPricesRequest{Items: items}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.ResolveBulkPrices(ctx, req); err != nil {
			b.Fatal(err)
		}
	}
}
