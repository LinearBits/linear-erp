package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPricingEngine_ResolvePrice_packageTierByQuantity(t *testing.T) {
	inner := `[{"name":"25kg","units_per_package":25,"price":720}]`
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{
		"id": "p1", "price": 32.0, "tenant_id": "t1", "company_id": "c1",
		"packaging": map[string]any{"inner_packages": json.RawMessage(inner)},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", Quantity: 25})
	if err != nil {
		t.Fatal(err)
	}
	want := 720.0 / 25.0
	if math.Abs(out.FinalPrice.InexactFloat64()-want) > 1e-6 {
		t.Fatalf("expected package tier unit %v, got %v", want, out.FinalPrice)
	}
	if out.PriceSource != "package_tier" {
		t.Fatalf("expected package_tier source, got %q", out.PriceSource)
	}
}

func TestResolvePrice_UsesLogicBeforePackageFallback(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 32.0, "tenant_id": "t1", "company_id": "c1"})

	exec := &stubLogicExecutor{
		hasTables: true,
		result: &runner.Result{
			Output: map[string]any{"product_id": "p1", "final_price": 9.0, "price_source": "logic_graph", "quantity": 10.0, "line_total": 90.0},
		},
	}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	svc := newServiceWith(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := salesTestRegistry(crud.NewCRUDPort(repo))
		return r
	}()}), newMockSaleStore(repo))
	out, err := svc.ResolvePrice(ctx, types.ResolvePriceRequest{
		ProductID: "p1",
		Quantity:  10,
		Channel:   "pos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 9 {
		t.Fatalf("expected logic price before package fallback, got %v", out.FinalPrice)
	}
	if exec.calls == 0 {
		t.Fatal("logic executor should be called before package fallback")
	}
}
