package purchasing_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	}))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: repo})
	rfqs, quotations := service.NewRFQServices(deps)
	purchasing.RegisterCRUDServices(reg.Binder(), svc, rfqs, quotations, service.NewPurchaseRequestService(deps))

	if got := reg.Get("PurchaseOrder"); got == nil {
		t.Fatal(`expected "PurchaseOrder" registered on injected binder`)
	}
	if got := reg.Get("PurchaseOrderItem"); got == nil {
		t.Fatal(`expected "PurchaseOrderItem" registered on injected binder`)
	}
	if crud.DefaultRegistry().Get("PurchaseOrder") != nil {
		t.Fatal(`"PurchaseOrder" leaked onto process-wide DefaultRegistry`)
	}
	if crud.DefaultRegistry().Get("PurchaseOrderItem") != nil {
		t.Fatal(`"PurchaseOrderItem" leaked onto process-wide DefaultRegistry`)
	}
}
