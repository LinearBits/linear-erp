package webhooks_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/webhooks"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Config: testutil.Config(),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	}))
	webhooks.RegisterCRUDServices(reg.Binder(), svc)

	for _, name := range []string{"Webhook", "WebhookLog", "WebhookDeliveryQueue"} {
		if got := reg.Get(name); got == nil {
			t.Fatalf("expected %q registered on injected binder", name)
		}
		if crud.DefaultRegistry().Get(name) != nil {
			t.Fatalf("%q leaked onto process-wide DefaultRegistry", name)
		}
	}
}
