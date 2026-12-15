package promotions_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/promotions"
	"github.com/LinearBits/linear-erp/internal/modules/promotions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	registry := pluginkit.NewServiceRegistry()
	promotions.RegisterCRUDServices(reg.Binder(), service.NewCRUDService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: registry})))

	if got := reg.Get("Promotion"); got == nil {
		t.Fatal(`expected "Promotion" registered on injected binder`)
	}
	if crud.DefaultRegistry().Get("PromotionRule") != nil {
		t.Fatal(`"PromotionRule" must not be registered`)
	}
}

func TestPromotionsLookupPort_ListsPromotions(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Promotion", map[string]any{"id": "promotion-1", "tenant_id": "tenant-1"})
	registry := pluginkit.NewServiceRegistry()
	lookup := promotions.NewPromotionsLookupPort(service.NewCRUDService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(mock), Registry: registry})))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	promos, _, err := lookup.ListPromotions(ctx, map[string]any{"tenant_id": "tenant-1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(promos) != 1 {
		t.Fatalf("lookup returned %d promotions", len(promos))
	}
}
