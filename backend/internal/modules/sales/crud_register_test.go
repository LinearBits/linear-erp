package sales_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func testSalesService(t *testing.T) service.Service {
	t.Helper()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	return service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
		EventBus: events.NewBus(),
	}))
}

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	svc := testSalesService(t)
	sales.RegisterCRUDServices(reg.Binder(), svc)

	for _, name := range []string{"Sale", "PriceList", "ReceiptTemplate", "Coupon", "SaleItem", "SalePromotionClaim", "CouponRedemption", "Receipt", "ParkedOrder"} {
		if got := reg.Get(name); got == nil {
			t.Fatalf("expected %q registered on injected binder", name)
		}
		if crud.DefaultRegistry().Get(name) != nil {
			t.Fatalf("%q leaked onto process-wide DefaultRegistry", name)
		}
	}
}
